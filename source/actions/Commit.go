package actions

import (
	"git-evac/structs"
	"git-evac/types"
)

// Commit opens a terminal so the user can review and commit local changes.
func Commit(profile *structs.Profile, owner_name string, repo_name string) ([]types.Warning, error) {
	return Terminal(profile, owner_name, repo_name)
}
