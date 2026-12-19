package actions

import (
	"encoding/json"

	"git-evac/schemas"
)

func SaveSettings(settings schemas.Settings) (*schemas.Settings, error) {
	payload, err := json.MarshalIndent(settings, "", "\t")
	if err != nil {
		return nil, err
	}
	body, err := fetchJSON("POST", "/api/settings", payload)
	if err != nil {
		return nil, err
	}
	schema := schemas.Settings{}
	if err := json.Unmarshal(body, &schema); err != nil {
		return nil, err
	}
	return &schema, nil
}
