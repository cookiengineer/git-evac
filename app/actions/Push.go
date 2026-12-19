package actions

import "git-evac/schemas"

func Push(owner string, repository string) (*schemas.Repository, error) {
	return fetchAPI("PATCH", "/api/push", owner, repository)
}
