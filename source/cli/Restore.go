package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"git-evac/actions"
	utils_strings "git-evac/utils/strings"
)

type restoreCandidate struct {
	Path     string
	Name     string
	Hostname string
	ModTime  time.Time
}

func selectRestoreCandidate(candidates []restoreCandidate) restoreCandidate {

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

	return candidates[0]

}

func resolveRestoreTarget(backup_root string, target string, home string) (string, bool, error) {

	backup_root = filepath.Clean(backup_root)
	candidate := ""

	if !strings.ContainsAny(target, `/\~`) {
		if !utils_strings.IsName(target) {
			return "", false, errors.New("Invalid backup owner or archive name \"" + target + "\"")
		}
		candidate = filepath.Join(backup_root, target)
	} else {
		path, err := normalizeTargetPath(target, home)
		if err != nil {
			return "", false, err
		}
		candidate = path
	}

	candidate = filepath.Clean(candidate)

	stat, err := os.Stat(candidate)
	if err != nil {
		if os.IsNotExist(err) {
			return "", false, errors.New("Restore path \"" + candidate + "\" does not exist")
		}
		return "", false, err
	}

	if stat.IsDir() {
		if filepath.Dir(candidate) != backup_root {
			return "", false, errors.New("Path \"" + candidate + "\" is not an owner folder directly inside \"" + backup_root + "\"")
		}
		owner_name := filepath.Base(candidate)
		if !utils_strings.IsName(owner_name) {
			return "", false, errors.New("Invalid owner name \"" + owner_name + "\"")
		}
		return candidate, true, nil
	}

	if !stat.Mode().IsRegular() {
		return "", false, errors.New("Restore path \"" + candidate + "\" is not a folder or archive file")
	}

	owner_folder := filepath.Dir(candidate)
	if filepath.Dir(owner_folder) != backup_root {
		return "", false, errors.New("Backup archive \"" + candidate + "\" must be inside an owner folder below \"" + backup_root + "\"")
	}

	owner_name := filepath.Base(owner_folder)
	if !utils_strings.IsName(owner_name) {
		return "", false, errors.New("Invalid owner name \"" + owner_name + "\"")
	}

	if _, _, ok := actions.ParseBackupFileName(filepath.Base(candidate)); !ok {
		return "", false, errors.New("Invalid backup archive filename \"" + filepath.Base(candidate) + "\"")
	}

	return candidate, false, nil

}

func RunRestore(home string, config_path string, targets []string, stdout *os.File, stderr *os.File) int {

	profile, ok := loadHeadlessProfile(home, config_path, stderr)
	if !ok {
		return 1
	}

	exit_code := 0
	backup_root := profile.Settings.GetBackup()

	for _, target := range targets {

		resolved, is_dir, err := resolveRestoreTarget(backup_root, target, home)
		if err != nil {
			fmt.Fprintf(stderr, "Restore failed for %q: %v\n", target, err)
			exit_code = 1
			continue
		}

		if !is_dir {

			owner_name := filepath.Base(filepath.Dir(resolved))
			repo_name, _, _ := actions.ParseBackupFileName(filepath.Base(resolved))

			warnings, err := actions.RestoreArchiveFile(profile, resolved)
			for _, warning := range warnings {
				fmt.Fprintf(stderr, "Warning: %s (%s)\n", warning.Message, warning.Source)
			}

			if err != nil {
				fmt.Fprintf(stderr, "Restore %s/%s failed: %v\n", owner_name, repo_name, err)
				exit_code = 1
				continue
			}

			fmt.Fprintf(stdout, "Restore %s/%s <- %s\n", owner_name, repo_name, resolved)
			continue

		}

		owner_name := filepath.Base(resolved)
		entries, err := os.ReadDir(resolved)
		if err != nil {
			fmt.Fprintf(stderr, "Restore failed for %s/%s: %v\n", owner_name, resolved, err)
			exit_code = 1
			continue
		}

		groups := make(map[string][]restoreCandidate)

		for _, entry := range entries {

			if entry.IsDir() {
				continue
			}

			repo_name, hostname, ok := actions.ParseBackupFileName(entry.Name())
			if !ok {
				continue
			}

			info, err := entry.Info()
			if err != nil {
				fmt.Fprintf(stderr, "Restore failed for %s/%s: %v\n", owner_name, repo_name, err)
				exit_code = 1
				continue
			}

			if !info.Mode().IsRegular() {
				continue
			}

			groups[repo_name] = append(groups[repo_name], restoreCandidate{
				Path:     filepath.Join(resolved, entry.Name()),
				Name:     entry.Name(),
				Hostname: hostname,
				ModTime:  info.ModTime(),
			})

		}

		if len(groups) == 0 {
			fmt.Fprintf(stderr, "No backup archives found in %s\n", resolved)
			exit_code = 1
			continue
		}

		repo_names := make([]string, 0, len(groups))
		for repo_name := range groups {
			repo_names = append(repo_names, repo_name)
		}
		sort.Strings(repo_names)

		for _, repo_name := range repo_names {

			candidate := selectRestoreCandidate(groups[repo_name])
			warnings, err := actions.RestoreArchiveFile(profile, candidate.Path)

			for _, warning := range warnings {
				fmt.Fprintf(stderr, "Warning: %s (%s)\n", warning.Message, warning.Source)
			}

			if err != nil {
				fmt.Fprintf(stderr, "Restore %s/%s failed: %v\n", owner_name, repo_name, err)
				exit_code = 1
				continue
			}

			fmt.Fprintf(stdout, "Restore %s/%s <- %s\n", owner_name, repo_name, candidate.Path)

		}

	}

	return exit_code

}
