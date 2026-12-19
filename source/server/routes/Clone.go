package routes

import (
	"net/http"

	"git-evac/actions"
	"git-evac/structs"
)

func Clone(profile *structs.Profile, request *http.Request, response http.ResponseWriter) {
	if !methodAllowed(request, http.MethodPost, http.MethodPatch) {
		methodNotAllowed(profile, request, response)
		return
	}
	owner := request.PathValue("owner")
	repository := request.PathValue("repository")
	warnings, err := actions.Clone(profile, owner, repository)
	writeActionResponse(profile, request, response, owner, repository, warnings, err)
}
