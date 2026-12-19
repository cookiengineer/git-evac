package server

import (
	"net/http"
	"net/url"

	"git-evac/schemas"
	"git-evac/server/routes"
	"git-evac/structs"
)

func allowedOrigin(request *http.Request) bool {

	origin := request.Header.Get("Origin")
	if origin == "" {
		return true
	}

	parsed, err := url.Parse(origin)
	if err != nil {
		return false
	}

	host := parsed.Hostname()
	return host == "localhost" || host == "127.0.0.1" || host == "::1"

}

func registerRoute(mux *http.ServeMux, profile *structs.Profile, pattern string, handler func(http.ResponseWriter, *http.Request)) {

	mux.HandleFunc(pattern, func(response http.ResponseWriter, request *http.Request) {

		if request.Method != http.MethodGet && request.Method != http.MethodHead && !allowedOrigin(request) {
			response.Header().Set("Content-Type", "application/json")
			response.WriteHeader(http.StatusForbidden)
			response.Write([]byte("{\"error\":\"Cross-origin request rejected\"}"))
			return
		}

		handler(response, request)

	})

}

func RegisterRoutes(mux *http.ServeMux, profile *structs.Profile) {

	registerRoute(mux, profile, "/api/backups", func(response http.ResponseWriter, request *http.Request) {
		profile.RefreshBackups()
		routes.Backups(profile, request, response)
	})

	registerRoute(mux, profile, "/api/warnings", func(response http.ResponseWriter, request *http.Request) {
		routes.Warnings(profile, request, response)
	})

	registerRoute(mux, profile, "/api/settings", func(response http.ResponseWriter, request *http.Request) {
		routes.Settings(profile, request, response)
	})

	registerRoute(mux, profile, "/api/repositories", func(response http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodGet {
			routes.Repositories(profile, request, response)
			return
		}
		profile.RefreshLocalRepositories()
		profile.RefreshServiceRepositories()
		profile.RefreshStatus()
		routes.Repositories(profile, request, response)
	})

	registerRoute(mux, profile, "/api/backup/{owner}/{repository}", func(response http.ResponseWriter, request *http.Request) {
		routes.Backup(profile, request, response)
	})

	registerRoute(mux, profile, "/api/clone/{owner}/{repository}", func(response http.ResponseWriter, request *http.Request) {
		routes.Clone(profile, request, response)
	})

	registerRoute(mux, profile, "/api/commit/{owner}/{repository}", func(response http.ResponseWriter, request *http.Request) {
		routes.Commit(profile, request, response)
	})

	registerRoute(mux, profile, "/api/restore/{owner}/{repository}", func(response http.ResponseWriter, request *http.Request) {
		routes.Restore(profile, request, response)
	})

	registerRoute(mux, profile, "/api/fix/{owner}/{repository}", func(response http.ResponseWriter, request *http.Request) {
		routes.Terminal(profile, request, response)
	})

	registerRoute(mux, profile, "/api/fixremotes/{owner}/{repository}", func(response http.ResponseWriter, request *http.Request) {
		routes.FixRemotes(profile, request, response)
	})

	registerRoute(mux, profile, "/api/fixidentity/{owner}/{repository}", func(response http.ResponseWriter, request *http.Request) {
		routes.FixIdentity(profile, request, response)
	})

	registerRoute(mux, profile, "/api/pull/{owner}/{repository}", func(response http.ResponseWriter, request *http.Request) {
		routes.Pull(profile, request, response)
	})

	registerRoute(mux, profile, "/api/push/{owner}/{repository}", func(response http.ResponseWriter, request *http.Request) {
		routes.Push(profile, request, response)
	})

	registerRoute(mux, profile, "/api/status/{owner}/{repository}", func(response http.ResponseWriter, request *http.Request) {
		routes.Status(profile, request, response)
	})

	registerRoute(mux, profile, "/api/terminal/{owner}/{repository}", func(response http.ResponseWriter, request *http.Request) {
		routes.Terminal(profile, request, response)
	})

	// Keep structured errors for unknown API paths.
	mux.HandleFunc("/api/", func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Content-Type", "application/json")
		response.WriteHeader(http.StatusNotFound)
		payload, _ := jsonMarshal(schemas.Error{Error: "API route not found"})
		response.Write(payload)
	})

}

func jsonMarshal(value interface{}) ([]byte, error) {
	return jsonMarshalImpl(value)
}
