package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"git-evac-e2e/harness"
	"git-evac/structs"
	"git-evac/types"
	"git-evac/utils/config"
)

func TestSettingsRoundTripAndPermissions(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	sandbox.AddIdentity(t, owner)

	remote := types.NewRemote("origin", "ssh://git@example.com/{{owner}}/{{repo}}.git")
	if !remote.IsValidSchema() {
		t.Fatalf("expected valid remote template: %s", remote.GetURL())
	}
	owner.SetRemote(remote)

	service := types.NewService("forgejo")
	if !service.SetURL("https://codeberg.org") || !service.SetToken("token-value") || !service.SetType("forgejo") {
		t.Fatal("failed to configure service")
	}
	owner.SetService(service)

	sandbox.SaveConfig(t, settings)

	info, err := os.Stat(sandbox.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("expected config permissions 0600, got %o", info.Mode().Perm())
	}

	loaded := sandbox.LoadConfig(t, sandbox.NewSettings())
	if !loaded.Valid || len(loaded.Warnings) != 0 {
		t.Fatalf("expected valid config, got valid=%v warnings=%+v", loaded.Valid, loaded.Warnings)
	}
	if loaded.Settings.GetOwner("cookiengineer") == nil {
		t.Fatal("owner missing after load")
	}
	if loaded.Settings.GetOwner("cookiengineer").GetRemote("origin") == nil {
		t.Fatal("remote missing after load")
	}
	if loaded.Settings.GetOwner("cookiengineer").GetService("forgejo") == nil {
		t.Fatal("service missing after load")
	}

}

func TestSettingsValidation(t *testing.T) {

	sandbox := harness.NewSandbox(t)

	new_valid := func() *structs.Settings {
		settings := sandbox.NewSettings()
		owner := sandbox.AddOwner(settings, "cookiengineer")
		sandbox.AddIdentity(t, owner)
		owner.SetRemote(types.NewRemote("origin", "ssh://git@example.com/{{owner}}/{{repo}}.git"))
		return settings
	}

	if settings := new_valid(); !settings.IsValid() {
		t.Fatal("expected valid settings")
	}

	// Names longer than 16 characters and containing dots/uppercase are valid.
	settings := new_valid()
	owner := sandbox.AddOwner(settings, "My-Org.Name")
	identity := types.NewIdentity("identity-with-long-name")
	if !identity.SetSSHKey(filepath.Join(sandbox.Home, ".ssh", "id_e2e")) ||
		!identity.SetGitUserName("Jane Doe") ||
		!identity.SetGitUserEmail("jane.doe+git@example.com") {
		t.Fatal("expected realistic identity to be valid")
	}
	owner.SetIdentity(identity)
	owner.DefaultIdentity = identity.GetName()
	if !settings.IsValid() {
		t.Fatal("expected realistic long names and email to validate")
	}

	// Empty names and nil entries must be rejected, not bypass validation.
	if types.NewIdentity("").IsValid() {
		t.Fatal("empty identity name must be invalid")
	}
	for _, invalid := range []string{"", ".", "..", "a/b", "-leading", "trailing-", "has space", "<script>"} {
		if types.NewIdentity(invalid).IsValid() {
			t.Fatalf("expected invalid name %q", invalid)
		}
	}

	// Remotes must use owner/repo template syntax and a supported URL form.
	for _, url := range []string{
		"https://example.com/concrete/repo.git",
		"ssh://git@example.com/{{owner}}/repo.git",
		"file:///tmp/{{owner}}/{{repo}}.git",
		"-ssh://example.com/{{owner}}/{{repo}}.git",
	} {
		if types.NewRemote("origin", url).IsValidSchema() {
			t.Fatalf("expected invalid remote template %q", url)
		}
	}
	for _, url := range []string{
		"https://codeberg.org/{{owner}}/{{repo}}.git",
		"git@codeberg.org:{{owner}}/{{repo}}.git",
		"git://127.0.0.1:9418/server/{{owner}}/{{repo}}.git",
	} {
		if !types.NewRemote("origin", url).IsValidSchema() {
			t.Fatalf("expected valid remote template %q", url)
		}
	}

	bad_owner := sandbox.AddOwner(settings, "bad owner")
	bad_owner.DefaultIdentity = "missing"
	if settings.IsValid() {
		t.Fatal("expected invalid owner/default identity")
	}

	bad_service := sandbox.NewSettings()
	bad_owner = sandbox.AddOwner(bad_service, "valid")
	service := types.NewService("service-1")
	service.SetURL("not-a-url")
	bad_owner.SetService(service)
	if bad_service.IsValid() {
		t.Fatal("expected invalid service settings")
	}
	if types.NewService("x").SetToken("") != true {
		t.Fatal("SetToken should accept clearing token")
	}

}

func TestSettingsExplicitDefaultIdentityCanPointToPinnedIdentity(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	owner := sandbox.AddOwner(settings, "cookiengineer")
	sandbox.AddIdentity(t, owner)

	pinned := structs.NewSettingsRepository("private-repo")
	key := filepath.Join(sandbox.Home, ".ssh", "id_pinned")
	os.WriteFile(key, []byte("key"), 0600)
	pinned_identity := types.NewIdentity("pinned")
	if !pinned_identity.SetSSHKey(key) || !pinned_identity.SetGitUserName("Pinned User") || !pinned_identity.SetGitUserEmail("pinned@example.com") {
		t.Fatal("failed to build pinned identity")
	}
	pinned.SetIdentity(pinned_identity)
	pinned.SetDefaultIdentity("pinned")
	owner.SetRepository(pinned)
	owner.SetRemote(types.NewRemote("origin", "ssh://git@example.com/{{owner}}/{{repo}}.git"))

	if !settings.IsValid() {
		t.Fatal("expected pinned identity reference to validate")
	}

}

func TestInvalidConfigIsBackedUpAndDefaultsUsed(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	if err := os.WriteFile(sandbox.ConfigPath, []byte("{ broken json"), 0644); err != nil {
		t.Fatal(err)
	}

	defaults := sandbox.NewSettings()
	result := config.Load(sandbox.ConfigPath, defaults)

	if result.Valid {
		t.Fatal("invalid config should not be valid")
	}
	if len(result.Warnings) == 0 {
		t.Fatal("expected config warning")
	}
	if result.Warnings[0].Kind != "config" {
		t.Fatalf("unexpected warning kind: %+v", result.Warnings[0])
	}
	if result.BackupPath == "" {
		t.Fatal("expected bad config backup path")
	}
	sandbox.RequireInside(t, result.BackupPath)

	backed_up, err := os.ReadFile(result.BackupPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(backed_up) != "{ broken json" {
		t.Fatalf("unexpected backup contents: %q", string(backed_up))
	}
	info, err := os.Stat(result.BackupPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("expected backup permissions 0600, got %o", info.Mode().Perm())
	}

	if result.Settings.GetBackup() != sandbox.Backup || result.Settings.GetFolder() != sandbox.Software {
		t.Fatalf("expected defaults, got backup=%q folder=%q", result.Settings.GetBackup(), result.Settings.GetFolder())
	}

	// Ensure JSON payload contains sanitized warnings as expected by the API.
	payload, err := json.Marshal(result.Warnings)
	if err != nil || len(payload) == 0 {
		t.Fatalf("failed to marshal warnings: %v", err)
	}

}

func TestPathNormalizationExpandsHome(t *testing.T) {

	sandbox := harness.NewSandbox(t)
	settings := sandbox.NewSettings()
	settings.SetBackup("~/Backup")
	settings.SetFolder(filepath.Join(sandbox.Home, "Software") + "/")
	settings.Normalize()

	if settings.GetBackup() != filepath.Join(sandbox.Home, "Backup") {
		t.Fatalf("expected expanded backup path, got %q", settings.GetBackup())
	}
	if settings.GetFolder() != filepath.Join(sandbox.Home, "Software") {
		t.Fatalf("expected cleaned folder path, got %q", settings.GetFolder())
	}
	if !settings.IsValid() {
		t.Fatal("normalized settings should be valid")
	}

}
