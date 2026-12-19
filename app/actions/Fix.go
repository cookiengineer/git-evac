package actions

import "git-evac/schemas"

func Fix(owner string, repository string) (*schemas.Repository, error) {
	return fetchAPI("POST", "/api/terminal", owner, repository)
}
