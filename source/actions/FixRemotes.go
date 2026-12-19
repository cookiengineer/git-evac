package actions

import (
	"errors"
	"fmt"
	"sort"

	"git-evac/structs"
	"git-evac/types"
	utils_strings "git-evac/utils/strings"
)

// FixRemotes applies the owner-level remote templates to the selected
// repository. Missing remotes are added and existing remotes with the same
// name have their URL updated to the rendered template. Unrelated remotes are
// left untouched and identity settings are not modified.
func FixRemotes(profile *structs.Profile, owner_name string, repo_name string) ([]types.Warning, error) {

	warnings := make([]types.Warning, 0)

	if !utils_strings.IsName(owner_name) || !utils_strings.IsName(repo_name) {
		return warnings, errors.New("Invalid owner or repository name")
	}

	repository := profile.GetRepository(owner_name, repo_name)

	if repository == nil {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" does not exist", owner_name, repo_name))
	}

	if !repository.IsCloned() {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" is not cloned", owner_name, repo_name))
	}

	settings_owner := profile.Settings.GetOwner(owner_name)

	if settings_owner == nil {
		return warnings, errors.New(fmt.Sprintf("Owner \"%s\" has no settings", owner_name))
	}

	remotes := settings_owner.SnapshotRemotes()
	remote_names := make([]string, 0, len(remotes))

	for name := range remotes {
		if remotes[name] != nil {
			remote_names = append(remote_names, name)
		}
	}

	if len(remote_names) == 0 {
		return warnings, errors.New(fmt.Sprintf("Owner \"%s\" has no remotes configured", owner_name))
	}

	sort.Strings(remote_names)

	for _, name := range remote_names {

		remote := remotes[name]

		if !remote.IsValidSchema() {
			return warnings, errors.New(fmt.Sprintf("Invalid remote template \"%s\" for \"%s/%s\"", name, owner_name, repo_name))
		}

		if remote.ToURL(owner_name, repo_name) == "" {
			return warnings, errors.New(fmt.Sprintf("Failed to expand remote template \"%s\" for \"%s/%s\"", name, owner_name, repo_name))
		}

		if repository.AddRemote(owner_name, repo_name, remote) == false {
			return warnings, errors.New(fmt.Sprintf("Failed to apply remote \"%s\" to \"%s/%s\"", name, owner_name, repo_name))
		}

	}

	repository.Status()
	profile.UpdateRepositorySettingsStatus(settings_owner, owner_name, repo_name, repository)

	return warnings, nil

}
