package server

import (
	"io"
	"net/http"
	"strings"

	"git-evac/structs"
)

const contentSecurityPolicy = "default-src 'self' 'unsafe-eval' 'wasm-unsafe-eval'; script-src 'self' 'unsafe-eval' 'wasm-unsafe-eval'; script-src-elem 'self'; worker-src 'self'; frame-src 'self'; connect-src 'self'"

func RegisterStatic(mux *http.ServeMux, profile *structs.Profile) {

	if profile == nil || profile.Filesystem == nil {
		return
	}

	fs := http.FS(*profile.Filesystem)
	fsrv := http.FileServer(fs)

	mux.HandleFunc("/", func(response http.ResponseWriter, request *http.Request) {

		if request.URL.Path == "/" {
			response.Header().Set("Location", "/index.html")
			response.WriteHeader(http.StatusSeeOther)
			return
		}

		if request.URL.Path == "/FS.go" {
			response.WriteHeader(http.StatusNotFound)
			return
		}

		response.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasSuffix(request.URL.Path, ".html") {
			response.Header().Set("Content-Security-Policy", contentSecurityPolicy)
		}

		if request.URL.Path == "/index.html" {
			file, err := fs.Open("/index.html")
			if err != nil {
				response.WriteHeader(http.StatusNotFound)
				return
			}
			defer file.Close()
			data, err := io.ReadAll(file)
			if err != nil {
				response.WriteHeader(http.StatusInternalServerError)
				return
			}
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			response.Write(data)
			return
		}

		fsrv.ServeHTTP(response, request)

	})

}

func NewMux(profile *structs.Profile) *http.ServeMux {
	mux := http.NewServeMux()
	RegisterStatic(mux, profile)
	RegisterRoutes(mux, profile)
	return mux
}
