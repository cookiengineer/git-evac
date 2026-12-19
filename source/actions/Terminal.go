package actions

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"git-evac/structs"
	"git-evac/types"
	utils_strings "git-evac/utils/strings"
)

func Terminal(profile *structs.Profile, owner_name string, repo_name string) ([]types.Warning, error) {

	warnings := make([]types.Warning, 0)

	if !utils_strings.IsName(owner_name) || !utils_strings.IsName(repo_name) {
		return warnings, errors.New("Invalid owner or repository name")
	}

	repository := profile.GetRepository(owner_name, repo_name)

	if repository == nil {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" does not exist", owner_name, repo_name))
	}

	repository.Status()

	if !repository.IsCloned() {
		return warnings, errors.New(fmt.Sprintf("Repository \"%s/%s\" is not cloned", owner_name, repo_name))
	}

	workdir := repository.WorkDir()

	command := strings.TrimSpace(os.Getenv("GIT_EVAC_TERMINAL"))
	if command == "" {
		command = "kitty"
	}

	parts := strings.Fields(command)
	if len(parts) == 0 {
		return warnings, errors.New("Terminal command is empty")
	}

	var cmd *exec.Cmd

	if filepath.Base(parts[0]) == "kitty" {
		args := append([]string{"--directory", workdir}, parts[1:]...)
		cmd = exec.Command(parts[0], args...)
		cmd.Dir = workdir
	} else {
		cmd = exec.Command(parts[0], parts[1:]...)
		cmd.Dir = workdir
	}

	if err := cmd.Start(); err != nil {
		return warnings, errors.New("Failed to open terminal: " + err.Error())
	}

	go cmd.Wait()

	return warnings, nil

}
