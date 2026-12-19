package actions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"git-evac/structs"
	"git-evac/types"
	gitutil "git-evac/utils/git"
	utils_strings "git-evac/utils/strings"
)

func resolveOriginURL(profile *structs.Profile, owner_name string, repo_name string, repository *types.Repository) string {

	if repository != nil {
		if remote := repository.GetRemote("origin"); remote != nil && remote.GetURL() != "" {
			return remote.GetURL()
		}
	}

	settings_owner := profile.Settings.GetOwner(owner_name)

	if settings_owner != nil {
		effective := settings_owner.Effective(repo_name)
		if effective != nil {
			if remote := effective.GetRemote("origin"); remote != nil {
				return remote.ToURL(owner_name, repo_name)
			}
		}
	}

	return ""

}

func Clone(profile *structs.Profile, owner_name string, repo_name string) ([]types.Warning, error) {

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

	folder := repository.GetFolder()
	workdir := repository.WorkDir()

	if stat, err := os.Stat(folder); err == nil && stat.IsDir() {
		return Pull(profile, owner_name, repo_name)
	} else if err != nil && !os.IsNotExist(err) {
		return warnings, err
	}

	if _, err := os.Stat(workdir); err == nil {
		return warnings, errors.New(fmt.Sprintf("Target folder for \"%s/%s\" already exists and is not a Git repository", owner_name, repo_name))
	}

	origin_url := resolveOriginURL(profile, owner_name, repo_name, repository)

	if origin_url == "" {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" has no valid origin remote", owner_name, repo_name))
	}

	parent := filepath.Dir(workdir)

	if err := os.MkdirAll(parent, 0755); err != nil {
		return warnings, err
	}

	result, err := gitutil.Run(parent, "clone", "--origin", "origin", "--", origin_url, "./"+filepath.Base(workdir))
	if err != nil {
		if _, stat_err := os.Stat(workdir); stat_err == nil {
			os.RemoveAll(workdir)
		}
		return warnings, gitutil.Error(result, err, "Failed to clone repository")
	}

	repository.Status()

	if profile.Settings.GetOwner(owner_name) != nil {

		fix_warnings, fix_err := FixRemotes(profile, owner_name, repo_name)
		warnings = append(warnings, fix_warnings...)
		if fix_err != nil {
			return warnings, fix_err
		}

		identity_warnings, identity_err := FixIdentity(profile, owner_name, repo_name)
		warnings = append(warnings, identity_warnings...)
		if identity_err != nil {
			return warnings, identity_err
		}

	}

	repository.Status()
	profile.UpdateRepositorySettingsStatus(profile.Settings.GetOwner(owner_name), owner_name, repo_name, repository)

	return warnings, nil

}
