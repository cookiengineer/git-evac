package e2e

import (
	"context"
	"encoding/json"
	"io"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"git-evac-e2e/harness"
	"git-evac/schemas"
	"git-evac/server"
	"git-evac/types"
)

func copyDir(t *testing.T, src string, dst string) {
	t.Helper()
	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, info.Mode())
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, info.Mode())
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, in); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	})
	if err != nil {
		t.Fatal(err)
	}
}

func goEnvValue(t *testing.T, key string) string {
	t.Helper()
	cmd := exec.Command("go", "env", key)
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out))
}

func TestBrowserSmoke(t *testing.T) {

	chromium_path, err := exec.LookPath("chromium")
	if err != nil {
		t.Skip("chromium not installed")
	}
	node_path, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}

	// Capture the real Go cache/module locations before the sandbox replaces HOME.
	original_home := os.Getenv("HOME")
	gopath := goEnvValue(t, "GOPATH")
	gomodcache := goEnvValue(t, "GOMODCACHE")
	gocache := goEnvValue(t, "GOCACHE")

	_, this_file, _, _ := runtime.Caller(0)
	e2e_dir := filepath.Dir(this_file)
	repo_root := filepath.Dir(e2e_dir)
	app_dir := filepath.Join(repo_root, "app")
	public_src := filepath.Join(repo_root, "source", "public")

	sandbox := harness.NewSandbox(t)

	public_tmp := filepath.Join(sandbox.Root, "browser-public")
	if err := os.MkdirAll(public_tmp, 0700); err != nil {
		t.Fatal(err)
	}
	copyDir(t, public_src, public_tmp)

	wasm_path := filepath.Join(public_tmp, "main.wasm")
	build := exec.Command("go", "build", "-o", wasm_path, ".")
	build.Dir = app_dir
	build_env := os.Environ()
	build_env = append(build_env,
		"GOOS=js",
		"GOARCH=wasm",
		"HOME="+original_home,
		"GOPATH="+gopath,
		"GOMODCACHE="+gomodcache,
		"GOCACHE="+gocache,
	)
	build.Env = build_env
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("failed to build app wasm: %v\n%s", err, string(out))
	}

	wasm_exec_dst := filepath.Join(public_tmp, "wasm_exec.js")
	wasm_exec_src := filepath.Join(runtime.GOROOT(), "lib", "wasm", "wasm_exec.js")
	if _, err := os.Stat(wasm_exec_src); err == nil {
		data, err := os.ReadFile(wasm_exec_src)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(wasm_exec_dst, data, 0644); err != nil {
			t.Fatal(err)
		}
	}

	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	identity := sandbox.AddIdentity(t, owner)
	// Keep the owner identity different from the repository's local identity
	// so we can assert that FixRemotes does not touch identity config.
	identity.SetGitUserName("Owner User")
	identity.SetGitUserEmail("owner@example.com")
	owner.SetRemote(types.NewRemote("origin", "ssh://git@example.com/{{owner}}/{{repo}}.git"))
	owner.SetRemote(types.NewRemote("github", "git@github.com:{{owner}}/{{repo}}"))
	profile := sandbox.NewProfile(t, settings)
	repo_dir := sandbox.SeedLocalRepo(t, profile, "cookiengineer", "project")

	// Existing mismatched remote and unrelated remote.
	sandbox.RunGit(t, repo_dir, "remote", "add", "origin", "ssh://wrong.example.com/{{owner}}/{{repo}}.git")
	sandbox.RunGit(t, repo_dir, "remote", "add", "extra", "ssh://extra.example.com/{{owner}}/{{repo}}.git")

	// Also create a repository for an owner with no settings entry.
	unconfigured_dir := sandbox.InitWorkingRepo(t, "unconfigured-owner", "project-two")
	_ = unconfigured_dir
	profile.RefreshLocalRepositories()
	profile.RefreshStatus()

	configured_repo := profile.GetRepository("cookiengineer", "project")
	unconfigured_repo := profile.GetRepository("unconfigured-owner", "project-two")
	if configured_repo == nil || !configured_repo.CanFixRemotes {
		t.Fatal("configured owner repository must expose CanFixRemotes")
	}
	if unconfigured_repo == nil || unconfigured_repo.CanFixRemotes {
		t.Fatal("unconfigured owner repository must not expose CanFixRemotes")
	}

	fsys := os.DirFS(public_tmp)
	profile.Filesystem = &fsys

	http_server := httptest.NewServer(server.NewMux(profile))
	defer http_server.Close()
	app_url := http_server.URL + "/index.html"

	script_path := filepath.Join(e2e_dir, "browser", "smoke.mjs")

	ctx, cancel := context.WithTimeout(context.Background(), 75*time.Second)
	defer cancel()

	node_cmd := exec.CommandContext(ctx, node_path, script_path, app_url)
	node_cmd.Dir = e2e_dir
	node_cmd.Env = append(os.Environ(), "CHROME_BIN="+chromium_path)
	out, err := node_cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("browser smoke test failed: %v\n%s", err, string(out))
	}
	t.Log(strings.TrimSpace(string(out)))

	// Verify FixRemotes applied rendered owner templates to git config and
	// updated mismatched remotes/add missing remotes without touching identity
	// or unrelated remotes.
	origin_url := strings.TrimSpace(sandbox.RunGit(t, repo_dir, "remote", "get-url", "origin"))
	if origin_url != "ssh://git@example.com/cookiengineer/project.git" {
		t.Fatalf("origin remote not updated to rendered template: %q", origin_url)
	}
	github_url := strings.TrimSpace(sandbox.RunGit(t, repo_dir, "remote", "get-url", "github"))
	if github_url != "git@github.com:cookiengineer/project" {
		t.Fatalf("github remote not added with rendered template: %q", github_url)
	}
	extra_url := strings.TrimSpace(sandbox.RunGit(t, repo_dir, "remote", "get-url", "extra"))
	if extra_url != "ssh://extra.example.com/{{owner}}/{{repo}}.git" {
		t.Fatalf("unrelated remote was modified: %q", extra_url)
	}
	local_name := strings.TrimSpace(sandbox.RunGit(t, repo_dir, "config", "--local", "--get", "user.name"))
	local_email := strings.TrimSpace(sandbox.RunGit(t, repo_dir, "config", "--local", "--get", "user.email"))
	if local_name != "Git Evac E2E" || local_email != "e2e@example.com" {
		t.Fatalf("FixRemotes modified local identity: name=%q email=%q", local_name, local_email)
	}
	ssh_out, ssh_err := sandbox.RunGitResult(repo_dir, "config", "--local", "--get", "core.sshCommand")
	if ssh_err == nil && strings.TrimSpace(ssh_out) != "" {
		t.Fatalf("FixRemotes must not set core.sshCommand, got %q", ssh_out)
	}

	// Verify settings saved from the owner creation flow.
	data, err := os.ReadFile(sandbox.ConfigPath)
	if err != nil {
		t.Fatalf("expected saved config file: %v", err)
	}
	var saved struct {
		Owners map[string]struct {
			Remotes      map[string]*types.Remote `json:"remotes"`
			Repositories map[string]struct {
				Remotes map[string]*types.Remote `json:"remotes"`
			} `json:"repositories"`
		} `json:"owners"`
	}
	if err := json.Unmarshal(data, &saved); err != nil {
		t.Fatal(err)
	}
	if _, exists := saved.Owners["cookiengineer"].Repositories["project"]; exists {
		t.Fatalf("FixRemotes must not persist a pinned repository override: %s", string(data))
	}
	new_owner, ok := saved.Owners["new-owner"]
	if !ok {
		t.Fatalf("new owner entry missing from saved config: %s", string(data))
	}
	if new_owner.Remotes["github"] == nil || new_owner.Remotes["github"].GetURL() != "git@github.com:{{owner}}/{{repo}}" {
		t.Fatalf("expected autofilled github remote in config, got %+v", new_owner.Remotes)
	}
	if new_owner.Remotes["custom-remote"] == nil || new_owner.Remotes["custom-remote"].GetURL() != "ssh://git@example.com/{{owner}}/{{repo}}.git" {
		t.Fatalf("expected manual custom remote URL in config, got %+v", new_owner.Remotes)
	}

	// Keep compile checks for schema imports used by API payloads.
	_ = schemas.Error{}
}
