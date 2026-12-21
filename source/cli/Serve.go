package cli

import (
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"git-evac/public"
	"git-evac/server"
	"git-evac/structs"
	"git-evac/utils/config"
	"git-evac/webview"
)

// Serve starts the local web server and WebView for the configured profile.
func Serve(home string, config_path string, stdout *os.File, stderr *os.File) int {

	console := structs.NewConsole(stdout, stderr, 0)

	defaults := structs.NewSettings(filepath.Join(home, "Backup"), filepath.Join(home, "Software"), 3000)
	load_result := config.Load(config_path, defaults)

	fsys, _ := fs.Sub(public.FS, ".")
	profile := structs.NewProfile(console, load_result.Settings)
	profile.Filesystem = &fsys
	profile.SetWarnings(load_result.Warnings)

	console.Clear("")
	console.Group("git-evac")

	if load_result.Valid {
		console.Log("> Config: " + config_path)
	} else {
		console.Warn("> Invalid Config: " + config_path)
		for _, warning := range load_result.Warnings {
			console.Warn("> " + warning.Message + " (" + warning.Source + ")")
			if warning.Details != "" {
				console.Warn("> " + warning.Details)
			}
		}
	}

	console.GroupEnd("git-evac")

	signal_channel := make(chan os.Signal, 1)
	signal.Notify(signal_channel, syscall.SIGINT, syscall.SIGTERM)
	defer signal.Stop(signal_channel)

	done := make(chan bool, 2)

	go func() {

		profile.Refresh()

		mux := server.NewMux(profile)
		result := server.Serve(profile, mux)

		if result == false {
			console.Error("Port " + strconv.FormatUint(uint64(profile.Settings.GetPort()), 10) + " is probably already in use?")
		}

		done <- result

	}()

	go func() {

		time.Sleep(3 * time.Second)

		console.Log("Opening WebView...")

		view := webview.New(false)
		view.SetTitle("Git Evac")
		view.SetSize(800, 600, webview.HintNone)
		view.Navigate("http://localhost:" + strconv.FormatUint(uint64(profile.Settings.GetPort()), 10) + "/index.html")

		view.Run()

		done <- true

	}()

	select {
	case <-done:
		console.Log("The WebView or Server has been closed, exiting...")
	case <-signal_channel:
		console.Log("Received OS signal, exiting...")
	}

	time.Sleep(250 * time.Millisecond)

	return 0

}
