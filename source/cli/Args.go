package cli

import (
	"errors"
	"fmt"
	"os"
	os_user "os/user"
	"path/filepath"
	"strings"
)

const usageText = `Usage:
  git-evac serve [--config=<file>]
  git-evac backup [--config=<file>] <owner-folder>...
  git-evac restore [--config=<file>] <owner-backup-folder|backup-archive>...

Actions:
  serve    Start the local web server and WebView (default when no action is given)
  backup   Create backups for all repositories of the given owner folder(s)
  restore  Restore repositories from a backup owner folder or an archive file

Owner folders may be given as paths or as owner names below the configured
repositories folder. Backup folders and archives must be below the configured
backup folder.

Backup naming:
  <repo>.tar.gz                  repositories without local changes
  <repo>@<hostname>.tar.gz       repositories with local changes or fix state
`

type Command struct {
	Action     string
	ConfigPath string
	Targets    []string
}

func resolveHome() string {

	if value := strings.TrimSpace(os.Getenv("HOME")); value != "" {
		return value
	}

	if value, err := os.UserHomeDir(); err == nil && value != "" {
		return value
	}

	if user, err := os_user.Current(); err == nil && user != nil && user.HomeDir != "" {
		return user.HomeDir
	}

	return ""

}

func parseConfigValue(parameter string, home string) (string, error) {

	value := strings.TrimSpace(parameter[len("--config="):])

	if strings.HasPrefix(value, "\"") && strings.HasSuffix(value, "\"") && len(value) >= 2 {
		value = strings.TrimSpace(value[1 : len(value)-1])
	}

	if value == "" {
		return "", errors.New("Config path is empty")
	}

	if strings.HasPrefix(value, "~/") {
		if home == "" {
			return "", errors.New("Could not determine home directory for config path")
		}
		value = filepath.Join(home, value[2:])
	} else if strings.Contains(value, "~") {
		return "", errors.New("Malformed config parameter \"" + value + "\"")
	}

	if !strings.HasSuffix(value, ".json") {
		return "", errors.New("Config path must end with .json")
	}

	return value, nil

}

func parseArgs(args []string, home string) (Command, error) {

	result := Command{
		Action:  "serve",
		Targets: make([]string, 0),
	}

	config_path := ""
	positional := make([]string, 0)
	help := false

	for _, argument := range args {

		if argument == "--help" || argument == "-h" {
			help = true
			continue
		}

		if strings.HasPrefix(argument, "--config=") {
			value, err := parseConfigValue(argument, home)
			if err != nil {
				return result, err
			}
			config_path = value
			continue
		}

		if strings.HasPrefix(argument, "-") {
			return result, errors.New("Unknown option \"" + argument + "\"")
		}

		positional = append(positional, argument)

	}

	if config_path == "" {
		if home == "" {
			return result, errors.New("Could not determine home directory for default config path")
		}
		config_path = filepath.Join(home, ".config", "git-evac", "git-evac.json")
	}

	result.ConfigPath = config_path

	if help {
		result.Action = "help"
		return result, nil
	}

	if len(positional) > 0 {

		action := positional[0]

		if action == "help" {
			result.Action = "help"
			return result, nil
		}

		if action != "serve" && action != "backup" && action != "restore" {
			return result, errors.New("Unknown action \"" + action + "\"")
		}

		result.Action = action
		result.Targets = append(result.Targets, positional[1:]...)

	}

	if result.Action == "serve" && len(result.Targets) > 0 {
		return result, errors.New("Action \"serve\" does not accept arguments")
	}

	if (result.Action == "backup" || result.Action == "restore") && len(result.Targets) == 0 {
		return result, errors.New("Action \"" + result.Action + "\" requires at least one path")
	}

	return result, nil

}

// Run dispatches the CLI actions and returns a process exit code.
func Run(args []string, stdout *os.File, stderr *os.File) int {

	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stderr
	}

	home := resolveHome()
	command, err := parseArgs(args, home)

	if err != nil {
		fmt.Fprintf(stderr, "git-evac: %s\n\n%s", err.Error(), usageText)
		return 2
	}

	switch command.Action {

	case "help":
		fmt.Fprint(stdout, usageText)
		return 0

	case "serve":
		return Serve(home, command.ConfigPath, stdout, stderr)

	case "backup":
		return RunBackup(home, command.ConfigPath, command.Targets, stdout, stderr)

	case "restore":
		return RunRestore(home, command.ConfigPath, command.Targets, stdout, stderr)

	}

	fmt.Fprintf(stderr, "git-evac: Unknown action \"%s\"\n", command.Action)
	return 2

}
