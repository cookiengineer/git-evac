package config

import (
	"fmt"
	"os"
	"path/filepath"
	"time"
)

func backupCorruptConfig(config_path string, data []byte) (string, error) {

	dir := filepath.Dir(config_path)
	base := filepath.Base(config_path)

	if dir == "" || dir == "." {
		dir = "."
	}

	backup_path := filepath.Join(dir, fmt.Sprintf("%s.invalid-%s.bak", base, time.Now().UTC().Format("20060102T150405.000000000")))

	if err := os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}

	tmp, err := os.CreateTemp(dir, "."+base+".backup-*.tmp")
	if err != nil {
		return "", err
	}

	tmp_name := tmp.Name()
	defer os.Remove(tmp_name)

	if err := tmp.Chmod(0600); err != nil {
		tmp.Close()
		return "", err
	}

	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return "", err
	}

	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return "", err
	}

	if err := tmp.Close(); err != nil {
		return "", err
	}

	if err := os.Rename(tmp_name, backup_path); err != nil {
		return "", err
	}

	return backup_path, nil

}
