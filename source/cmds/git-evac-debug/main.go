package main

import (
	"os"
	os_user "os/user"
	"strconv"
	"strings"

	"git-evac/server"
	"git-evac/structs"
	"git-evac/utils/config"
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

	console := structs.NewConsole(os.Stderr, os.Stdout, 0)
	config_path := parseConfigPath(os.Args[1:], home, console)
	defaults := structs.NewSettings(home+"/Backup", home+"/Software", 3000)
	load_result := config.Load(config_path, defaults)

	fsys := os.DirFS("public")
	profile := structs.NewProfile(console, load_result.Settings)
	profile.Filesystem = &fsys
	profile.SetWarnings(load_result.Warnings)

	console.Clear("")
	console.Group("git-evac-debug")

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

	console.GroupEnd("git-evac-debug")

	profile.Refresh()

	mux := server.NewMux(profile)
	server.DispatchHotReload(mux, profile)

	if server.Serve(profile, mux) == false {
		console.Error("Port " + strconv.FormatUint(uint64(profile.Settings.GetPort()), 10) + " is already in use.")
		os.Exit(1)
	} else {
		os.Exit(0)
	}

}
