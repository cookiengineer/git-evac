package actions

import (
	"encoding/json"

	"git-evac/schemas"
)

func ReadSettings() (*schemas.Settings, error) {
	body, err := fetchJSON("GET", "/api/settings", nil)
	if err != nil {
		return nil, err
	}
	schema := schemas.Settings{}
	if err := json.Unmarshal(body, &schema); err != nil {
		return nil, err
	}
	return &schema, nil
}
