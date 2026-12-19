package schemas

import "git-evac/types"

type Repository struct {
	Repository *types.Repository `json:"repository"`
	Warnings   []types.Warning   `json:"warnings,omitempty"`
}
