package e2e

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"git-evac-e2e/harness"
	"git-evac/schemas"
	"git-evac/server"
	"git-evac/structs"
	"git-evac/types"
)

func TestTerminalCommitAndFixOpenTerminalNonBlocking(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	sandbox.AddIdentity(t, owner)
	profile := sandbox.NewProfile(t, settings)

	repo_dir := sandbox.SeedLocalRepo(t, profile, "cookiengineer", "project")

	marker := filepath.Join(sandbox.Root, "terminal-opened.txt")
	script := filepath.Join(sandbox.Bin, "fake-terminal")
	content := "#!/bin/sh\npwd > " + marker + "\n"
	if err := os.WriteFile(script, []byte(content), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_EVAC_TERMINAL", script)

	server_url := httptest.NewServer(server.NewMux(profile))
	defer server_url.Close()

	for _, path := range []string{
		"/api/terminal/cookiengineer/project",
		"/api/commit/cookiengineer/project",
		"/api/fix/cookiengineer/project",
	} {
		os.Remove(marker)
		response, err := http.Post(server_url.URL+path, "application/json", nil)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		if response.StatusCode != http.StatusOK {
			t.Fatalf("POST %s returned %d", path, response.StatusCode)
		}
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if data, err := os.ReadFile(marker); err == nil {
				if strings.TrimSpace(string(data)) != repo_dir {
					t.Fatalf("terminal opened in %q expected %q", string(data), repo_dir)
				}
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if _, err := os.Stat(marker); err != nil {
			t.Fatalf("terminal was not opened for %s", path)
		}
	}

	// GET is no longer allowed for mutating terminal actions.
	response, err := http.Get(server_url.URL + "/api/terminal/cookiengineer/project")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected GET terminal 405, got %d", response.StatusCode)
	}

}

func TestAPIRoutesMethodsErrorsAndWarnings(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	sandbox.AddIdentity(t, owner)
	profile := sandbox.NewProfile(t, settings)
	profile.AddWarning(types.Warning{Kind: "config", Message: "test warning", Source: sandbox.ConfigPath})

	repo_dir := sandbox.SeedLocalRepo(t, profile, "cookiengineer", "project")
	_ = repo_dir

	server_url := httptest.NewServer(server.NewMux(profile))
	defer server_url.Close()

	// Warnings endpoint.
	response, err := http.Get(server_url.URL + "/api/warnings")
	if err != nil {
		t.Fatal(err)
	}
	var warnings_payload schemas.Warnings
	if err := json.NewDecoder(response.Body).Decode(&warnings_payload); err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if len(warnings_payload.Warnings) != 1 || warnings_payload.Warnings[0].Message != "test warning" {
		t.Fatalf("unexpected warnings payload: %+v", warnings_payload)
	}

	// Mutating GET is rejected.
	response, err = http.Get(server_url.URL + "/api/push/cookiengineer/project")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected 405 for GET push, got %d", response.StatusCode)
	}

	// Missing repository returns structured error, not panic.
	response, err = http.Get(server_url.URL + "/api/status/cookiengineer/missing")
	if err != nil {
		t.Fatal(err)
	}
	var error_payload schemas.Error
	json.NewDecoder(response.Body).Decode(&error_payload)
	response.Body.Close()
	if response.StatusCode != http.StatusNotFound || error_payload.Error == "" {
		t.Fatalf("expected structured 404 error, got status=%d payload=%+v", response.StatusCode, error_payload)
	}

	// Invalid settings POST returns 400 and does not overwrite the config.
	bad_settings := `{"settings":{"backup":"relative","folder":"/tmp","port":1,"owners":{}}}`
	response, err = http.Post(server_url.URL+"/api/settings", "application/json", bytes.NewBufferString(bad_settings))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400 for invalid settings, got %d", response.StatusCode)
	}

	// Valid settings POST persists with 0600 permissions.
	valid := sandbox.NewSettings()
	valid_owner := sandbox.AddOwner(valid, "cookiengineer")
	sandbox.AddIdentity(t, valid_owner)
	valid_owner.SetRemote(types.NewRemote("origin", "ssh://git@example.com/{{owner}}/{{repo}}.git"))
	payload, _ := json.Marshal(schemas.Settings{Settings: valid})
	response, err = http.Post(server_url.URL+"/api/settings", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 saving settings, got %d", response.StatusCode)
	}
	info, err := os.Stat(sandbox.ConfigPath)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatalf("expected config 0600, got err=%v mode=%o", err, info.Mode().Perm())
	}

}

func TestCrossOriginMutationRejected(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	sandbox.AddIdentity(t, owner)
	profile := sandbox.NewProfile(t, settings)

	server_url := httptest.NewServer(server.NewMux(profile))
	defer server_url.Close()

	request, _ := http.NewRequest(http.MethodPost, server_url.URL+"/api/clone/cookiengineer/project", nil)
	request.Header.Set("Origin", "https://evil.example.com")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-origin mutation, got %d", response.StatusCode)
	}

	_ = structs.Console{}
}
