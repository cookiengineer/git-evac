package actions

import (
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"

	"git-evac/schemas"
	"github.com/cookiengineer/gooey/bindings/fetch"
)

func responseError(response *fetch.Response) error {
	if response == nil {
		return errors.New("empty response")
	}
	if len(response.Body) > 0 {
		var payload schemas.Error
		if err := json.Unmarshal(response.Body, &payload); err == nil && payload.Error != "" {
			return errors.New(payload.Error)
		}
	}
	return errors.New(strconv.Itoa(response.Status) + ": " + response.StatusText)
}

func fetchJSON(method string, path string, body []byte) ([]byte, error) {

	headers := map[string]string{
		"Accept": "application/json",
	}

	var reader *strings.Reader = nil
	if body != nil {
		headers["Content-Type"] = "application/json"
		reader = strings.NewReader(string(body))
	}

	init := &fetch.RequestInit{
		Method:   fetch.Method(method),
		Mode:     fetch.ModeSameOrigin,
		Cache:    fetch.CacheDefault,
		Redirect: fetch.RedirectError,
		Headers:  headers,
	}
	if reader != nil {
		init.Body = reader
	}

	response, err := fetch.Fetch(path, init)
	if err != nil {
		return nil, err
	}
	if response == nil {
		return nil, errors.New("empty response")
	}
	if response.Status < 200 || response.Status >= 300 {
		return nil, responseError(response)
	}
	return response.Body, nil
}

func fetchAPI(method string, path string, owner string, repository string) (*schemas.Repository, error) {

	if !strings.HasPrefix(path, "/api/") || strings.Contains(owner, "/") || strings.Contains(repository, "/") || owner == "" || repository == "" {
		return nil, errors.New("invalid owner or repository")
	}

	full_path := path + "/" + url.PathEscape(owner) + "/" + url.PathEscape(repository)
	body, err := fetchJSON(method, full_path, nil)
	if err != nil {
		return nil, err
	}

	schema := schemas.Repository{}
	if err := json.Unmarshal(body, &schema); err != nil {
		return nil, err
	}

	return &schema, nil

}
