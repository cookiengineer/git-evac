package gitlab

import (
	"fmt"
	"net/http"
	"strings"

	"git-evac/services/gitlab/schemas"
	"git-evac/types"
	utils_strings "git-evac/utils/strings"
)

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
	base := strings.TrimRight(strings.TrimSpace(api_url), "/")
	if kind == "groups" {
		return fetchAll(base+"/api/v4/groups/"+owner+"/projects?per_page=100&page=%d&order_by=last_activity_at&sort=desc", token)
	}
	return fetchAll(base+"/api/v4/users/"+owner+"/projects?per_page=100&page=%d&order_by=last_activity_at&sort=desc", token)
}

func FetchRepositories(api_url string, owner string, token string, parent_folder string) []*types.Repository {

	result := make([]*types.Repository, 0)

	repositories := fetchEndpoint(api_url, owner, "groups", token)
	if len(repositories) == 0 {
		repositories = fetchEndpoint(api_url, owner, "users", token)
	}

	prefix := strings.ToLower(owner) + "/"

	for _, remote_repository := range repositories {
		name := remote_repository.Path
		if name == "" {
			name = remote_repository.Name
		}
		if name == "" || !utils_strings.IsName(name) {
			continue
		}
		if !strings.HasPrefix(strings.ToLower(remote_repository.PathWithNamespace), prefix) {
			continue
		}
		repository := types.NewRepository(name, parent_folder+"/"+name+"/.git")
		repository.IsPublic = !remote_repository.Private
		if remote_repository.DefaultBranch != "" {
			repository.CurrentBranch = remote_repository.DefaultBranch
		}
		result = append(result, repository)
	}

	return result

}
