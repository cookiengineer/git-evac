package actions

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"git-evac/structs"
	"git-evac/types"
	gitutil "git-evac/utils/git"
	utils_strings "git-evac/utils/strings"
)

func Pull(profile *structs.Profile, owner_name string, repo_name string) ([]types.Warning, error) {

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

	workdir := repository.WorkDir()
	remotes := repository.SnapshotRemotes()

	if _, ok := remotes["origin"]; !ok {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" has no origin remote", owner_name, repo_name))
	}

	// Fetch origin first; it is the source of truth for merges.
	origin_result, origin_err := gitutil.Run(workdir, "fetch", "--prune", "origin")
	if origin_err != nil {
		return warnings, gitutil.Error(origin_result, origin_err, "Failed to fetch origin remote")
	}

	remote_names := make([]string, 0, len(remotes))
	for name := range remotes {
		if name != "origin" {
			remote_names = append(remote_names, name)
		}
	}
	sort.Strings(remote_names)

	for _, remote := range remote_names {
		if strings.HasPrefix(remote, "-") {
			continue
		}
		result, err := gitutil.Run(workdir, "fetch", "--prune", remote)
		if err != nil {
			warnings = append(warnings, types.Warning{
				Kind:    "fetch",
				Message: fmt.Sprintf("Failed to fetch remote \"%s\"", remote),
				Remote:  remote,
				Details: strings.TrimSpace(result.Combined),
			})
		}
	}

	branch := repository.GetCurrentBranch()
	if branch == "" || branch == "HEAD" {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" has no current branch", owner_name, repo_name))
	}

	origin_ref := "origin/" + branch

	count_result, count_err := gitutil.Run(workdir, "rev-list", "--left-right", "--count", origin_ref+"...HEAD")
	if count_err != nil {
		return warnings, gitutil.Error(count_result, count_err, fmt.Sprintf("Failed to compare branch with %s", origin_ref))
	}

	fields := strings.Fields(strings.TrimSpace(count_result.Stdout))
	if len(fields) != 2 {
		return warnings, errors.New("Failed to parse ahead/behind information")
	}

	behind, err1 := strconv.Atoi(fields[0])
	ahead, err2 := strconv.Atoi(fields[1])

	if err1 != nil || err2 != nil {
		return warnings, errors.New("Failed to parse ahead/behind information")
	}

	_ = ahead

	if behind == 0 {
		repository.Status()
		profile.UpdateRepositorySettingsStatus(profile.Settings.GetOwner(owner_name), owner_name, repo_name, repository)
		return warnings, nil
	}

	merge_result, merge_err := gitutil.Run(workdir, "merge", "--no-edit", "--", origin_ref)
	if merge_err != nil {

		conflicts := make([]string, 0)
		if conflict_result, conflict_err := gitutil.Run(workdir, "diff", "--name-only", "--diff-filter=U"); conflict_err == nil {
			for _, line := range strings.Split(strings.TrimSpace(conflict_result.Stdout), "\n") {
				file := strings.TrimSpace(line)
				if file != "" {
					conflicts = append(conflicts, file)
				}
			}
		}

		sort.Strings(conflicts)

		details := strings.TrimSpace(merge_result.Combined)
		if len(conflicts) > 0 {
			details = details + " (conflicted files: " + strings.Join(conflicts, ", ") + ")"
		}

		repository.Status()
		profile.UpdateRepositorySettingsStatus(profile.Settings.GetOwner(owner_name), owner_name, repo_name, repository)

		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" failed to merge %s: %s", owner_name, repo_name, origin_ref, details))

	}

	repository.Status()
	profile.UpdateRepositorySettingsStatus(profile.Settings.GetOwner(owner_name), owner_name, repo_name, repository)

	return warnings, nil

}
