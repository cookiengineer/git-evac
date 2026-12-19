package config

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"git-evac/structs"
)

// Save writes settings atomically with restrictive permissions.
func Save(config_path string, settings *structs.Settings) error {

	if config_path == "" {
		return errors.New("config file path is empty")
	}

	if settings == nil {
		return errors.New("settings are nil")
	}

	settings.Normalize()

	if !settings.IsValid() {
		return errors.New("settings are invalid")
	}

	dir := filepath.Dir(config_path)

	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}

	payload, err := json.MarshalIndent(settings, "", "\t")
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, "."+filepath.Base(config_path)+".tmp-*")
	if err != nil {
		return err
	}

	tmp_name := tmp.Name()
	defer os.Remove(tmp_name)

	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return err
	}

	if _, err := tmp.Write(payload); err != nil {
		tmp.Close()
		return err
	}

	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}

	if err := tmp.Close(); err != nil {
		return err
	}

	if err := os.Rename(tmp_name, config_path); err != nil {
		return err
	}

	return nil

}
