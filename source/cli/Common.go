package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"git-evac/structs"
	"git-evac/utils/config"
	utils_strings "git-evac/utils/strings"
)

func loadHeadlessProfile(home string, config_path string, stderr *os.File) (*structs.Profile, bool) {

	defaults := structs.NewSettings(filepath.Join(home, "Backup"), filepath.Join(home, "Software"), 3000)
	load_result := config.Load(config_path, defaults)

	if !load_result.Valid {
		fmt.Fprintf(stderr, "Invalid Config: %s\n", config_path)
		for _, warning := range load_result.Warnings {
			fmt.Fprintf(stderr, "> %s (%s)\n", warning.Message, warning.Source)
			if warning.Details != "" {
				fmt.Fprintf(stderr, "> %s\n", warning.Details)
			}
		}
		return nil, false
	}

	console := structs.NewConsole(nil, nil, 0)
	profile := structs.NewProfile(console, load_result.Settings)
	profile.SetWarnings(load_result.Warnings)

	return profile, true

}

func normalizeTargetPath(target string, home string) (string, error) {

	value := strings.TrimSpace(target)

	if value == "" {
		return "", errors.New("Path is empty")
	}

	if value == "~" {
		return "", errors.New("Malformed path \"~\"")
	}

	if strings.HasPrefix(value, "~/") {
		if home == "" {
			return "", errors.New("Could not determine home directory")
		}
		value = filepath.Join(home, value[2:])
	} else if strings.Contains(value, "~") {
		return "", errors.New("Malformed path \"" + value + "\"")
	}

	if !filepath.IsAbs(value) {
		absolute, err := filepath.Abs(value)
		if err != nil {
			return "", err
		}
		value = absolute
	}

	return filepath.Clean(value), nil

}

func resolveOwnerFolder(root string, target string, home string) (string, string, error) {

	root = filepath.Clean(root)
	candidate := ""

	if !strings.ContainsAny(target, `/\~`) {
		if !utils_strings.IsName(target) {
			return "", "", errors.New("Invalid owner name \"" + target + "\"")
		}
		candidate = filepath.Join(root, target)
	} else {
		path, err := normalizeTargetPath(target, home)
		if err != nil {
			return "", "", err
		}
		candidate = path
	}

	candidate = filepath.Clean(candidate)

	if filepath.Dir(candidate) != root {
		return "", "", errors.New("Path \"" + candidate + "\" is not an owner folder directly inside \"" + root + "\"")
	}

	owner_name := filepath.Base(candidate)
	if !utils_strings.IsName(owner_name) {
		return "", "", errors.New("Invalid owner name \"" + owner_name + "\"")
	}

	stat, err := os.Stat(candidate)
	if err != nil {
		if os.IsNotExist(err) {
			return "", "", errors.New("Owner folder \"" + candidate + "\" does not exist")
		}
		return "", "", err
	}

	if !stat.IsDir() {
		return "", "", errors.New("Owner folder \"" + candidate + "\" is not a directory")
	}

	return owner_name, candidate, nil

}
