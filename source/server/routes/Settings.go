package routes

import (
	"encoding/json"
	"io"
	"net/http"

	"git-evac/schemas"
	"git-evac/structs"
	"git-evac/utils/config"
)

func Settings(profile *structs.Profile, request *http.Request, response http.ResponseWriter) {

	if request.Method == http.MethodGet {
		writeJSON(response, http.StatusOK, schemas.Settings{Settings: profile.Settings})
		return
	}

	if request.Method != http.MethodPost {
		methodNotAllowed(profile, request, response)
		return
	}

	request.Body = http.MaxBytesReader(response, request.Body, 2*1024*1024)
	bytes0, err0 := io.ReadAll(request.Body)
	if err0 != nil {
		writeError(response, http.StatusBadRequest, "Failed to read request body")
		return
	}

	var schema schemas.Settings
	if err1 := json.Unmarshal(bytes0, &schema); err1 != nil || schema.Settings == nil {
		message := "Invalid settings payload"
		if err1 != nil {
			message = err1.Error()
		}
		writeError(response, http.StatusBadRequest, message)
		return
	}

	schema.Settings.Normalize()

	if !schema.Settings.IsValid() {
		writeError(response, http.StatusBadRequest, "Settings validation failed")
		return
	}

	config_path := profile.Settings.GetConfig()
	if config_path == "" {
		writeError(response, http.StatusInternalServerError, "No config file path configured")
		return
	}

	schema.Settings.SetConfig(config_path)

	if err := config.Save(config_path, schema.Settings); err != nil {
		writeError(response, http.StatusInternalServerError, "Failed to save settings: "+err.Error())
		return
	}

	profile.Update(schema.Settings)
	profile.Refresh()

	writeJSON(response, http.StatusOK, schemas.Settings{Settings: profile.Settings})

}
