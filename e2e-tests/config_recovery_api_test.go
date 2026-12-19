package e2e

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"git-evac-e2e/harness"
	"git-evac/schemas"
	"git-evac/server"
)

func TestConfigRecoveryWarningIsExposedThroughAPI(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	if err := os.WriteFile(sandbox.ConfigPath, []byte("not json"), 0644); err != nil {
		t.Fatal(err)
	}

	defaults := sandbox.NewSettings()
	loaded := sandbox.LoadConfig(t, defaults)
	if loaded.Valid || len(loaded.Warnings) == 0 {
		t.Fatalf("expected recovered defaults with warning, got valid=%v warnings=%+v", loaded.Valid, loaded.Warnings)
	}
	sandbox.RequireInside(t, loaded.BackupPath)

	profile := sandbox.NewProfile(t, loaded.Settings)
	profile.SetWarnings(loaded.Warnings)

	server_url := httptest.NewServer(server.NewMux(profile))
	defer server_url.Close()

	response, err := http.Get(server_url.URL + "/api/warnings")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	var payload schemas.Warnings
	if err := json.NewDecoder(response.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	if len(payload.Warnings) != 1 || payload.Warnings[0].Kind != "config" {
		t.Fatalf("expected config warning from API, got %+v", payload)
	}

	// The settings returned to the frontend use the sandbox defaults and keep
	// the config path for subsequent saves.
	settings_response, err := http.Get(server_url.URL + "/api/settings")
	if err != nil {
		t.Fatal(err)
	}
	defer settings_response.Body.Close()
	var settings_payload schemas.Settings
	if err := json.NewDecoder(settings_response.Body).Decode(&settings_payload); err != nil {
		t.Fatal(err)
	}
	if settings_payload.Settings == nil || settings_payload.Settings.GetBackup() != sandbox.Backup || settings_payload.Settings.GetFolder() != sandbox.Software {
		t.Fatalf("expected sandbox defaults, got %+v", settings_payload.Settings)
	}
	sandbox.RequireInside(t, settings_payload.Settings.GetBackup())
	sandbox.RequireInside(t, settings_payload.Settings.GetFolder())

}
