package schemas

import "git-evac/types"

type Warnings struct {
	Warnings []types.Warning `json:"warnings"`
}
