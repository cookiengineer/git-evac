package github

import (
	"fmt"
	"net/http"
	"strings"

	"git-evac/services/github/schemas"
	"git-evac/types"
	utils_strings "git-evac/utils/strings"
)

func apiBase(api_url string) string {
	base := strings.TrimRight(strings.TrimSpace(api_url), "/")
	if base == "https://github.com" || base == "http://github.com" {
		return "https://api.github.com"
	}
	if strings.HasSuffix(base, "/api/v3") {
		return base
	}
	return base + "/api/v3"
}

func fetchAll(url_template string, token string) []schemas.Repository {
	result := make([]schemas.Repository, 0)
	for page := 1; page <= 100; page++ {
		url := fmt.Sprintf(url_template, page)
		items, status, err := fetchAPI(url, token)
		if err != nil || status != http.StatusOK {
			break
		}
		result = append(result, items...)
		if len(items) < 100 {
			break
		}
	}
	return result
}

func fetchEndpoint(api_url string, owner string, kind string, token string) []schemas.Repository {
	base := apiBase(api_url)
	if kind == "orgs" {
		return fetchAll(base+"/orgs/"+owner+"/repos?per_page=100&page=%d&sort=updated&direction=desc", token)
	}
	return fetchAll(base+"/users/"+owner+"/repos?per_page=100&page=%d&sort=updated&direction=desc", token)
}

func FetchRepositories(api_url string, owner string, token string, parent_folder string) []*types.Repository {

	result := make([]*types.Repository, 0)

	repositories := fetchEndpoint(api_url, owner, "orgs", token)
	if len(repositories) == 0 {
		repositories = fetchEndpoint(api_url, owner, "users", token)
	}

	prefix := strings.ToLower(owner) + "/"

	for _, remote_repository := range repositories {
		if remote_repository.Name == "" || !utils_strings.IsName(remote_repository.Name) {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(remote_repository.FullName), prefix) {
			continue
		}
		repository := types.NewRepository(remote_repository.Name, parent_folder+"/"+remote_repository.Name+"/.git")
		repository.IsPublic = !remote_repository.Private
		if remote_repository.DefaultBranch != "" {
			repository.CurrentBranch = remote_repository.DefaultBranch
		}
		result = append(result, repository)
	}

	return result

}
