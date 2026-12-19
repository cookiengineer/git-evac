package actions

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"git-evac/structs"
	"git-evac/types"
	gitutil "git-evac/utils/git"
	utils_strings "git-evac/utils/strings"
)

func Push(profile *structs.Profile, owner_name string, repo_name string) ([]types.Warning, error) {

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

	if repository.IsDetachedHead() {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" has a detached HEAD", owner_name, repo_name))
	}

	if repository.HasConflict() {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" has unresolved merge conflicts", owner_name, repo_name))
	}

	if repository.NeedsCommit() {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" has uncommitted local changes", owner_name, repo_name))
	}

	remotes := repository.SnapshotRemotes()

	if len(remotes) == 0 {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" has no remotes", owner_name, repo_name))
	}

	branch := repository.GetCurrentBranch()

	if branch == "" || branch == "HEAD" {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" has no current branch", owner_name, repo_name))
	}

	workdir := repository.WorkDir()

	remote_names := make([]string, 0, len(remotes))
	for name := range remotes {
		remote_names = append(remote_names, name)
	}
	sort.Strings(remote_names)

	failed := 0

	for _, remote := range remote_names {

		if strings.HasPrefix(remote, "-") {
			failed++
			warnings = append(warnings, types.Warning{
				Kind:    "push",
				Message: fmt.Sprintf("Refused to push to invalid remote name \"%s\"", remote),
				Remote:  remote,
			})
			continue
		}

		result, err := gitutil.Run(workdir, "push", "--", remote, branch)
		if err != nil {
			failed++
			warnings = append(warnings, types.Warning{
				Kind:    "push",
				Message: fmt.Sprintf("Failed to push branch \"%s\" to remote \"%s\"", branch, remote),
				Remote:  remote,
				Details: strings.TrimSpace(result.Combined),
			})
		}

	}

	repository.Status()
	profile.UpdateRepositorySettingsStatus(profile.Settings.GetOwner(owner_name), owner_name, repo_name, repository)

	if failed == len(remote_names) {
		return warnings, errors.New("Failed to push to all remotes")
	}

	return warnings, nil

}
