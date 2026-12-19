package actions

import (
	"git-evac/structs"
	"git-evac/types"
)

// Fix opens a terminal so the user can resolve merge conflicts or detached HEAD.
func Fix(profile *structs.Profile, owner_name string, repo_name string) ([]types.Warning, error) {
	return Terminal(profile, owner_name, repo_name)
}
