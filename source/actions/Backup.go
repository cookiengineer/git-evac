package actions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"git-evac/structs"
	"git-evac/types"
	utils_strings "git-evac/utils/strings"
)

// Backup creates an atomic tar.gz archive of the repository. The previous
// primary archive is rotated to <name>.tar.gz.bak after the new archive has
// been successfully created.
func Backup(profile *structs.Profile, owner_name string, repo_name string) ([]types.Warning, error) {

	warnings := make([]types.Warning, 0)

	if !utils_strings.IsName(owner_name) || !utils_strings.IsName(repo_name) {
		return warnings, errors.New("Invalid owner or repository name")
	}

	if !profile.HasRepository(owner_name, repo_name) {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" does not exist", owner_name, repo_name))
	}

	repository := profile.GetRepository(owner_name, repo_name)

	if repository == nil {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" does not exist", owner_name, repo_name))
	}

	repository.Status()

	if !repository.IsCloned() {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" is not cloned", owner_name, repo_name))
	}

	workdir := repository.WorkDir()
	owner_folder := filepath.Dir(workdir)
	repo_folder_name := filepath.Base(workdir)
	backup_folder := filepath.Join(profile.Settings.GetBackup(), owner_name)

	if err := os.MkdirAll(backup_folder, 0700); err != nil {
		return warnings, err
	}

	primary_path := filepath.Join(backup_folder, repo_name+".tar.gz")
	backup_path := primary_path + ".bak"

	temp_file, err := os.CreateTemp(backup_folder, "."+repo_name+".tar.gz-*.tmp")
	if err != nil {
		return warnings, err
	}

	temp_path := temp_file.Name()
	temp_file.Close()
	os.Remove(temp_path)
	defer os.Remove(temp_path)

	result, err := runCommand("tar", owner_folder, "-czf", temp_path, "-C", owner_folder, "--", repo_folder_name)
	if err != nil {
		return warnings, commandError(result, err, "Failed to create backup archive")
	}

	sync_file, err := os.OpenFile(temp_path, os.O_RDONLY, 0)
	if err == nil {
		sync_file.Sync()
		sync_file.Close()
	}

	if _, err := os.Stat(primary_path); err == nil {
		os.Remove(backup_path)
		if err := os.Rename(primary_path, backup_path); err != nil {
			return warnings, err
		}
	}

	if err := os.Rename(temp_path, primary_path); err != nil {
		// Try to restore the previous primary if the final rename failed.
		if _, stat_err := os.Stat(backup_path); stat_err == nil {
			os.Rename(backup_path, primary_path)
		}
		return warnings, err
	}

	profile.RefreshBackups()

	return warnings, nil

}
