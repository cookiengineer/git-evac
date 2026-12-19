package routes

import (
	"net/http"

	"git-evac/schemas"
	"git-evac/structs"
)

func Status(profile *structs.Profile, request *http.Request, response http.ResponseWriter) {
	if !methodAllowed(request, http.MethodGet) {
		methodNotAllowed(profile, request, response)
		return
	}
	owner := request.PathValue("owner")
	repository := request.PathValue("repository")
	repo := profile.GetRepository(owner, repository)
	if repo == nil {
		writeError(response, http.StatusNotFound, "Repository \""+owner+"/"+repository+"\" does not exist")
		return
	}
	repo.Status()
	profile.UpdateRepositorySettingsStatus(profile.Settings.GetOwner(owner), owner, repository, repo)
	writeJSON(response, http.StatusOK, schemas.Repository{Repository: repo})
}
