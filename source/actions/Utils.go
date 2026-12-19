package actions

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

const commandTimeout = 5 * time.Minute

type commandResult struct {
	Stdout   string
	Stderr   string
	Combined string
	ExitCode int
}

func runCommand(name string, dir string, args ...string) (commandResult, error) {

	var result commandResult

	ctx, cancel := context.WithTimeout(context.Background(), commandTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = dir

	env := os.Environ()
	env = append(env, "LC_ALL=C", "LANG=C", "GIT_TERMINAL_PROMPT=0")
	cmd.Env = env

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()

	result.Stdout = stdout.String()
	result.Stderr = stderr.String()
	result.Combined = strings.TrimSpace(result.Stdout + result.Stderr)

	if cmd.ProcessState != nil {
		result.ExitCode = cmd.ProcessState.ExitCode()
	}

	if err != nil && ctx.Err() == context.DeadlineExceeded {
		return result, errors.New(name + " timed out")
	}

	return result, err

}

func commandError(result commandResult, err error, fallback string) error {

	if err == nil {
		return nil
	}

	msg := strings.TrimSpace(result.Combined)
	if msg == "" {
		msg = strings.TrimSpace(result.Stderr)
	}
	if msg == "" {
		msg = strings.TrimSpace(result.Stdout)
	}
	if msg == "" {
		msg = err.Error()
	}

	if fallback != "" {
		return errors.New(fallback + ": " + msg)
	}

	return errors.New(msg)

}
