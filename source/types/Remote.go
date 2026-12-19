package types

import utils_strings "git-evac/utils/strings"
import "encoding/json"
import "net/url"
import "regexp"
import "strings"
import "sync"

var scpRemotePattern = regexp.MustCompile(`^[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:[^\s]+$`)

type Remote struct {
	mutex sync.RWMutex
	Name  string `json:"name"`
	URL   string `json:"url"`
}

func NewRemote(name string, url string) *Remote {

	var remote Remote
	remote.Name = name
	remote.URL = url
	return &remote

}

func (remote *Remote) MarshalJSON() ([]byte, error) {
	remote.mutex.RLock()
	defer remote.mutex.RUnlock()
	type Alias Remote
	return json.Marshal((*Alias)(remote))
}

func (remote *Remote) GetName() string {
	var result string
	remote.mutex.RLock()
	result = remote.Name
	remote.mutex.RUnlock()
	return result
}

func (remote *Remote) GetURL() string {
	var result string
	remote.mutex.RLock()
	result = remote.URL
	remote.mutex.RUnlock()
	return result
}

func (remote *Remote) SetURL(value string) {
	remote.mutex.Lock()
	remote.URL = value
	remote.mutex.Unlock()
}

func (remote *Remote) SetName(value string) {
	remote.mutex.Lock()
	remote.Name = value
	remote.mutex.Unlock()
}

func (remote *Remote) IsValid() bool {
	remote.mutex.RLock()
	defer remote.mutex.RUnlock()
	return remote.isValidLocked(false)
}

func (remote *Remote) IsValidSchema() bool {
	remote.mutex.RLock()
	defer remote.mutex.RUnlock()
	return remote.isValidLocked(true)
}

func (remote *Remote) isValidLocked(require_template bool) bool {

	if utils_strings.IsName(strings.TrimSpace(remote.Name)) == false {
		return false
	}

	value := strings.TrimSpace(remote.URL)

	if value == "" || strings.ContainsAny(value, "\n\r\t\x00") {
		return false
	}

	if strings.HasPrefix(value, "-") {
		return false
	}

	if require_template {
		if !strings.Contains(value, "{{owner}}") || !strings.Contains(value, "{{repo}}") {
			return false
		}
	}

	if strings.Contains(value, "{{") || strings.Contains(value, "}}") {
		if !require_template {
			return false
		}
		remaining := strings.ReplaceAll(value, "{{owner}}", "")
		remaining = strings.ReplaceAll(remaining, "{{repo}}", "")
		if strings.Contains(remaining, "{{") || strings.Contains(remaining, "}}") {
			return false
		}
	}

	expanded := strings.ReplaceAll(value, "{{owner}}", "owner")
	expanded = strings.ReplaceAll(expanded, "{{repo}}", "repo")

	if strings.Contains(expanded, "://") {

		parsed, err := url.Parse(expanded)
		if err != nil {
			return false
		}

		switch parsed.Scheme {
		case "ssh", "http", "https", "git":
			if parsed.Host == "" || parsed.Hostname() == "" {
				return false
			}
			if strings.HasPrefix(parsed.Hostname(), "-") {
				return false
			}
			return true
		default:
			return false
		}

	}

	return scpRemotePattern.MatchString(expanded)

}

func (remote *Remote) ToURL(owner string, repository string) string {

	remote.mutex.RLock()
	defer remote.mutex.RUnlock()

	if !remote.isValidLocked(true) {
		return ""
	}

	tmp := strings.TrimSpace(remote.URL)
	tmp = strings.ReplaceAll(tmp, "{{owner}}", owner)
	tmp = strings.ReplaceAll(tmp, "{{repo}}", repository)

	return tmp

}

func (remote *Remote) Normalize() bool {

	remote.mutex.Lock()
	defer remote.mutex.Unlock()

	remote.Name = strings.TrimSpace(remote.Name)
	remote.URL = strings.TrimSpace(remote.URL)

	return remote.isValidLocked(true)

}
