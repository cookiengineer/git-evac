package types

import utils_strings "git-evac/utils/strings"
import "encoding/json"
import "os"
import "path/filepath"
import "strings"
import "sync"

func expandHomePath(sshkey string) string {
	if strings.HasPrefix(sshkey, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			return filepath.Join(home, sshkey[2:])
		}
	}
	return sshkey
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

func toIdentitySSHCommand(sshkey string) string {
	expanded := expandHomePath(sshkey)
	return "ssh -i " + shellQuote(expanded) + " -F /dev/null -o IdentitiesOnly=yes"
}

func isValidIdentitySSHKey(sshkey string) bool {

	if sshkey == "" || len(sshkey) > 1024 {
		return false
	}

	if strings.ContainsAny(sshkey, "\n\r\t\x00") {
		return false
	}

	if strings.Contains(sshkey, "\"") {
		return false
	}

	if strings.HasPrefix(sshkey, "~/") {
		if strings.Contains(sshkey[2:], "~") {
			return false
		}
	} else if strings.HasPrefix(sshkey, "/") {
		if strings.Contains(sshkey, "~") {
			return false
		}
	} else {
		return false
	}

	cleaned := filepath.Clean(sshkey)
	if cleaned != sshkey {
		return false
	}

	for i := 0; i < len(sshkey); i++ {
		chr := sshkey[i]
		if chr < 0x20 || chr == 0x7f {
			return false
		}
	}

	return true

}

func isValidIdentityGitUserName(username string) bool {

	if username == "" || len(username) > 128 {
		return false
	}

	has_letter := false

	for u := 0; u < len(username); u++ {

		chr := username[u]

		if chr >= 'a' && chr <= 'z' {
			has_letter = true
			continue
		} else if chr >= 'A' && chr <= 'Z' {
			has_letter = true
			continue
		} else if chr >= '0' && chr <= '9' {
			continue
		} else if chr == ' ' || chr == '-' || chr == '_' || chr == '.' || chr == '\'' {
			continue
		}

		return false

	}

	return has_letter

}

type Identity struct {
	mutex  sync.RWMutex
	Name   string `json:"name"`
	SSHKey string `json:"ssh-key"`
	Git    struct {
		Core struct {
			SSHCommand string `json:"sshCommand"`
		} `json:"core"`
		User struct {
			Name  string `json:"name"`
			Email string `json:"email"`
		} `json:"user"`
	} `json:"git"`
}

func NewIdentity(name string) *Identity {

	var identity Identity

	identity.Name = name

	return &identity

}

func (identity *Identity) MarshalJSON() ([]byte, error) {

	identity.mutex.RLock()
	defer identity.mutex.RUnlock()

	type Alias Identity

	return json.Marshal((*Alias)(identity))

}

func (identity *Identity) GetName() string {
	var result string
	identity.mutex.RLock()
	result = identity.Name
	identity.mutex.RUnlock()
	return result
}

func (identity *Identity) GetSSHKey() string {
	var result string
	identity.mutex.RLock()
	result = identity.SSHKey
	identity.mutex.RUnlock()
	return result
}

func (identity *Identity) GetSSHCommand() string {
	var result string
	identity.mutex.RLock()
	result = identity.Git.Core.SSHCommand
	identity.mutex.RUnlock()
	return result
}

func (identity *Identity) GetGitUserName() string {
	var result string
	identity.mutex.RLock()
	result = identity.Git.User.Name
	identity.mutex.RUnlock()
	return result
}

func (identity *Identity) GetGitUserEmail() string {
	var result string
	identity.mutex.RLock()
	result = identity.Git.User.Email
	identity.mutex.RUnlock()
	return result
}

func (identity *Identity) SetName(value string) bool {
	value = strings.TrimSpace(value)
	if utils_strings.IsName(value) == false {
		return false
	}
	identity.mutex.Lock()
	identity.Name = value
	identity.mutex.Unlock()
	return true
}

func (identity *Identity) SetSSHKey(value string) bool {
	value = strings.TrimSpace(value)
	if isValidIdentitySSHKey(value) == false {
		return false
	}
	identity.mutex.Lock()
	identity.SSHKey = value
	identity.Git.Core.SSHCommand = toIdentitySSHCommand(value)
	identity.mutex.Unlock()
	return true
}

func (identity *Identity) SetGitUserName(value string) bool {
	value = strings.TrimSpace(value)
	if isValidIdentityGitUserName(value) == false {
		return false
	}
	identity.mutex.Lock()
	identity.Git.User.Name = value
	identity.mutex.Unlock()
	return true
}

func (identity *Identity) SetGitUserEmail(value string) bool {
	value = strings.TrimSpace(value)
	if utils_strings.IsEmail(value) == false {
		return false
	}
	identity.mutex.Lock()
	identity.Git.User.Email = value
	identity.mutex.Unlock()
	return true
}

func (identity *Identity) IsValid() bool {

	identity.mutex.RLock()
	defer identity.mutex.RUnlock()

	name := strings.TrimSpace(identity.Name)
	sshkey := strings.TrimSpace(identity.SSHKey)
	username := strings.TrimSpace(identity.Git.User.Name)
	useremail := strings.TrimSpace(identity.Git.User.Email)

	if utils_strings.IsName(name) == false {
		return false
	}

	if isValidIdentitySSHKey(sshkey) == false {
		return false
	}

	if isValidIdentityGitUserName(username) == false {
		return false
	}

	if utils_strings.IsEmail(useremail) == false {
		return false
	}

	return true

}

// Sanitize normalizes an identity and derives the SSH command from the key.
func (identity *Identity) Sanitize() bool {

	identity.mutex.Lock()
	defer identity.mutex.Unlock()

	name := strings.TrimSpace(identity.Name)
	sshkey := strings.TrimSpace(identity.SSHKey)
	username := strings.TrimSpace(identity.Git.User.Name)
	useremail := strings.TrimSpace(identity.Git.User.Email)

	if utils_strings.IsName(name) == false {
		return false
	}

	if isValidIdentitySSHKey(sshkey) == false {
		return false
	}

	if isValidIdentityGitUserName(username) == false {
		return false
	}

	if utils_strings.IsEmail(useremail) == false {
		return false
	}

	identity.Name = name
	identity.SSHKey = sshkey
	identity.Git.Core.SSHCommand = toIdentitySSHCommand(sshkey)
	identity.Git.User.Name = username
	identity.Git.User.Email = useremail

	return true

}
