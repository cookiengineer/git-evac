package paths

import (
	os_user "os/user"
	"path/filepath"
	"strings"
)

// NormalizeFolder expands a leading "~/" using the current user's home
// directory (or HOME where appropriate), cleans the path and verifies that it
// is an absolute path that does not point to the filesystem root.
func NormalizeFolder(path string) (string, bool) {

	tmp := strings.TrimSpace(path)

	if tmp == "" {
		return "", false
	}

	if strings.HasPrefix(tmp, "~/") {

		home := strings.TrimSpace(userHomeDir())

		if home == "" {
			if env, err := os_user.Current(); err == nil && env.HomeDir != "" {
				home = env.HomeDir
			}
		}

		if home == "" {
			return "", false
		}

		tmp = filepath.Join(home, tmp[2:])

	} else if strings.HasPrefix(tmp, "~") {
		return "", false
	}

	if !strings.HasPrefix(tmp, "/") {
		return "", false
	}

	resolved := filepath.Clean(tmp)

	if resolved == "/" || resolved == "." {
		return "", false
	}

	if !strings.HasPrefix(resolved, "/") {
		return "", false
	}

	return resolved, true

}

func IsFolder(path string) bool {

	normalized, ok := NormalizeFolder(path)

	if !ok {
		return false
	}

	// A normalized path must be stored in its canonical form.
	return normalized == path

}
