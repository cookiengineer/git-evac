package actions

import (
	"errors"
	"fmt"

	"git-evac/structs"
	"git-evac/types"
	utils_strings "git-evac/utils/strings"
)

func FixIdentity(profile *structs.Profile, owner_name string, repo_name string) ([]types.Warning, error) {

	warnings := make([]types.Warning, 0)

	if !utils_strings.IsName(owner_name) || !utils_strings.IsName(repo_name) {
		return warnings, errors.New("Invalid owner or repository name")
	}

	repository := profile.GetRepository(owner_name, repo_name)

	if repository == nil {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" does not exist", owner_name, repo_name))
	}

	settings_owner := profile.Settings.GetOwner(owner_name)

	if settings_owner == nil {
		return warnings, errors.New(fmt.Sprintf("Owner \"%s\" has no settings", owner_name))
	}

	identity := settings_owner.EffectiveIdentity(repo_name)

	if identity == nil {
		repository.SetIdentity("")
		return warnings, nil
	}

	if err := repository.ApplyIdentity(identity); err != nil {
		return warnings, err
	}

	repository.Status()
	profile.UpdateRepositorySettingsStatus(settings_owner, owner_name, repo_name, repository)

	return warnings, nil

}
