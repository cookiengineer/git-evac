package git

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"
)

const DefaultTimeout = 2 * time.Minute

type Result struct {
	Stdout   string
	Stderr   string
	Combined string
	ExitCode int
}

func timeout() time.Duration {
	value := strings.TrimSpace(os.Getenv("GIT_EVAC_GIT_TIMEOUT"))
	if value != "" {
		if parsed, err := time.ParseDuration(value); err == nil && parsed > 0 {
			return parsed
		}
	}
	return DefaultTimeout
}

func Run(dir string, args ...string) (Result, error) {
	return RunContext(context.Background(), dir, timeout(), args...)
}

func RunString(dir string, command string) (Result, error) {
	return Run(dir, strings.Fields(command)...)
}

func RunContext(parent context.Context, dir string, limit time.Duration, args ...string) (Result, error) {

	var result Result

	if limit <= 0 {
		limit = timeout()
	}

	ctx, cancel := context.WithTimeout(parent, limit)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir

	env := os.Environ()
	env = append(env,
		"LC_ALL=C",
		"LANG=C",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_OPTIONAL_LOCKS=0",
	)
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

	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return result, errors.New("git " + strings.Join(args, " ") + " timed out after " + limit.String())
		}
	}

	return result, err

}

func Error(result Result, err error, fallback string) error {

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
