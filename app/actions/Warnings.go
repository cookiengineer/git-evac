package actions

import (
	"encoding/json"

	"git-evac/schemas"
)

func Warnings() (*schemas.Warnings, error) {
	body, err := fetchJSON("GET", "/api/warnings", nil)
	if err != nil {
		return nil, err
	}
	schema := schemas.Warnings{}
	if err := json.Unmarshal(body, &schema); err != nil {
		return nil, err
	}
	return &schema, nil
}
