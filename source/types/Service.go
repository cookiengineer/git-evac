package types

import utils_strings "git-evac/utils/strings"
import "encoding/json"
import "net/url"
import "strings"
import "sync"

type Service struct {
	mutex sync.RWMutex
	Name  string `json:"name"`
	URL   string `json:"url"`
	Type  string `json:"type"`
	Token string `json:"token"`
}

func NewService(name string) *Service {
	var service Service
	service.Name = name
	service.Type = ""
	return &service
}

func (service *Service) MarshalJSON() ([]byte, error) {
	service.mutex.RLock()
	defer service.mutex.RUnlock()
	type Alias Service
	return json.Marshal((*Alias)(service))
}

func (service *Service) GetName() string {
	var result string
	service.mutex.RLock()
	result = service.Name
	service.mutex.RUnlock()
	return result
}

func (service *Service) GetURL() string {
	var result string
	service.mutex.RLock()
	result = service.URL
	service.mutex.RUnlock()
	return result
}

func (service *Service) GetType() string {
	var result string
	service.mutex.RLock()
	result = service.Type
	service.mutex.RUnlock()
	return result
}

func (service *Service) GetToken() string {
	var result string
	service.mutex.RLock()
	result = service.Token
	service.mutex.RUnlock()
	return result
}

func isValidServiceType(value string) bool {
	switch value {
	case "forgejo", "github", "gitlab", "gitea", "gogs":
		return true
	}
	return false
}

func isValidServiceURL(value string) bool {
	if value == "" || strings.ContainsAny(value, "\n\r\t\x00") {
		return false
	}
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return false
	}
	if parsed.Host == "" || parsed.Hostname() == "" {
		return false
	}
	return true
}

func (service *Service) IsValid() bool {

	service.mutex.RLock()
	defer service.mutex.RUnlock()

	if !utils_strings.IsName(strings.TrimSpace(service.Name)) {
		return false
	}

	if !isValidServiceURL(strings.TrimSpace(service.URL)) {
		return false
	}

	if !isValidServiceType(strings.TrimSpace(service.Type)) {
		return false
	}

	if strings.ContainsAny(service.Token, "\n\r\x00") || len(service.Token) > 4096 {
		return false
	}

	return true

}

func (service *Service) SetURL(value string) bool {

	value = strings.TrimSpace(value)
	value = strings.TrimRight(value, "/")

	if !isValidServiceURL(value) {
		return false
	}

	service.mutex.Lock()
	defer service.mutex.Unlock()

	service.URL = value

	parsed, _ := url.Parse(value)

	if service.Type == "" || service.Type == "git" {
		host := strings.ToLower(parsed.Hostname())
		if host == "codeberg.org" || strings.HasSuffix(host, ".codeberg.org") {
			service.Type = "forgejo"
		} else if host == "github.com" || host == "api.github.com" {
			service.Type = "github"
		} else if host == "gitlab.com" {
			service.Type = "gitlab"
		}
	}

	return true

}

func (service *Service) SetToken(value string) bool {

	value = strings.TrimSpace(value)

	if strings.ContainsAny(value, "\n\r\x00") || len(value) > 4096 {
		return false
	}

	service.mutex.Lock()
	service.Token = value
	service.mutex.Unlock()
	return true

}

func (service *Service) SetType(value string) bool {

	value = strings.TrimSpace(value)

	if !isValidServiceType(value) {
		return false
	}

	service.mutex.Lock()
	service.Type = value
	service.mutex.Unlock()
	return true

}

func (service *Service) Normalize() bool {

	service.mutex.Lock()
	defer service.mutex.Unlock()

	service.Name = strings.TrimSpace(service.Name)
	service.URL = strings.TrimRight(strings.TrimSpace(service.URL), "/")
	service.Type = strings.TrimSpace(service.Type)
	service.Token = strings.TrimSpace(service.Token)

	if (service.Type == "" || service.Type == "git") && service.URL != "" {
		if parsed, err := url.Parse(service.URL); err == nil {
			host := strings.ToLower(parsed.Hostname())
			if host == "codeberg.org" || strings.HasSuffix(host, ".codeberg.org") {
				service.Type = "forgejo"
			} else if host == "github.com" || host == "api.github.com" {
				service.Type = "github"
			} else if host == "gitlab.com" {
				service.Type = "gitlab"
			}
		}
	}

	return utils_strings.IsName(service.Name) && isValidServiceURL(service.URL) &&
		isValidServiceType(service.Type) && !strings.ContainsAny(service.Token, "\n\r\x00") &&
		len(service.Token) <= 4096

}
