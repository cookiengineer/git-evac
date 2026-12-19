package server

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"git-evac/structs"
)

func jsonMarshalImpl(value interface{}) ([]byte, error) {
	return json.MarshalIndent(value, "", "\t")
}

func Serve(profile *structs.Profile, handler http.Handler) bool {

	var result bool

	profile.Console.Group("Serve()")
	profile.Console.Log("Listening on http://127.0.0.1:" + strconv.FormatUint(uint64(profile.Settings.GetPort()), 10))

	server := &http.Server{
		Addr:              "127.0.0.1:" + strconv.FormatUint(uint64(profile.Settings.GetPort()), 10),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	err1 := server.ListenAndServe()

	if err1 != nil && err1 != http.ErrServerClosed {
		profile.Console.Error(err1.Error())
	} else if err1 == nil {
		result = true
	}

	profile.Console.GroupEnd("Serve()")

	return result

}
