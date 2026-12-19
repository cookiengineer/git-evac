package paths

import "os"

// userHomeDir is separated so it can be overridden by tests through HOME.
func userHomeDir() string {
	if value := os.Getenv("HOME"); value != "" {
		return value
	}
	if value, err := os.UserHomeDir(); err == nil {
		return value
	}
	return ""
}
