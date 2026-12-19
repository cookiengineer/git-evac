package routes

import (
	"encoding/json"
	"net/http"

	"git-evac/schemas"
	"git-evac/structs"
	"git-evac/types"
)

func writeJSON(response http.ResponseWriter, status int, payload interface{}) {
	response.Header().Set("Content-Type", "application/json")
	response.WriteHeader(status)
	data, err := json.MarshalIndent(payload, "", "\t")
	if err == nil {
		response.Write(data)
	} else {
		response.Write([]byte("{}"))
	}
}

func writeError(response http.ResponseWriter, status int, message string, warnings ...types.Warning) {
	if warnings == nil {
		warnings = make([]types.Warning, 0)
	}
	writeJSON(response, status, schemas.Error{Error: message, Warnings: warnings})
}

func methodNotAllowed(profile *structs.Profile, request *http.Request, response http.ResponseWriter) {
	profile.Console.Error("> " + request.Method + " " + request.URL.Path + ": " + http.StatusText(http.StatusMethodNotAllowed))
	writeError(response, http.StatusMethodNotAllowed, "Method not allowed")
}

func methodAllowed(request *http.Request, methods ...string) bool {
	for _, method := range methods {
		if request.Method == method {
			return true
		}
	}
	return false
}

func writeActionResponse(profile *structs.Profile, request *http.Request, response http.ResponseWriter, owner string, repo_name string, warnings []types.Warning, err error) {

	if err != nil {
		profile.Console.Error("> " + request.Method + " " + request.URL.Path + ": " + http.StatusText(http.StatusInternalServerError))
		profile.Console.Error("> " + err.Error())
		writeError(response, http.StatusInternalServerError, err.Error(), warnings...)
		return
	}

	repo := profile.GetRepository(owner, repo_name)
	if repo != nil {
		repo.Status()
		profile.UpdateRepositorySettingsStatus(profile.Settings.GetOwner(owner), owner, repo_name, repo)
	}

	profile.Console.Log("> " + request.Method + " " + request.URL.Path + ": " + http.StatusText(http.StatusOK))
	writeJSON(response, http.StatusOK, schemas.Repository{Repository: repo, Warnings: warnings})

}
