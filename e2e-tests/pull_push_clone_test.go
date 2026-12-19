package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"git-evac-e2e/harness"
	"git-evac/actions"
	"git-evac/structs"
)

func setupSyncedProfile(t *testing.T, sandbox *harness.Sandbox, servers ...string) (*structs.Profile, *structs.SettingsOwner, map[string]string) {
	t.Helper()

	if len(servers) == 0 {
		servers = []string{"origin"}
	}

	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	sandbox.AddIdentity(t, owner)
	sandbox.AddTemplateRemotes(t, owner, servers...)
	profile := sandbox.NewProfile(t, settings)

	remote_paths := make(map[string]string)
	for _, server := range servers {
		remote_paths[server] = sandbox.InitBareRemote(t, server, "cookiengineer", "project")
	}

	repo_dir := sandbox.SeedLocalRepo(t, profile, "cookiengineer", "project")
	effective := owner.Effective("project")
	for _, server := range servers {
		remote := effective.GetRemote(server)
		if remote == nil {
			t.Fatalf("missing effective remote %s", server)
		}
		url := remote.ToURL("cookiengineer", "project")
		sandbox.RunGit(t, repo_dir, "remote", "add", server, url)
		sandbox.RunGit(t, repo_dir, "push", "-u", server, "master")
	}

	return profile, owner, remote_paths
}

func TestPullFastForwardDirtyAndFetchWarnings(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	profile, _, _ := setupSyncedProfile(t, sandbox, "origin")
	repo := profile.GetRepository("cookiengineer", "project")
	repo_dir := repo.WorkDir()

	// Clone a second working copy outside Software.
	other_dir := filepath.Join(sandbox.Root, "other")
	sandbox.RunGit(t, sandbox.Root, "clone", "-b", "master", "git://127.0.0.1:"+itoa(sandbox.DaemonPort)+"/origin/cookiengineer/project.git", other_dir)
	sandbox.RunGit(t, other_dir, "config", "--local", "user.name", "Other")
	sandbox.RunGit(t, other_dir, "config", "--local", "user.email", "other@example.com")
	sandbox.CommitFile(t, other_dir, "remote.txt", "from-other")
	sandbox.RunGit(t, other_dir, "push", "origin", "master")

	// Add a broken remote to produce a non-fatal fetch warning.
	broken_url := "git://127.0.0.1:" + itoa(sandbox.DaemonPort) + "/broken/cookiengineer/project.git"
	sandbox.RunGit(t, repo_dir, "remote", "add", "broken", broken_url)

	warnings, err := actions.Pull(profile, "cookiengineer", "project")
	if err != nil {
		t.Fatalf("Pull failed: %v", err)
	}
	if len(warnings) != 1 || warnings[0].Kind != "fetch" || warnings[0].Remote != "broken" {
		t.Fatalf("expected broken fetch warning, got %+v", warnings)
	}
	content, err := os.ReadFile(filepath.Join(repo_dir, "remote.txt"))
	if err != nil || string(content) != "from-other" {
		t.Fatalf("pull did not merge origin changes: %q err=%v", string(content), err)
	}

	// Dirty working tree blocks Pull.
	os.WriteFile(filepath.Join(repo_dir, "dirty.txt"), []byte("dirty"), 0644)
	if _, err := actions.Pull(profile, "cookiengineer", "project"); err == nil {
		t.Fatal("expected dirty worktree pull to fail")
	}
	os.Remove(filepath.Join(repo_dir, "dirty.txt"))

}

func TestPullConflictReturnsErrorAndStatusDetectsIt(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	profile, _, _ := setupSyncedProfile(t, sandbox, "origin")
	repo := profile.GetRepository("cookiengineer", "project")
	repo_dir := repo.WorkDir()

	other_dir := filepath.Join(sandbox.Root, "other-conflict")
	sandbox.RunGit(t, sandbox.Root, "clone", "-b", "master", "git://127.0.0.1:"+itoa(sandbox.DaemonPort)+"/origin/cookiengineer/project.git", other_dir)
	sandbox.RunGit(t, other_dir, "config", "--local", "user.name", "Other")
	sandbox.RunGit(t, other_dir, "config", "--local", "user.email", "other@example.com")

	// Local commit.
	sandbox.CommitFile(t, repo_dir, "README.md", "local version")
	// Remote conflicting commit.
	sandbox.CommitFile(t, other_dir, "README.md", "remote version")
	sandbox.RunGit(t, other_dir, "push", "origin", "master")

	warnings, err := actions.Pull(profile, "cookiengineer", "project")
	if err == nil {
		t.Fatalf("expected conflict error, got warnings=%+v", warnings)
	}
	if !strings.Contains(err.Error(), "README.md") && !strings.Contains(err.Error(), "failed to merge") {
		t.Fatalf("expected merge conflict details, got %v", err)
	}

	repo.Status()
	if !repo.HasConflict() || !repo.NeedsFix() {
		t.Fatalf("expected status to report conflict, got %+v", repo)
	}

}

func TestPushPartialFailureWarningsAndDeterministicOrder(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	profile, _, _ := setupSyncedProfile(t, sandbox, "origin", "github")

	repo := profile.GetRepository("cookiengineer", "project")
	repo_dir := repo.WorkDir()

	// Install a rejecting pre-receive hook on github.
	hook_path := filepath.Join(sandbox.Remotes, "github", "cookiengineer", "project.git", "hooks", "pre-receive")
	hook := "#!/bin/sh\necho 'branch protected' >&2\nexit 1\n"
	if err := os.WriteFile(hook_path, []byte(hook), 0755); err != nil {
		t.Fatal(err)
	}

	sandbox.CommitFile(t, repo_dir, "push.txt", "new-commit")

	warnings, err := actions.Push(profile, "cookiengineer", "project")
	if err != nil {
		t.Fatalf("partial push should not be a hard error: %v", err)
	}
	if len(warnings) != 1 {
		t.Fatalf("expected one push warning, got %+v", warnings)
	}
	warning := warnings[0]
	if warning.Kind != "push" || warning.Remote != "github" {
		t.Fatalf("unexpected warning: %+v", warning)
	}
	if !strings.Contains(warning.Details, "branch protected") && !strings.Contains(warning.Details, "remote rejected") && !strings.Contains(warning.Details, "pre-receive hook declined") {
		t.Fatalf("expected remote reason in warning details, got %q", warning.Details)
	}

	// Origin must have received the commit despite github failing.
	check_dir := filepath.Join(sandbox.Root, "check-origin")
	sandbox.RunGit(t, sandbox.Root, "clone", "-b", "master", "git://127.0.0.1:"+itoa(sandbox.DaemonPort)+"/origin/cookiengineer/project.git", check_dir)
	content, err := os.ReadFile(filepath.Join(check_dir, "push.txt"))
	if err != nil || string(content) != "new-commit" {
		t.Fatalf("origin did not receive pushed commit: %q err=%v", string(content), err)
	}

	// Dirty push is refused.
	os.WriteFile(filepath.Join(repo_dir, "dirty.txt"), []byte("x"), 0644)
	if _, err := actions.Push(profile, "cookiengineer", "project"); err == nil {
		t.Fatal("expected dirty push to fail")
	}

}

func TestPushAllRemotesFailReturnsErrorWithWarnings(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	profile, _, _ := setupSyncedProfile(t, sandbox, "origin", "github")
	repo := profile.GetRepository("cookiengineer", "project")
	repo_dir := repo.WorkDir()

	for _, server := range []string{"origin", "github"} {
		hook_path := filepath.Join(sandbox.Remotes, server, "cookiengineer", "project.git", "hooks", "pre-receive")
		os.WriteFile(hook_path, []byte("#!/bin/sh\necho 'protected' >&2\nexit 1\n"), 0755)
	}
	sandbox.CommitFile(t, repo_dir, "push.txt", "commit")

	warnings, err := actions.Push(profile, "cookiengineer", "project")
	if err == nil {
		t.Fatal("expected error when all remotes fail")
	}
	if len(warnings) != 2 {
		t.Fatalf("expected warnings for both remotes, got %+v", warnings)
	}
	if warnings[0].Remote != "github" || warnings[1].Remote != "origin" {
		t.Fatalf("expected sorted remote warnings, got %+v", warnings)
	}

}

func TestCloneUsesFullCloneAndAppliesSettings(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	identity := sandbox.AddIdentity(t, owner)
	sandbox.AddTemplateRemotes(t, owner, "origin", "github")
	profile := sandbox.NewProfile(t, settings)

	sandbox.InitBareRemote(t, "origin", "cookiengineer", "project")
	origin_url := owner.Effective("project").GetRemote("origin").ToURL("cookiengineer", "project")

	// Prepare content in a temporary source repo and push to origin.
	source_dir := filepath.Join(sandbox.Root, "source-repo")
	os.MkdirAll(source_dir, 0700)
	sandbox.RunGit(t, source_dir, "init", "-b", "master")
	sandbox.RunGit(t, source_dir, "config", "--local", "user.name", "Source")
	sandbox.RunGit(t, source_dir, "config", "--local", "user.email", "source@example.com")
	os.WriteFile(filepath.Join(source_dir, "README.md"), []byte("# source\n"), 0644)
	sandbox.RunGit(t, source_dir, "add", "README.md")
	sandbox.RunGit(t, source_dir, "commit", "-m", "initial")
	sandbox.RunGit(t, source_dir, "branch", "feature")
	sandbox.RunGit(t, source_dir, "remote", "add", "origin", origin_url)
	sandbox.RunGit(t, source_dir, "push", "origin", "master", "feature")

	sandbox.SeedUnclonedRepo(t, profile, "cookiengineer", "project")
	repo := profile.GetRepository("cookiengineer", "project")
	if repo.IsCloned() {
		t.Fatal("repository should start uncloned")
	}

	warnings, err := actions.Clone(profile, "cookiengineer", "project")
	if err != nil {
		t.Fatalf("Clone failed: warnings=%+v err=%v", warnings, err)
	}

	repo_dir := filepath.Join(sandbox.Software, "cookiengineer", "project")
	content, err := os.ReadFile(filepath.Join(repo_dir, "README.md"))
	if err != nil || string(content) != "# source\n" {
		t.Fatalf("clone content invalid: %q err=%v", string(content), err)
	}

	repo.Status()
	if !repo.IsCloned() {
		t.Fatal("cloned repo not detected")
	}
	if repo.GetRemote("origin") == nil || repo.GetRemote("github") == nil {
		t.Fatalf("settings remotes not applied after clone: %+v", repo.SnapshotRemotes())
	}
	// Both local master and feature plus remote branches should be available.
	found_feature := false
	for _, branch := range repo.Branches {
		if branch == "feature" {
			found_feature = true
			break
		}
	}
	if !found_feature {
		t.Fatalf("expected full clone with feature branch, got %v", repo.Branches)
	}

	actual := repo.ReadIdentityConfig()
	if actual.Name != identity.GetGitUserName() || actual.Email != identity.GetGitUserEmail() {
		t.Fatalf("identity not applied after clone: %+v", actual)
	}

}
