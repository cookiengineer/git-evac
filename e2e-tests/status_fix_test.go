package e2e

import (
	"os"
	"path/filepath"
	"testing"

	"git-evac-e2e/harness"
	"git-evac/actions"
	"git-evac/structs"
	"git-evac/types"
)

func TestStatusTrackedUntrackedAndDetached(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	sandbox.AddIdentity(t, owner)
	profile := sandbox.NewProfile(t, settings)

	repo_dir := sandbox.SeedLocalRepo(t, profile, "cookiengineer", "project")
	repo := profile.GetRepository("cookiengineer", "project")
	if repo == nil {
		t.Fatal("missing repo")
	}
	if !repo.IsCloned() || repo.NeedsClone() || repo.NeedsCommit() || repo.NeedsFix() {
		t.Fatalf("unexpected clean status: %+v", repo)
	}
	if len(repo.Branches) == 0 || repo.GetCurrentBranch() != "master" {
		t.Fatalf("unexpected branch info: branch=%q branches=%v", repo.GetCurrentBranch(), repo.Branches)
	}

	// Untracked file counts as local change.
	os.WriteFile(filepath.Join(repo_dir, "untracked.txt"), []byte("x"), 0644)
	repo.Status()
	if !repo.NeedsCommit() || !repo.UntrackedChanges || repo.HasRemoteChanges {
		t.Fatalf("unexpected untracked status: %+v", repo)
	}

	// Stage and modify a tracked file.
	sandbox.CommitFile(t, repo_dir, "state.txt", "one")
	os.WriteFile(filepath.Join(repo_dir, "state.txt"), []byte("two"), 0644)
	repo.Status()
	if !repo.StagedChanges && !repo.UnstagedChanges {
		t.Fatalf("expected working tree changes: %+v", repo)
	}
	sandbox.RunGit(t, repo_dir, "add", "state.txt")
	repo.Status()
	if !repo.StagedChanges {
		t.Fatalf("expected staged change: %+v", repo)
	}
	sandbox.RunGit(t, repo_dir, "reset", "--hard", "HEAD")
	os.Remove(filepath.Join(repo_dir, "untracked.txt"))
	repo.Status()
	if repo.NeedsCommit() {
		t.Fatalf("expected clean after checkout and untracked removal: %+v", repo)
	}

	// Detached HEAD must be detected and require fix.
	sandbox.RunGit(t, repo_dir, "checkout", "--detach", "HEAD")
	repo.Status()
	if !repo.IsDetachedHead() || !repo.NeedsFix() {
		t.Fatalf("expected detached HEAD fix state: %+v", repo)
	}

}

func TestStatusMergeConflictAndStaleRemoval(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	sandbox.AddIdentity(t, owner)
	owner.SetRemote(types.NewRemote("origin", "ssh://git@example.com/{{owner}}/{{repo}}.git"))
	profile := sandbox.NewProfile(t, settings)

	repo_dir := sandbox.SeedLocalRepo(t, profile, "cookiengineer", "project")
	repo := profile.GetRepository("cookiengineer", "project")
	sandbox.RunGit(t, repo_dir, "remote", "add", "github", "ssh://git@example.com/{{owner}}/{{repo}}.git")
	repo.Status()
	if repo.GetRemote("github") == nil {
		t.Fatal("expected remote github")
	}
	sandbox.RunGit(t, repo_dir, "remote", "remove", "github")
	repo.Status()
	if repo.GetRemote("github") != nil {
		t.Fatal("stale remote was not removed from status")
	}

	// Create a merge conflict.
	sandbox.CommitFile(t, repo_dir, "state.txt", "base")
	sandbox.RunGit(t, repo_dir, "checkout", "-b", "feature")
	sandbox.CommitFile(t, repo_dir, "state.txt", "feature")
	sandbox.RunGit(t, repo_dir, "checkout", "master")
	sandbox.CommitFile(t, repo_dir, "state.txt", "master")
	if _, err := sandbox.RunGitResult(repo_dir, "merge", "feature"); err == nil {
		t.Fatal("expected merge conflict")
	}
	repo.Status()
	if !repo.HasConflict() || !repo.NeedsFix() {
		t.Fatalf("expected conflict state: %+v", repo)
	}

}

func TestFixRemotesAndIdentityAreExplicitIdempotent(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	identity := sandbox.AddIdentity(t, owner)
	sandbox.AddTemplateRemotes(t, owner, "origin", "github")
	profile := sandbox.NewProfile(t, settings)

	// Refresh/status is read-only: no remotes should be added implicitly.
	repo_dir := sandbox.SeedLocalRepo(t, profile, "cookiengineer", "project")
	repo := profile.GetRepository("cookiengineer", "project")
	if len(repo.SnapshotRemotes()) != 0 {
		t.Fatal("refresh must not mutate git remotes")
	}
	if !repo.NeedsRemoteRemediation() {
		t.Fatal("expected missing remotes drift")
	}
	if !repo.NeedsIdentityRemediation() {
		t.Fatal("expected identity drift")
	}
	if len(repo.MissingRemotes) != 2 {
		t.Fatalf("expected two missing remotes, got %v", repo.MissingRemotes)
	}

	sandbox.RunGit(t, repo_dir, "remote", "add", "extra", "ssh://extra.example.com/{{owner}}/{{repo}}.git")
	identity_before := repo.ReadIdentityConfig()

	warnings, err := actions.FixRemotes(profile, "cookiengineer", "project")
	if err != nil || len(warnings) != 0 {
		t.Fatalf("FixRemotes failed: warnings=%+v err=%v", warnings, err)
	}
	repo.Status()
	if repo.GetRemote("origin") == nil || repo.GetRemote("github") == nil {
		t.Fatalf("expected remotes after fix, got %+v", repo.SnapshotRemotes())
	}
	if repo.GetRemote("extra") == nil || repo.GetRemote("extra").GetURL() != "ssh://extra.example.com/{{owner}}/{{repo}}.git" {
		t.Fatalf("unrelated remote must remain untouched: %+v", repo.SnapshotRemotes())
	}
	identity_after := repo.ReadIdentityConfig()
	if identity_after != identity_before {
		t.Fatalf("FixRemotes must not modify identity config: before=%+v after=%+v", identity_before, identity_after)
	}
	expected_github := "git://127.0.0.1:" + itoa(sandbox.DaemonPort) + "/github/cookiengineer/project.git"
	if repo.GetRemote("github").GetURL() != expected_github {
		t.Fatalf("unexpected github URL %q expected %q", repo.GetRemote("github").GetURL(), expected_github)
	}
	profile.UpdateRepositorySettingsStatus(owner, "cookiengineer", "project", repo)
	if repo.NeedsRemoteRemediation() {
		t.Fatalf("expected remote drift cleared: %+v", repo)
	}

	// Mismatched URL is corrected.
	sandbox.RunGit(t, repo_dir, "remote", "set-url", "github", "ssh://wrong.example.com/{{owner}}/{{repo}}.git")
	repo.Status()
	profile.UpdateRepositorySettingsStatus(owner, "cookiengineer", "project", repo)
	if !repo.NeedsRemoteRemediation() || len(repo.MismatchedRemotes) != 1 {
		t.Fatalf("expected mismatched remote drift, got %+v", repo)
	}
	if _, err := actions.FixRemotes(profile, "cookiengineer", "project"); err != nil {
		t.Fatal(err)
	}
	repo.Status()
	if repo.GetRemote("github").GetURL() != expected_github {
		t.Fatal("mismatched remote was not corrected")
	}

	// Legacy per-repository overrides are ignored by FixRemotes; owner-level
	// remote definitions remain the source of truth.
	pinned := structs.NewSettingsRepository("project")
	pinned.Remotes["github"] = nil
	owner.SetRepository(pinned)
	profile.UpdateRepositorySettingsStatus(owner, "cookiengineer", "project", repo)
	if repo.NeedsRemoteRemediation() {
		t.Fatalf("legacy pinned overrides must not affect owner-level remote drift: %+v", repo)
	}
	if _, err := actions.FixRemotes(profile, "cookiengineer", "project"); err != nil {
		t.Fatal(err)
	}
	repo.Status()
	if repo.GetRemote("github") == nil || repo.GetRemote("origin") == nil {
		t.Fatalf("unexpected remotes after FixRemotes with legacy pin: %+v", repo.SnapshotRemotes())
	}

	// FixIdentity applies local git config and clears drift.
	if _, err := actions.FixIdentity(profile, "cookiengineer", "project"); err != nil {
		t.Fatal(err)
	}
	actual := repo.ReadIdentityConfig()
	if actual.Name != identity.GetGitUserName() || actual.Email != identity.GetGitUserEmail() || actual.SSHCommand != identity.GetSSHCommand() {
		t.Fatalf("identity not applied: %+v", actual)
	}
	profile.UpdateRepositorySettingsStatus(owner, "cookiengineer", "project", repo)
	if repo.NeedsIdentityRemediation() {
		t.Fatalf("expected identity drift cleared: %+v", repo)
	}

	// Changing owner identity creates drift and FixIdentity updates it.
	new_identity := types.NewIdentity("other")
	key := filepath.Join(sandbox.Home, ".ssh", "id_other")
	os.WriteFile(key, []byte("key"), 0600)
	new_identity.SetSSHKey(key)
	new_identity.SetGitUserName("Other User")
	new_identity.SetGitUserEmail("other@example.com")
	owner.SetIdentity(new_identity)
	owner.DefaultIdentity = "other"
	profile.UpdateRepositorySettingsStatus(owner, "cookiengineer", "project", repo)
	if !repo.NeedsIdentityRemediation() {
		t.Fatal("expected identity drift after identity change")
	}
	if _, err := actions.FixIdentity(profile, "cookiengineer", "project"); err != nil {
		t.Fatal(err)
	}
	actual = repo.ReadIdentityConfig()
	if actual.Name != "Other User" || actual.Email != "other@example.com" {
		t.Fatalf("identity update failed: %+v", actual)
	}

}

func TestCanFixRemotesRequiresConfiguredOwnerRemotes(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	profile := sandbox.NewProfile(t, settings)

	sandbox.SeedLocalRepo(t, profile, "cookiengineer", "project")
	repo := profile.GetRepository("cookiengineer", "project")
	if repo.CanFixRemotes {
		t.Fatal("CanFixRemotes must be false without configured owner remotes")
	}

	owner.SetRemote(types.NewRemote("origin", "ssh://git@example.com/{{owner}}/{{repo}}.git"))
	profile.UpdateRepositorySettingsStatus(owner, "cookiengineer", "project", repo)
	if !repo.CanFixRemotes {
		t.Fatal("CanFixRemotes must be true with configured owner remotes")
	}

	settings2 := sandbox.NewSettings()
	sandbox.NewProfile(t, settings2)
	// An owner without settings must never expose Fix Remotes.
	ownerless := sandbox.InitWorkingRepo(t, "ownerless", "project")
	_ = ownerless
	profile2 := sandbox.NewProfile(t, settings2)
	profile2.RefreshLocalRepositories()
	profile2.RefreshStatus()
	repo2 := profile2.GetRepository("ownerless", "project")
	if repo2 == nil || repo2.CanFixRemotes {
		t.Fatal("ownerless repository must not expose CanFixRemotes")
	}

}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := make([]byte, 0)
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}
