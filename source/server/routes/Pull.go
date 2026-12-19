package routes

import (
	"net/http"

	"git-evac/actions"
	"git-evac/structs"
)

func Pull(profile *structs.Profile, request *http.Request, response http.ResponseWriter) {
	if !methodAllowed(request, http.MethodPatch, http.MethodPost) {
		methodNotAllowed(profile, request, response)
		return
	}
	owner := request.PathValue("owner")
	repository := request.PathValue("repository")
	warnings, err := actions.Pull(profile, owner, repository)
	writeActionResponse(profile, request, response, owner, repository, warnings, err)
}
