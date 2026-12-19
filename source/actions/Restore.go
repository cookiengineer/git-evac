package actions

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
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

func Restore(profile *structs.Profile, owner_name string, repo_name string) ([]types.Warning, error) {

	warnings := make([]types.Warning, 0)

	if !utils_strings.IsName(owner_name) || !utils_strings.IsName(repo_name) {
		return warnings, errors.New("Invalid owner or repository name")
	}

	backup_path := filepath.Join(profile.Settings.GetBackup(), owner_name, repo_name+".tar.gz")

	stat0, err0 := os.Stat(backup_path)

	if err0 != nil || stat0.IsDir() || !stat0.Mode().IsRegular() {
		return warnings, errors.New(fmt.Sprintf("Repository Backup \"%s/%s.tar.gz\" does not exist", owner_name, repo_name))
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
