package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"git-evac-e2e/harness"
	"git-evac/actions"
	"git-evac/cli"
)

func runCLI(t *testing.T, sandbox *harness.Sandbox, args ...string) (int, string, string) {
	t.Helper()

	stdout_file, err := os.CreateTemp(sandbox.Root, "cli-stdout-*")
	if err != nil {
		t.Fatal(err)
	}
	stderr_file, err := os.CreateTemp(sandbox.Root, "cli-stderr-*")
	if err != nil {
		t.Fatal(err)
	}

	code := cli.Run(args, stdout_file, stderr_file)

	stdout_file.Close()
	stderr_file.Close()

	stdout_data, err := os.ReadFile(stdout_file.Name())
	if err != nil {
		t.Fatal(err)
	}
	stderr_data, err := os.ReadFile(stderr_file.Name())
	if err != nil {
		t.Fatal(err)
	}

	return code, string(stdout_data), string(stderr_data)

}

func newCLISandbox(t *testing.T) *harness.Sandbox {

	t.Helper()

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	sandbox.AddIdentity(t, owner)
	sandbox.SaveConfig(t, settings)

	return sandbox

}

func TestCLIBackupAndRestoreOwnerFolder(t *testing.T) {

	sandbox := newCLISandbox(t)

	clean_dir := sandbox.InitWorkingRepo(t, "cookiengineer", "clean-repo")
	dirty_dir := sandbox.InitWorkingRepo(t, "cookiengineer", "dirty-repo")
	detached_dir := sandbox.InitWorkingRepo(t, "cookiengineer", "detached-repo")

	if err := os.WriteFile(filepath.Join(dirty_dir, "local.txt"), []byte("dirty"), 0644); err != nil {
		t.Fatal(err)
	}
	sandbox.RunGit(t, detached_dir, "checkout", "--detach", "HEAD")

	dirty_name, err := actions.BackupFileName("dirty-repo", true)
	if err != nil {
		t.Fatal(err)
	}
	detached_name, err := actions.BackupFileName("detached-repo", true)
	if err != nil {
		t.Fatal(err)
	}

	owner_folder := filepath.Join(sandbox.Software, "cookiengineer")
	code, stdout, stderr := runCLI(t, sandbox, "--config="+sandbox.ConfigPath, "backup", owner_folder)
	if code != 0 {
		t.Fatalf("backup exited with %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}

	expected := []string{
		filepath.Join(sandbox.Backup, "cookiengineer", "clean-repo.tar.gz"),
		filepath.Join(sandbox.Backup, "cookiengineer", dirty_name),
		filepath.Join(sandbox.Backup, "cookiengineer", detached_name),
	}
	for _, path := range expected {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected archive %s: %v", path, err)
		}
		if !strings.Contains(stdout, path) {
			t.Fatalf("expected stdout to mention %s, got:\n%s", path, stdout)
		}
	}
	if _, err := os.Stat(filepath.Join(sandbox.Backup, "cookiengineer", "dirty-repo.tar.gz")); !os.IsNotExist(err) {
		t.Fatal("dirty repository must not produce a clean archive")
	}
	if _, err := os.Stat(filepath.Join(sandbox.Backup, "cookiengineer", "detached-repo.tar.gz")); !os.IsNotExist(err) {
		t.Fatal("detached repository must not produce a clean archive")
	}

	sandbox.RequireInside(t, clean_dir)
	for _, dir := range []string{clean_dir, dirty_dir, detached_dir} {
		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
	}

	backup_owner_folder := filepath.Join(sandbox.Backup, "cookiengineer")
	code, stdout, stderr = runCLI(t, sandbox, "restore", "--config="+sandbox.ConfigPath, backup_owner_folder)
	if code != 0 {
		t.Fatalf("restore exited with %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "Restore cookiengineer/dirty-repo") {
		t.Fatalf("expected restore output for dirty repo, got:\n%s", stdout)
	}

	for _, name := range []string{"clean-repo", "dirty-repo", "detached-repo"} {
		git_stat, err := os.Stat(filepath.Join(sandbox.Software, "cookiengineer", name, ".git"))
		if err != nil || !git_stat.IsDir() {
			t.Fatalf("expected restored repository %s: %v", name, err)
		}
	}

	dirty_data, err := os.ReadFile(filepath.Join(sandbox.Software, "cookiengineer", "dirty-repo", "local.txt"))
	if err != nil || string(dirty_data) != "dirty" {
		t.Fatalf("expected restored local change, got %q err=%v", string(dirty_data), err)
	}

}

func TestCLIRestoreExplicitArchiveAndNewestSelection(t *testing.T) {

	sandbox := newCLISandbox(t)
	repo_dir := sandbox.InitWorkingRepo(t, "cookiengineer", "project")
	owner_folder := filepath.Join(sandbox.Software, "cookiengineer")
	backup_owner_folder := filepath.Join(sandbox.Backup, "cookiengineer")

	// Create a clean backup first.
	code, stdout, stderr := runCLI(t, sandbox, "backup", "--config="+sandbox.ConfigPath, owner_folder)
	if code != 0 {
		t.Fatalf("clean backup exited with %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	clean_archive := filepath.Join(backup_owner_folder, "project.tar.gz")
	if _, err := os.Stat(clean_archive); err != nil {
		t.Fatal(err)
	}

	// Add local changes and create a hostname backup.
	if err := os.WriteFile(filepath.Join(repo_dir, "local.txt"), []byte("dirty"), 0644); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runCLI(t, sandbox, "backup", "--config="+sandbox.ConfigPath, owner_folder)
	if code != 0 {
		t.Fatalf("dirty backup exited with %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	dirty_name, err := actions.BackupFileName("project", true)
	if err != nil {
		t.Fatal(err)
	}
	dirty_archive := filepath.Join(backup_owner_folder, dirty_name)
	if _, err := os.Stat(dirty_archive); err != nil {
		t.Fatal(err)
	}

	// Explicit archive path restores that exact archive.
	if err := os.RemoveAll(repo_dir); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runCLI(t, sandbox, "restore", "--config="+sandbox.ConfigPath, dirty_archive)
	if code != 0 {
		t.Fatalf("explicit restore exited with %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(repo_dir, "local.txt")); err != nil {
		t.Fatalf("expected dirty file after explicit restore: %v", err)
	}

	// Batch restore picks the newest archive: make the clean archive newest.
	now := time.Now()
	old := now.Add(-2 * time.Hour)
	if err := os.Chtimes(dirty_archive, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(clean_archive, now, now); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr = runCLI(t, sandbox, "restore", "--config="+sandbox.ConfigPath, backup_owner_folder)
	if code != 0 {
		t.Fatalf("batch restore exited with %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(repo_dir, "local.txt")); !os.IsNotExist(err) {
		t.Fatal("expected batch restore to choose the newer clean archive")
	}
	if _, err := os.Stat(repo_dir + ".bak"); err != nil {
		t.Fatal("expected existing repository to be preserved as .bak")
	}

	// Make the dirty archive newest again and confirm selection switches.
	if err := os.Chtimes(clean_archive, old, old); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(dirty_archive, now.Add(time.Hour), now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(repo_dir); err != nil {
		t.Fatal(err)
	}
	code, stdout, stderr = runCLI(t, sandbox, "restore", "--config="+sandbox.ConfigPath, backup_owner_folder)
	if code != 0 {
		t.Fatalf("batch restore exited with %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(repo_dir, "local.txt")); err != nil {
		t.Fatalf("expected batch restore to choose the newer dirty archive: %v", err)
	}

}

func TestCLIUsagePathValidationAndPartialFailure(t *testing.T) {

	sandbox := newCLISandbox(t)
	sandbox.InitWorkingRepo(t, "cookiengineer", "project")
	owner_folder := filepath.Join(sandbox.Software, "cookiengineer")

	code, stdout, stderr := runCLI(t, sandbox, "help")
	if code != 0 || !strings.Contains(stdout, "serve") || !strings.Contains(stdout, "backup") || !strings.Contains(stdout, "restore") {
		t.Fatalf("unexpected help output: code=%d stdout=\n%s stderr=\n%s", code, stdout, stderr)
	}

	code, _, stderr = runCLI(t, sandbox, "unknown-action")
	if code != 2 || !strings.Contains(stderr, "Unknown action") {
		t.Fatalf("expected unknown action error: code=%d stderr=%s", code, stderr)
	}

	code, _, stderr = runCLI(t, sandbox, "backup", "--config="+sandbox.ConfigPath)
	if code != 2 || !strings.Contains(stderr, "requires at least one path") {
		t.Fatalf("expected missing path error: code=%d stderr=%s", code, stderr)
	}

	code, _, stderr = runCLI(t, sandbox, "backup", "--config="+sandbox.ConfigPath, sandbox.Software)
	if code != 1 || !strings.Contains(stderr, "not an owner folder directly inside") {
		t.Fatalf("expected invalid owner folder error: code=%d stderr=%s", code, stderr)
	}

	code, stdout, stderr = runCLI(t, sandbox,
		"backup",
		"--config="+sandbox.ConfigPath,
		owner_folder,
		filepath.Join(sandbox.Software, "missing-owner"),
	)
	if code != 1 {
		t.Fatalf("expected partial failure exit 1, got %d\nstdout:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
	if !strings.Contains(stderr, "missing-owner") {
		t.Fatalf("expected missing owner error in stderr, got:\n%s", stderr)
	}
	if _, err := os.Stat(filepath.Join(sandbox.Backup, "cookiengineer", "project.tar.gz")); err != nil {
		t.Fatalf("expected valid target to still be backed up: %v", err)
	}

	code, _, stderr = runCLI(t, sandbox, "restore", "--config="+sandbox.ConfigPath, sandbox.Software)
	if code != 1 || !strings.Contains(stderr, "directly inside") {
		t.Fatalf("expected restore path validation error: code=%d stderr=%s", code, stderr)
	}

}
