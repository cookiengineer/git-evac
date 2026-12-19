package main

import (
	"os"
	"os/signal"
	os_user "os/user"
	"strconv"
	"strings"
	"syscall"
	"time"

	"git-evac/public"
	"git-evac/server"
	"git-evac/structs"
	"git-evac/utils/config"
	"git-evac/webview"
	"io/fs"
)

func parseConfigPath(parameters []string, home string, console *structs.Console) string {

	config_path := ""

	for _, parameter := range parameters {
		if strings.HasPrefix(parameter, "--config=") {
			tmp := strings.TrimSpace(parameter[9:])
			if strings.HasPrefix(tmp, "\"") && strings.HasSuffix(tmp, "\"") {
				tmp = strings.TrimSpace(tmp[1 : len(tmp)-1])
			}
			if strings.HasPrefix(tmp, "~/") {
				tmp = home + "/" + tmp[2:]
			} else if strings.Contains(tmp, "~") {
				console.Error("Malformed Config Parameter: \"" + tmp + "\"")
				tmp = ""
			}
			if tmp != "" && strings.HasSuffix(tmp, ".json") {
				config_path = tmp
			}
		}
	}

	if config_path == "" {
		config_path = home + "/.config/git-evac/git-evac.json"
	}

	return config_path

}

func main() {

	home := ""
	if user, err := os_user.Current(); err == nil && user != nil && user.HomeDir != "" {
		home = user.HomeDir
	} else if env_home, err := os.UserHomeDir(); err == nil {
		home = env_home
	}

	console := structs.NewConsole(os.Stdout, os.Stderr, 0)
	config_path := parseConfigPath(os.Args[1:], home, console)

	defaults := structs.NewSettings(home+"/Backup", home+"/Software", 3000)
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

}
