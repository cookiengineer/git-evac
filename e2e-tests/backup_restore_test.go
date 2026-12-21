package e2e

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"git-evac-e2e/harness"
	"git-evac/actions"
)

func TestBackupRotationAndAtomicity(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	sandbox.AddIdentity(t, owner)
	profile := sandbox.NewProfile(t, settings)

	repo_dir := sandbox.SeedLocalRepo(t, profile, "cookiengineer", "project")
	sandbox.CommitFile(t, repo_dir, "state.txt", "first")

	warnings, err := actions.Backup(profile, "cookiengineer", "project")
	if err != nil || len(warnings) != 0 {
		t.Fatalf("first backup failed: warnings=%+v err=%v", warnings, err)
	}

	primary := filepath.Join(sandbox.Backup, "cookiengineer", "project.tar.gz")
	backup := primary + ".bak"
	sandbox.RequireInside(t, primary)
	if _, err := os.Stat(primary); err != nil {
		t.Fatal("primary backup missing")
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Fatal("backup rotation file should not exist yet")
	}
	first_hash := fileHash(t, primary)

	// Change repo and create a second backup: previous primary becomes .bak.
	sandbox.CommitFile(t, repo_dir, "state.txt", "second")
	if _, err := actions.Backup(profile, "cookiengineer", "project"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatal("expected .bak rotation after second backup")
	}
	if fileHash(t, backup) != first_hash {
		t.Fatal("expected .bak to contain first backup")
	}
	second_hash := fileHash(t, primary)
	if second_hash == first_hash {
		t.Fatal("expected primary to change after second backup")
	}

	// Third backup shifts the second archive into .bak.
	sandbox.CommitFile(t, repo_dir, "state.txt", "third")
	if _, err := actions.Backup(profile, "cookiengineer", "project"); err != nil {
		t.Fatal(err)
	}
	if fileHash(t, backup) != second_hash {
		t.Fatal("expected .bak to contain second backup")
	}

	// A backup failure must leave the existing primary and .bak untouched.
	primary_before := fileHash(t, primary)
	bak_before := fileHash(t, backup)
	os.Chmod(repo_dir, 0500)
	os.Chmod(filepath.Join(repo_dir, ".git"), 0500)
	defer func() {
		os.Chmod(repo_dir, 0700)
		os.Chmod(filepath.Join(repo_dir, ".git"), 0700)
	}()
	// Force tar failure by making the backup directory read-only? That would
	// prevent temp creation; instead remove repository directory while the
	// profile still references it, which makes tar fail.
	os.Rename(repo_dir, repo_dir+".moved")
	_, err = actions.Backup(profile, "cookiengineer", "project")
	os.Rename(repo_dir+".moved", repo_dir)
	if err == nil {
		t.Fatal("expected backup failure for missing repository")
	}
	if fileHash(t, primary) != primary_before || fileHash(t, backup) != bak_before {
		t.Fatal("failed backup modified existing archives")
	}
	entries, _ := os.ReadDir(filepath.Dir(primary))
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".tmp") {
			t.Fatalf("leftover temp archive: %s", entry.Name())
		}
	}

}

func TestRestoreBackupOnlyAndExistingRepo(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	sandbox.AddIdentity(t, owner)
	profile := sandbox.NewProfile(t, settings)

	repo_dir := sandbox.SeedLocalRepo(t, profile, "cookiengineer", "project")
	sandbox.CommitFile(t, repo_dir, "state.txt", "backup-state")

	if _, err := actions.Backup(profile, "cookiengineer", "project"); err != nil {
		t.Fatal(err)
	}

	// Simulate fresh profile with no known owners/repositories: backup-only restore.
	os.RemoveAll(repo_dir)
	fresh_profile := sandbox.NewProfile(t, settings)
	if fresh_profile.HasRepositoryOwner("cookiengineer") {
		t.Fatal("expected empty fresh profile")
	}

	if _, err := actions.Restore(fresh_profile, "cookiengineer", "project"); err != nil {
		t.Fatalf("backup-only restore failed: %v", err)
	}

	restored_file := filepath.Join(sandbox.Software, "cookiengineer", "project", "state.txt")
	data, err := os.ReadFile(restored_file)
	if err != nil || string(data) != "backup-state" {
		t.Fatalf("restored file invalid: %q err=%v", string(data), err)
	}
	if fresh_profile.GetRepository("cookiengineer", "project") == nil {
		t.Fatal("restored repo was not registered")
	}

	// Restore over an existing repository moves it to .bak.
	sandbox.CommitFile(t, repo_dir, "state.txt", "live-state")
	if _, err := actions.Restore(fresh_profile, "cookiengineer", "project"); err != nil {
		t.Fatalf("restore over existing repo failed: %v", err)
	}
	data, _ = os.ReadFile(restored_file)
	if string(data) != "backup-state" {
		t.Fatalf("expected backup contents after restore, got %q", string(data))
	}
	bak_dir := repo_dir + ".bak"
	if _, err := os.Stat(bak_dir); err != nil {
		t.Fatal("expected original repository to be preserved as .bak")
	}
	live_backup, _ := os.ReadFile(filepath.Join(bak_dir, "state.txt"))
	if string(live_backup) != "live-state" {
		t.Fatalf("unexpected .bak contents: %q", string(live_backup))
	}

	// Restoring again must not destroy the existing .bak directory.
	warnings, err := actions.Restore(fresh_profile, "cookiengineer", "project")
	if err != nil {
		t.Fatalf("second restore with existing .bak failed: %v", err)
	}
	if len(warnings) == 0 {
		t.Fatal("expected warning about timestamped backup directory")
	}
	matches, _ := filepath.Glob(repo_dir + ".bak-*")
	if len(matches) != 1 {
		t.Fatalf("expected a timestamped backup directory, got %v", matches)
	}
	sandbox.RequireInside(t, matches[0])

}

func TestRestoreRejectsMaliciousArchive(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	sandbox.AddIdentity(t, owner)
	profile := sandbox.NewProfile(t, settings)

	backup_dir := filepath.Join(sandbox.Backup, "cookiengineer")
	os.MkdirAll(backup_dir, 0700)
	backup_path := filepath.Join(backup_dir, "project.tar.gz")

	file, err := os.Create(backup_path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(file)
	tw := tar.NewWriter(gz)
	payload := []byte("pwned")
	if err := tw.WriteHeader(&tar.Header{Name: "../escaped.txt", Mode: 0644, Size: int64(len(payload))}); err != nil {
		t.Fatal(err)
	}
	tw.Write(payload)
	tw.Close()
	gz.Close()
	file.Close()

	_, err = actions.Restore(profile, "cookiengineer", "project")
	if err == nil {
		t.Fatal("expected restore to reject traversal archive")
	}
	if _, stat_err := os.Stat(filepath.Join(sandbox.Software, "escaped.txt")); !os.IsNotExist(stat_err) {
		t.Fatal("restore wrote outside target repository")
	}
	if _, stat_err := os.Stat(filepath.Join(sandbox.Root, "escaped.txt")); !os.IsNotExist(stat_err) {
		t.Fatal("restore wrote outside sandbox root")
	}

}

func TestRestoreRejectsArchiveWithoutGitDir(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	sandbox.AddIdentity(t, owner)
	profile := sandbox.NewProfile(t, settings)

	backup_dir := filepath.Join(sandbox.Backup, "cookiengineer")
	os.MkdirAll(backup_dir, 0700)
	backup_path := filepath.Join(backup_dir, "project.tar.gz")

	tmp_dir := filepath.Join(sandbox.Root, "tmp-archive")
	os.MkdirAll(filepath.Join(tmp_dir, "project"), 0700)
	os.WriteFile(filepath.Join(tmp_dir, "project", "file.txt"), []byte("x"), 0644)
	cmd := exec.Command("tar", "-czf", backup_path, "-C", tmp_dir, "project")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("tar: %v %s", err, string(out))
	}

	if _, err := actions.Restore(profile, "cookiengineer", "project"); err == nil {
		t.Fatal("expected restore to reject non-git archive")
	}
	if _, err := os.Stat(filepath.Join(sandbox.Software, "cookiengineer", "project")); !os.IsNotExist(err) {
		t.Fatal("partially restored directory should not exist")
	}

}

func fileHash(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestBackupHostnameNamingForLocalChangesAndFixStates(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	sandbox.AddIdentity(t, owner)
	profile := sandbox.NewProfile(t, settings)

	clean_dir := sandbox.SeedLocalRepo(t, profile, "cookiengineer", "clean")
	dirty_dir := sandbox.SeedLocalRepo(t, profile, "cookiengineer", "dirty")
	detached_dir := sandbox.SeedLocalRepo(t, profile, "cookiengineer", "detached")

	if err := os.WriteFile(filepath.Join(dirty_dir, "local.txt"), []byte("changed"), 0644); err != nil {
		t.Fatal(err)
	}
	sandbox.RunGit(t, clean_dir, "status")
	sandbox.RunGit(t, detached_dir, "checkout", "--detach", "HEAD")

	dirty_name, err := actions.BackupFileName("dirty", true)
	if err != nil {
		t.Fatal(err)
	}
	detached_name, err := actions.BackupFileName("detached", true)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := actions.Backup(profile, "cookiengineer", "clean"); err != nil {
		t.Fatal(err)
	}
	if _, err := actions.Backup(profile, "cookiengineer", "dirty"); err != nil {
		t.Fatal(err)
	}
	if _, err := actions.Backup(profile, "cookiengineer", "detached"); err != nil {
		t.Fatal(err)
	}

	clean_archive := filepath.Join(sandbox.Backup, "cookiengineer", "clean.tar.gz")
	dirty_archive := filepath.Join(sandbox.Backup, "cookiengineer", dirty_name)
	detached_archive := filepath.Join(sandbox.Backup, "cookiengineer", detached_name)

	for _, path := range []string{clean_archive, dirty_archive, detached_archive} {
		if _, err := os.Stat(path); err != nil {
			t.Fatalf("expected backup archive %s: %v", path, err)
		}
	}
	for _, path := range []string{
		filepath.Join(sandbox.Backup, "cookiengineer", "dirty.tar.gz"),
		filepath.Join(sandbox.Backup, "cookiengineer", "detached.tar.gz"),
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("did not expect canonical archive %s", path)
		}
	}

	// Dirty archives rotate independently of clean archives.
	first_hash := fileHash(t, dirty_archive)
	if err := os.WriteFile(filepath.Join(dirty_dir, "local.txt"), []byte("changed-again"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, err := actions.Backup(profile, "cookiengineer", "dirty"); err != nil {
		t.Fatal(err)
	}
	if fileHash(t, dirty_archive+".bak") != first_hash {
		t.Fatal("expected dirty archive rotation into .bak")
	}
	if fileHash(t, dirty_archive) == first_hash {
		t.Fatal("expected new dirty archive contents")
	}
	if _, err := os.Stat(clean_archive + ".bak"); !os.IsNotExist(err) {
		t.Fatal("dirty backup rotation must not affect the clean archive")
	}

}

func TestRestoreHostnameBackup(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	sandbox.AddIdentity(t, owner)
	profile := sandbox.NewProfile(t, settings)

	repo_dir := sandbox.SeedLocalRepo(t, profile, "cookiengineer", "project")
	if err := os.WriteFile(filepath.Join(repo_dir, "local.txt"), []byte("dirty-state"), 0644); err != nil {
		t.Fatal(err)
	}

	if _, err := actions.Backup(profile, "cookiengineer", "project"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(sandbox.Backup, "cookiengineer", "project.tar.gz")); !os.IsNotExist(err) {
		t.Fatal("dirty repository should only have a hostname backup")
	}

	if err := os.RemoveAll(repo_dir); err != nil {
		t.Fatal(err)
	}

	fresh_profile := sandbox.NewProfile(t, settings)
	if _, err := actions.Restore(fresh_profile, "cookiengineer", "project"); err != nil {
		t.Fatalf("restore from hostname backup failed: %v", err)
	}

	restored, err := os.ReadFile(filepath.Join(sandbox.Software, "cookiengineer", "project", "local.txt"))
	if err != nil || string(restored) != "dirty-state" {
		t.Fatalf("restored local change invalid: %q err=%v", string(restored), err)
	}

}
