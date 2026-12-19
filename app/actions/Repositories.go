package actions

import (
	"encoding/json"

	"git-evac/schemas"
)

func Repositories() (*schemas.Repositories, error) {
	body, err := fetchJSON("GET", "/api/repositories", nil)
	if err != nil {
		return nil, err
	}
	schema := schemas.Repositories{}
	if err := json.Unmarshal(body, &schema); err != nil {
		return nil, err
	}
	return &schema, nil
}
