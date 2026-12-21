package actions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"git-evac/structs"
	"git-evac/types"
	utils_strings "git-evac/utils/strings"
)

const backupSuffix = ".tar.gz"

// hostnameProvider is separated so tests can override the hostname.
var hostnameProvider = os.Hostname

func isBackupHostname(value string) bool {

	if value == "" || len(value) > 100 {
		return false
	}

	for n := 0; n < len(value); n++ {
		chr := value[n]
		if (chr >= 'a' && chr <= 'z') || (chr >= 'A' && chr <= 'Z') || (chr >= '0' && chr <= '9') {
			continue
		}
		if chr == '.' || chr == '-' || chr == '_' {
			continue
		}
		return false
	}

	if value[0] == '.' || value[0] == '-' || value[0] == '_' {
		return false
	}

	last := value[len(value)-1]
	if last == '.' || last == '-' || last == '_' {
		return false
	}

	return true

}

func sanitizeBackupHostname(raw string) string {

	raw = strings.TrimSpace(raw)
	var builder strings.Builder

	for _, chr := range raw {
		if (chr >= 'a' && chr <= 'z') || (chr >= 'A' && chr <= 'Z') || (chr >= '0' && chr <= '9') || chr == '.' || chr == '-' || chr == '_' {
			builder.WriteRune(chr)
		} else {
			builder.WriteByte('-')
		}
	}

	result := strings.Trim(builder.String(), ".-_")

	if len(result) > 100 {
		result = strings.Trim(result[0:100], ".-_")
	}

	if !isBackupHostname(result) {
		return ""
	}

	return result

}

func backupHostname() (string, error) {

	raw, err := hostnameProvider()
	if err != nil {
		return "", errors.New("Failed to determine hostname for backup: " + err.Error())
	}

	hostname := sanitizeBackupHostname(raw)
	if hostname == "" {
		return "", errors.New("Failed to determine a valid hostname for backup")
	}

	return hostname, nil

}

// BackupFileName returns the archive filename for a repository. Repositories
// with local changes or fix states are tracked per hostname.
func BackupFileName(repo_name string, needs_hostname bool) (string, error) {

	if !utils_strings.IsName(repo_name) {
		return "", errors.New("Invalid repository name")
	}

	if !needs_hostname {
		return repo_name + backupSuffix, nil
	}

	hostname, err := backupHostname()
	if err != nil {
		return "", err
	}

	return repo_name + "@" + hostname + backupSuffix, nil

}

func parseBackupFileName(filename string) (string, string, bool) {

	if filename == "" || filename != filepath.Base(filename) || !strings.HasSuffix(filename, backupSuffix) {
		return "", "", false
	}

	base := strings.TrimSuffix(filename, backupSuffix)

	if utils_strings.IsName(base) {
		return base, "", true
	}

	repo_name, hostname, found := strings.Cut(base, "@")
	if found && utils_strings.IsName(repo_name) && isBackupHostname(hostname) {
		return repo_name, hostname, true
	}

	return "", "", false

}

// ParseBackupFileName extracts the logical repository name and optional
// hostname from a backup archive filename.
func ParseBackupFileName(filename string) (string, string, bool) {
	return parseBackupFileName(filename)
}

func backupNeedsHostname(repository *types.Repository) bool {
	return repository.NeedsCommit() || repository.NeedsFix()
}

// Backup creates an atomic tar.gz archive of the repository. Repositories with
// local changes or fix states use <repo>@<hostname>.tar.gz; clean repositories
// use <repo>.tar.gz. The previous primary archive of the same name is rotated
// to <name>.tar.gz.bak after the new archive has been successfully created.
func Backup(profile *structs.Profile, owner_name string, repo_name string) ([]types.Warning, error) {
	_, warnings, err := BackupArchive(profile, owner_name, repo_name)
	return warnings, err
}

// BackupArchive performs Backup and returns the path of the archive that was
// written on success.
func BackupArchive(profile *structs.Profile, owner_name string, repo_name string) (string, []types.Warning, error) {

	warnings := make([]types.Warning, 0)

	if !utils_strings.IsName(owner_name) || !utils_strings.IsName(repo_name) {
		return "", warnings, errors.New("Invalid owner or repository name")
	}

	if !profile.HasRepository(owner_name, repo_name) {
		return "", warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" does not exist", owner_name, repo_name))
	}

	repository := profile.GetRepository(owner_name, repo_name)

	if repository == nil {
		return "", warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" does not exist", owner_name, repo_name))
	}

	repository.Status()

	if !repository.IsCloned() {
		return "", warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" is not cloned", owner_name, repo_name))
	}

	file_name, err := BackupFileName(repo_name, backupNeedsHostname(repository))
	if err != nil {
		return "", warnings, err
	}

	workdir := repository.WorkDir()
	owner_folder := filepath.Dir(workdir)
	repo_folder_name := filepath.Base(workdir)
	backup_folder := filepath.Join(profile.Settings.GetBackup(), owner_name)

	if err := os.MkdirAll(backup_folder, 0700); err != nil {
		return "", warnings, err
	}

	primary_path := filepath.Join(backup_folder, file_name)
	backup_path := primary_path + ".bak"

	temp_file, err := os.CreateTemp(backup_folder, "."+repo_name+".tar.gz-*.tmp")
	if err != nil {
		return "", warnings, err
	}

	temp_path := temp_file.Name()
	temp_file.Close()
	os.Remove(temp_path)
	defer os.Remove(temp_path)

	result, err := runCommand("tar", owner_folder, "-czf", temp_path, "-C", owner_folder, "--", repo_folder_name)
	if err != nil {
		return "", warnings, commandError(result, err, "Failed to create backup archive")
	}

	sync_file, err := os.OpenFile(temp_path, os.O_RDONLY, 0)
	if err == nil {
		sync_file.Sync()
		sync_file.Close()
	}

	if _, err := os.Stat(primary_path); err == nil {
		os.Remove(backup_path)
		if err := os.Rename(primary_path, backup_path); err != nil {
			return "", warnings, err
		}
	}

	if err := os.Rename(temp_path, primary_path); err != nil {
		// Try to restore the previous primary if the final rename failed.
		if _, stat_err := os.Stat(backup_path); stat_err == nil {
			os.Rename(backup_path, primary_path)
		}
		return "", warnings, err
	}

	profile.RefreshBackups()

	return primary_path, warnings, nil

}
