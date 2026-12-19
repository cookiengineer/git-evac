package config

import (
	"encoding/json"
	"os"

	"git-evac/structs"
	"git-evac/types"
)

type LoadResult struct {
	Settings   *structs.Settings
	Warnings   []types.Warning
	BackupPath string
	Valid      bool
}

// Load reads and validates a config file. Missing files use defaults. Invalid
// files are copied to a timestamped backup path inside the same directory and
// defaults are returned together with a structured warning.
func Load(config_path string, defaults *structs.Settings) *LoadResult {

	result := &LoadResult{
		Settings: cloneDefaults(defaults),
		Warnings: make([]types.Warning, 0),
	}

	if result.Settings == nil {
		result.Settings = structs.NewSettings("", "", 3000)
	}

	if config_path == "" {
		result.Settings.Normalize()
		result.Valid = result.Settings.IsValid()
		return result
	}

	result.Settings.SetConfig(config_path)
	result.Settings.Normalize()

	info, stat_err := os.Stat(config_path)

	if stat_err != nil {
		if os.IsNotExist(stat_err) {
			result.Valid = result.Settings.IsValid()
			return result
		}
		result.Warnings = append(result.Warnings, types.Warning{
			Kind:    "config",
			Message: "Could not read config file; using default settings",
			Source:  config_path,
			Details: stat_err.Error(),
		})
		return result
	}

	if info.IsDir() {
		result.Warnings = append(result.Warnings, types.Warning{
			Kind:    "config",
			Message: "Config path is a directory; using default settings",
			Source:  config_path,
		})
		return result
	}

	data, read_err := os.ReadFile(config_path)

	if read_err != nil {
		result.Warnings = append(result.Warnings, types.Warning{
			Kind:    "config",
			Message: "Could not read config file; using default settings",
			Source:  config_path,
			Details: read_err.Error(),
		})
		return result
	}

	loaded := cloneDefaults(defaults)
	loaded.SetConfig(config_path)

	unmarshal_err := json.Unmarshal(data, loaded)
	loaded.Normalize()

	validation_ok := unmarshal_err == nil && loaded.IsValid()

	if validation_ok {
		result.Settings = loaded
		result.Valid = true
		return result
	}

	details := "settings validation failed"

	if unmarshal_err != nil {
		details = unmarshal_err.Error()
	}

	backup_path, backup_err := backupCorruptConfig(config_path, data)

	message := "Invalid config file; backed it up and using default settings"
	source := config_path

	if backup_err != nil {
		message = "Invalid config file; could not back it up and using default settings"
		source = config_path
		details = details + "; backup failed: " + backup_err.Error()
	} else {
		result.BackupPath = backup_path
		source = backup_path
		if result.Settings != nil {
			result.Settings.SetConfig(config_path)
		}
	}

	result.Warnings = append(result.Warnings, types.Warning{
		Kind:    "config",
		Message: message,
		Source:  source,
		Details: details,
	})

	result.Settings.Normalize()
	result.Valid = false

	return result

}
