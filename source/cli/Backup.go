package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"git-evac/actions"
	utils_strings "git-evac/utils/strings"
)

func discoverOwnerRepositories(owner_folder string) ([]string, error) {

	entries, err := os.ReadDir(owner_folder)
	if err != nil {
		return nil, err
	}

	repositories := make([]string, 0)

	for _, entry := range entries {

		if !entry.IsDir() {
			continue
		}

		repo_name := entry.Name()
		if !utils_strings.IsName(repo_name) {
			continue
		}

		git_stat, err := os.Stat(filepath.Join(owner_folder, repo_name, ".git"))
		if err == nil && git_stat.IsDir() {
			repositories = append(repositories, repo_name)
		}

	}

	sort.Strings(repositories)

	return repositories, nil

}

// RunBackup backs up every repository of the given owner folders.
func RunBackup(home string, config_path string, targets []string, stdout *os.File, stderr *os.File) int {

	profile, ok := loadHeadlessProfile(home, config_path, stderr)
	if !ok {
		return 1
	}

	exit_code := 0
	repository_root := profile.Settings.GetFolder()

	for _, target := range targets {

		owner_name, owner_folder, err := resolveOwnerFolder(repository_root, target, home)
		if err != nil {
			fmt.Fprintf(stderr, "Backup failed for %q: %v\n", target, err)
			exit_code = 1
			continue
		}

		repositories, err := discoverOwnerRepositories(owner_folder)
		if err != nil {
			fmt.Fprintf(stderr, "Backup failed for %s/%s: %v\n", owner_name, owner_folder, err)
			exit_code = 1
			continue
		}

		if len(repositories) == 0 {
			fmt.Fprintf(stderr, "No repositories found in %s\n", owner_folder)
			exit_code = 1
			continue
		}

		if !profile.HasRepositoryOwner(owner_name) {
			profile.AddRepositoryOwner(owner_name, owner_folder)
		}

		owner := profile.GetRepositoryOwner(owner_name)

		for _, repo_name := range repositories {

			if owner != nil && !profile.HasRepository(owner_name, repo_name) {
				owner.AddRepository(repo_name)
			}

			archive_path, warnings, err := actions.BackupArchive(profile, owner_name, repo_name)

			for _, warning := range warnings {
				fmt.Fprintf(stderr, "Warning: %s (%s)\n", warning.Message, warning.Source)
			}

			if err != nil {
				fmt.Fprintf(stderr, "Backup %s/%s failed: %v\n", owner_name, repo_name, err)
				exit_code = 1
				continue
			}

			fmt.Fprintf(stdout, "Backup %s/%s -> %s\n", owner_name, repo_name, archive_path)

		}

	}

	return exit_code

}
