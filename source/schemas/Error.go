package schemas

import "git-evac/types"

type Error struct {
	Error    string          `json:"error"`
	Warnings []types.Warning `json:"warnings,omitempty"`
}
