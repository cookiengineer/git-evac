package harness

import (
	"bytes"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"git-evac/structs"
	"git-evac/types"
	"git-evac/utils/config"
)

type Sandbox struct {
	Root       string
	Backup     string
	Software   string
	ConfigDir  string
	ConfigPath string
	Home       string
	Remotes    string
	Bin        string
	DaemonPort int
	GitDaemon  *exec.Cmd
	DaemonLog  *os.File
}

func NewSandbox(t *testing.T) *Sandbox {
	t.Helper()

	root, err := os.MkdirTemp("/tmp", "git-evac-e2e-")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(root, "/tmp/") {
		t.Fatalf("sandbox escaped /tmp: %s", root)
	}
	if err := os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		os.RemoveAll(root)
	})

	sandbox := &Sandbox{
		Root:       root,
		Backup:     filepath.Join(root, "Backup"),
		Software:   filepath.Join(root, "Software"),
		ConfigDir:  filepath.Join(root, "Config"),
		ConfigPath: filepath.Join(root, "Config", "git-evac.json"),
		Home:       filepath.Join(root, "Home"),
		Remotes:    filepath.Join(root, "Remotes"),
		Bin:        filepath.Join(root, "Bin"),
	}

	for _, dir := range []string{sandbox.Backup, sandbox.Software, sandbox.ConfigDir, sandbox.Home, sandbox.Remotes, sandbox.Bin} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}

	t.Setenv("HOME", sandbox.Home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(sandbox.Home, ".config"))
	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(sandbox.Home, ".gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	t.Setenv("GIT_AUTHOR_NAME", "Git Evac E2E")
	t.Setenv("GIT_AUTHOR_EMAIL", "e2e@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Git Evac E2E")
	t.Setenv("GIT_COMMITTER_EMAIL", "e2e@example.com")
	t.Setenv("GIT_AUTHOR_DATE", "2020-01-01T00:00:00Z")
	t.Setenv("GIT_COMMITTER_DATE", "2020-01-01T00:00:00Z")
	t.Setenv("LC_ALL", "C")
	t.Setenv("LANG", "C")

	return sandbox
}

func (sandbox *Sandbox) RequireInside(t *testing.T, path string) string {
	t.Helper()
	cleaned := filepath.Clean(path)
	if cleaned != sandbox.Root && !strings.HasPrefix(cleaned, sandbox.Root+string(os.PathSeparator)) {
		t.Fatalf("path %s escaped sandbox %s", path, sandbox.Root)
	}
	return cleaned
}

func (sandbox *Sandbox) NewSettings() *structs.Settings {
	settings := structs.NewSettings(sandbox.Backup, sandbox.Software, 3000)
	settings.SetConfig(sandbox.ConfigPath)
	return settings
}

func (sandbox *Sandbox) NewProfile(t *testing.T, settings *structs.Settings) *structs.Profile {
	t.Helper()
	if settings == nil {
		settings = sandbox.NewSettings()
	}
	settings.Normalize()
	return structs.NewProfile(structs.NewConsole(nil, nil, 0), settings)
}

func (sandbox *Sandbox) AddIdentity(t *testing.T, owner *structs.SettingsOwner) *types.Identity {
	t.Helper()
	key_path := filepath.Join(sandbox.Home, ".ssh", "id_e2e")
	if err := os.MkdirAll(filepath.Dir(key_path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(key_path, []byte("test-key"), 0600); err != nil {
		t.Fatal(err)
	}
	identity := types.NewIdentity("e2e")
	if !identity.SetSSHKey(key_path) || !identity.SetGitUserName("Git Evac E2E") || !identity.SetGitUserEmail("e2e@example.com") {
		t.Fatal("failed to build identity")
	}
	owner.SetIdentity(identity)
	owner.DefaultIdentity = "e2e"
	return identity
}

func (sandbox *Sandbox) AddOwner(settings *structs.Settings, owner_name string) *structs.SettingsOwner {
	owners := settings.GetOwners()
	owner := structs.NewSettingsOwner(owner_name)
	owners[owner_name] = owner
	settings.SetOwners(owners)
	return owner
}

func (sandbox *Sandbox) SaveConfig(t *testing.T, settings *structs.Settings) {
	t.Helper()
	if err := config.Save(sandbox.ConfigPath, settings); err != nil {
		t.Fatalf("save config: %v", err)
	}
}

func (sandbox *Sandbox) LoadConfig(t *testing.T, defaults *structs.Settings) *config.LoadResult {
	t.Helper()
	return config.Load(sandbox.ConfigPath, defaults)
}

func (sandbox *Sandbox) RunGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := sandbox.RunGitResult(dir, args...)
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, out)
	}
	return out
}

func (sandbox *Sandbox) RunGitResult(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	var output bytes.Buffer
	cmd.Stdout = &output
	cmd.Stderr = &output
	err := cmd.Run()
	return strings.TrimSpace(output.String()), err
}

func (sandbox *Sandbox) InitBareRemote(t *testing.T, server string, owner string, repo string) string {
	t.Helper()
	path := filepath.Join(sandbox.Remotes, server, owner, repo+".git")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	sandbox.RunGit(t, sandbox.Remotes, "init", "--bare", path)
	return path
}

func (sandbox *Sandbox) InitWorkingRepo(t *testing.T, owner string, repo string) string {
	t.Helper()
	path := filepath.Join(sandbox.Software, owner, repo)
	if err := os.MkdirAll(path, 0700); err != nil {
		t.Fatal(err)
	}
	sandbox.RunGit(t, path, "init", "-b", "master")
	sandbox.RunGit(t, path, "config", "--local", "user.name", "Git Evac E2E")
	sandbox.RunGit(t, path, "config", "--local", "user.email", "e2e@example.com")
	if err := os.WriteFile(filepath.Join(path, "README.md"), []byte("# "+repo+"\n"), 0644); err != nil {
		t.Fatal(err)
	}
	sandbox.RunGit(t, path, "add", "README.md")
	sandbox.RunGit(t, path, "commit", "-m", "Initial commit")
	return path
}

func (sandbox *Sandbox) CommitFile(t *testing.T, repo_dir string, filename string, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo_dir, filename), []byte(content), 0644); err != nil {
		t.Fatal(err)
	}
	sandbox.RunGit(t, repo_dir, "add", filename)
	sandbox.RunGit(t, repo_dir, "commit", "-m", "Update "+filename)
}

func (sandbox *Sandbox) StartGitDaemon(t *testing.T) int {
	t.Helper()
	if sandbox.GitDaemon != nil {
		return sandbox.DaemonPort
	}

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	listener.Close()

	log_path := filepath.Join(sandbox.Root, "git-daemon.log")
	log_file, err := os.Create(log_path)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("git", "daemon",
		"--reuseaddr",
		"--listen=127.0.0.1",
		fmt.Sprintf("--port=%d", port),
		"--base-path="+sandbox.Remotes,
		"--export-all",
		"--enable=receive-pack",
	)
	cmd.Dir = sandbox.Root
	cmd.Stdout = log_file
	cmd.Stderr = log_file
	// Run the daemon in its own process group so cleanup also terminates any
	// child processes it may have spawned.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		log_file.Close()
		t.Fatalf("start git daemon: %v", err)
	}
	sandbox.GitDaemon = cmd
	sandbox.DaemonLog = log_file
	sandbox.DaemonPort = port

	pid := cmd.Process.Pid
	t.Cleanup(func() {
		// Terminate the entire process group, then wait briefly before
		// escalating to SIGKILL. This prevents orphaned git-daemon/git
		// upload-pack processes from outliving the test sandbox.
		_ = syscall.Kill(-pid, syscall.SIGTERM)

		done := make(chan struct{})
		go func() {
			cmd.Wait()
			close(done)
		}()

		select {
		case <-done:
		case <-time.After(2 * time.Second):
			_ = syscall.Kill(-pid, syscall.SIGKILL)
			<-done
		}

		log_file.Close()
	})

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 100*time.Millisecond)
		if err == nil {
			conn.Close()
			return port
		}
		time.Sleep(25 * time.Millisecond)
	}
	log_data, _ := os.ReadFile(log_path)
	t.Fatalf("git daemon did not start on port %d: %s", port, string(log_data))
	return 0
}

func (sandbox *Sandbox) RemoteTemplate(t *testing.T, server string) string {
	port := sandbox.StartGitDaemon(t)
	return fmt.Sprintf("git://127.0.0.1:%d/%s/{{owner}}/{{repo}}.git", port, server)
}

// AddTemplateRemotes adds origin/github/gitlab remotes to an owner and starts
// a local git daemon serving the sandbox bare remotes.
func (sandbox *Sandbox) AddTemplateRemotes(t *testing.T, owner *structs.SettingsOwner, servers ...string) {
	t.Helper()
	if len(servers) == 0 {
		servers = []string{"origin"}
	}
	for _, server := range servers {
		remote := types.NewRemote(server, sandbox.RemoteTemplate(t, server))
		if !remote.IsValidSchema() {
			t.Fatalf("invalid template remote %s: %s", server, remote.GetURL())
		}
		owner.SetRemote(remote)
	}
}

func (sandbox *Sandbox) SeedLocalRepo(t *testing.T, profile *structs.Profile, owner_name string, repo_name string) string {
	t.Helper()
	repo_dir := sandbox.InitWorkingRepo(t, owner_name, repo_name)
	profile.RefreshLocalRepositories()
	profile.RefreshStatus()
	return repo_dir
}

func (sandbox *Sandbox) SeedUnclonedRepo(t *testing.T, profile *structs.Profile, owner_name string, repo_name string) {
	t.Helper()
	if !profile.HasRepositoryOwner(owner_name) {
		profile.AddRepositoryOwner(owner_name, filepath.Join(sandbox.Software, owner_name))
	}
	owner := profile.GetRepositoryOwner(owner_name)
	if owner != nil && !owner.HasRepository(repo_name) {
		owner.AddRepository(repo_name)
	}
}
