package actions

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"git-evac/structs"
	"git-evac/types"
	utils_strings "git-evac/utils/strings"
)

func validateTarMembers(combined string, repo_name string) error {

	for _, raw := range strings.Split(combined, "\n") {

		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}

		if strings.ContainsRune(entry, '\x00') {
			return errors.New("backup archive contains NUL byte in member name")
		}

		if strings.HasPrefix(entry, "/") || strings.HasPrefix(entry, "../") || entry == ".." {
			return errors.New("backup archive contains unsafe member path \"" + entry + "\"")
		}

		cleaned := path.Clean(entry)

		if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
			return errors.New("backup archive contains unsafe member path \"" + entry + "\"")
		}

		if cleaned != repo_name && !strings.HasPrefix(cleaned, repo_name+"/") {
			return errors.New("backup archive contains unexpected member \"" + entry + "\"")
		}

	}

	return nil

}

type backupCandidate struct {
	Path     string
	Name     string
	Hostname string
	ModTime  time.Time
}

func backupPathMissingError(owner_name string, repo_name string) error {
	return errors.New(fmt.Sprintf("Repository Backup \"%s/%s.tar.gz\" does not exist", owner_name, repo_name))
}

// ResolveBackupPath returns the canonical <repo>.tar.gz backup when present.
// Otherwise it resolves the newest <repo>@<hostname>.tar.gz backup.
func ResolveBackupPath(profile *structs.Profile, owner_name string, repo_name string) (string, error) {

	if !utils_strings.IsName(owner_name) || !utils_strings.IsName(repo_name) {
		return "", errors.New("Invalid owner or repository name")
	}

	backup_folder := filepath.Join(profile.Settings.GetBackup(), owner_name)
	primary_path := filepath.Join(backup_folder, repo_name+backupSuffix)

	if stat, err := os.Stat(primary_path); err == nil && !stat.IsDir() && stat.Mode().IsRegular() {
		return primary_path, nil
	}

	entries, err := os.ReadDir(backup_folder)
	if err != nil {
		if os.IsNotExist(err) {
			return "", backupPathMissingError(owner_name, repo_name)
		}
		return "", err
	}

	candidates := make([]backupCandidate, 0)

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		repo, hostname, ok := parseBackupFileName(entry.Name())
		if !ok || repo != repo_name {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return "", err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		candidates = append(candidates, backupCandidate{
			Path:     filepath.Join(backup_folder, entry.Name()),
			Name:     entry.Name(),
			Hostname: hostname,
			ModTime:  info.ModTime(),
		})
	}

	if len(candidates) == 0 {
		return "", backupPathMissingError(owner_name, repo_name)
	}

	sort.Slice(candidates, func(i int, j int) bool {
		if !candidates[i].ModTime.Equal(candidates[j].ModTime) {
			return candidates[i].ModTime.After(candidates[j].ModTime)
		}
		left_canonical := candidates[i].Hostname == ""
		right_canonical := candidates[j].Hostname == ""
		if left_canonical != right_canonical {
			return left_canonical
		}
		return candidates[i].Name < candidates[j].Name
	})

	return candidates[0].Path, nil

}

// RestoreArchive restores a repository from an explicit backup archive path.
func RestoreArchive(profile *structs.Profile, owner_name string, repo_name string, backup_path string) ([]types.Warning, error) {

	warnings := make([]types.Warning, 0)

	if !utils_strings.IsName(owner_name) || !utils_strings.IsName(repo_name) {
		return warnings, errors.New("Invalid owner or repository name")
	}

	stat0, err0 := os.Stat(backup_path)
	if err0 != nil || stat0.IsDir() || !stat0.Mode().IsRegular() {
		return warnings, errors.New(fmt.Sprintf("Backup archive \"%s\" does not exist", backup_path))
	}

	// Validate archive contents before touching the live repository.
	list_result, list_err := runCommand("tar", "", "-tzf", backup_path)
	if list_err != nil {
		return warnings, commandError(list_result, list_err, "Failed to inspect backup archive")
	}

	if err := validateTarMembers(list_result.Stdout, repo_name); err != nil {
		return warnings, err
	}

	owner_folder := filepath.Join(profile.Settings.GetFolder(), owner_name)
	target_folder := filepath.Join(owner_folder, repo_name)

	if err := os.MkdirAll(owner_folder, 0755); err != nil {
		return warnings, err
	}

	temp_dir, err := os.MkdirTemp(owner_folder, ".restore-*")
	if err != nil {
		return warnings, err
	}
	defer os.RemoveAll(temp_dir)

	extract_result, extract_err := runCommand("tar", temp_dir, "-xzf", backup_path, "-C", temp_dir, "--", repo_name)
	if extract_err != nil {
		return warnings, commandError(extract_result, extract_err, "Failed to extract backup archive")
	}

	extracted_folder := filepath.Join(temp_dir, repo_name)
	extracted_git := filepath.Join(extracted_folder, ".git")
	git_stat, git_err := os.Stat(extracted_git)

	if git_err != nil || !git_stat.IsDir() {
		return warnings, errors.New("Backup archive does not contain a valid Git repository")
	}

	moved_existing := ""
	moved_target := ""

	if _, err := os.Stat(target_folder); err == nil {

		backup_target := target_folder + ".bak"

		if _, err := os.Stat(backup_target); err == nil {
			backup_target = fmt.Sprintf("%s.bak-%s", target_folder, time.Now().UTC().Format("20060102T150405.000000000"))
			warnings = append(warnings, types.Warning{
				Kind:    "restore",
				Message: "Existing repository backup already existed; preserved old backup with a timestamped name",
				Source:  backup_target,
			})
		}

		if err := os.Rename(target_folder, backup_target); err != nil {
			return warnings, err
		}

		moved_existing = target_folder
		moved_target = backup_target

	}

	if err := os.Rename(extracted_folder, target_folder); err != nil {
		if moved_existing != "" && moved_target != "" {
			os.Rename(moved_target, moved_existing)
		}
		return warnings, err
	}

	// Re-register the restored repository in the in-memory profile.
	if !profile.HasRepositoryOwner(owner_name) {
		profile.AddRepositoryOwner(owner_name, owner_folder)
	}

	owner := profile.GetRepositoryOwner(owner_name)
	repository := profile.GetRepository(owner_name, repo_name)

	if repository == nil && owner != nil {
		owner.AddRepository(repo_name)
		repository = owner.GetRepository(repo_name)
	}

	if repository != nil {
		repository.SetService(false)
		repository.Status()
		profile.UpdateRepositorySettingsStatus(profile.Settings.GetOwner(owner_name), owner_name, repo_name, repository)
	}

	return warnings, nil

}

// RestoreArchiveFile restores a backup archive located directly inside an
// owner folder below the configured backup root.
func RestoreArchiveFile(profile *structs.Profile, archive_path string) ([]types.Warning, error) {

	warnings := make([]types.Warning, 0)
	backup_root := filepath.Clean(profile.Settings.GetBackup())
	archive := filepath.Clean(archive_path)
	owner_folder := filepath.Dir(archive)

	if filepath.Dir(owner_folder) != backup_root {
		return warnings, errors.New("Backup archive must be inside an owner folder below the configured backup folder")
	}

	owner_name := filepath.Base(owner_folder)
	if !utils_strings.IsName(owner_name) {
		return warnings, errors.New("Invalid owner name in backup archive path")
	}

	repo_name, _, ok := parseBackupFileName(filepath.Base(archive))
	if !ok {
		return warnings, errors.New("Invalid backup archive filename \"" + filepath.Base(archive) + "\"")
	}

	return RestoreArchive(profile, owner_name, repo_name, archive)

}

func Restore(profile *structs.Profile, owner_name string, repo_name string) ([]types.Warning, error) {

	warnings := make([]types.Warning, 0)

	if !utils_strings.IsName(owner_name) || !utils_strings.IsName(repo_name) {
		return warnings, errors.New("Invalid owner or repository name")
	}

	backup_path, err := ResolveBackupPath(profile, owner_name, repo_name)
	if err != nil {
		return warnings, err
	}

	return RestoreArchive(profile, owner_name, repo_name, backup_path)

}
