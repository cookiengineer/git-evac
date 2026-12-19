package routes

import (
	"net/http"

	"git-evac/schemas"
	"git-evac/structs"
)

func Backups(profile *structs.Profile, request *http.Request, response http.ResponseWriter) {
	if !methodAllowed(request, http.MethodGet) {
		methodNotAllowed(profile, request, response)
		return
	}
	writeJSON(response, http.StatusOK, schemas.Backups{Owners: profile.SnapshotBackups()})
}
