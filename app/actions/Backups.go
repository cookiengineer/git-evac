package actions

import (
	"encoding/json"

	"git-evac/schemas"
)

func Backups() (*schemas.Backups, error) {
	body, err := fetchJSON("GET", "/api/backups", nil)
	if err != nil {
		return nil, err
	}
	schema := schemas.Backups{}
	if err := json.Unmarshal(body, &schema); err != nil {
		return nil, err
	}
	return &schema, nil
}
