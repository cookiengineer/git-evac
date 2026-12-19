package structs

import utils_paths "git-evac/utils/paths"
import utils_strings "git-evac/utils/strings"
import "encoding/json"
import "sync"

type Settings struct {
	mutex  sync.RWMutex
	Config string                    `json:"-"`
	Backup string                    `json:"backup"`
	Folder string                    `json:"folder"`
	Port   uint16                    `json:"port"`
	Owners map[string]*SettingsOwner `json:"owners"`
}

func NewSettings(backup string, folder string, port uint16) *Settings {

	var settings Settings

	settings.Config = ""
	settings.Backup = backup
	settings.Folder = folder
	settings.Port = port
	settings.Owners = make(map[string]*SettingsOwner)

	return &settings

}

func (settings *Settings) MarshalJSON() ([]byte, error) {

	settings.mutex.RLock()
	defer settings.mutex.RUnlock()

	type Alias Settings

	return json.Marshal((*Alias)(settings))

}

func (settings *Settings) UnmarshalJSON(data []byte) error {

	settings.mutex.Lock()
	defer settings.mutex.Unlock()

	type Alias Settings
	alias := (*Alias)(settings)

	err := json.Unmarshal(data, alias)

	if err != nil {
		return err
	}

	if settings.Owners == nil {
		settings.Owners = make(map[string]*SettingsOwner)
	}

	return nil

}

func (settings *Settings) GetConfig() string {

	var result string

	settings.mutex.RLock()
	result = settings.Config
	settings.mutex.RUnlock()

	return result

}

func (settings *Settings) GetBackup() string {

	var result string

	settings.mutex.RLock()
	result = settings.Backup
	settings.mutex.RUnlock()

	return result

}

func (settings *Settings) GetFolder() string {

	var result string

	settings.mutex.RLock()
	result = settings.Folder
	settings.mutex.RUnlock()

	return result

}

func (settings *Settings) GetPort() uint16 {

	var result uint16

	settings.mutex.RLock()
	result = settings.Port
	settings.mutex.RUnlock()

	return result

}

func (settings *Settings) GetOwner(name string) *SettingsOwner {

	var result *SettingsOwner = nil

	if name != "" {

		settings.mutex.RLock()

		owner, ok := settings.Owners[name]

		if ok == true {
			result = owner
		}

		settings.mutex.RUnlock()

	}

	return result

}

func (settings *Settings) GetOwners() map[string]*SettingsOwner {

	settings.mutex.RLock()
	defer settings.mutex.RUnlock()

	result := make(map[string]*SettingsOwner, len(settings.Owners))

	for name, owner := range settings.Owners {
		result[name] = owner
	}

	return result

}

func (settings *Settings) SetConfig(value string) {

	settings.mutex.Lock()
	settings.Config = value
	settings.mutex.Unlock()

}

func (settings *Settings) SetBackup(value string) {

	settings.mutex.Lock()
	settings.Backup = value
	settings.mutex.Unlock()

}

func (settings *Settings) SetFolder(value string) {

	settings.mutex.Lock()
	settings.Folder = value
	settings.mutex.Unlock()

}

func (settings *Settings) SetPort(value uint16) {

	settings.mutex.Lock()
	settings.Port = value
	settings.mutex.Unlock()

}

func (settings *Settings) SetOwners(value map[string]*SettingsOwner) {

	settings.mutex.Lock()
	settings.Owners = value
	settings.mutex.Unlock()

}

func (settings *Settings) Normalize() {

	if settings == nil {
		return
	}

	settings.mutex.Lock()

	if normalized, ok := utils_paths.NormalizeFolder(settings.Backup); ok {
		settings.Backup = normalized
	}
	if normalized, ok := utils_paths.NormalizeFolder(settings.Folder); ok {
		settings.Folder = normalized
	}

	owners := settings.Owners
	settings.mutex.Unlock()

	for _, owner := range owners {
		if owner != nil {
			owner.Normalize()
		}
	}

}

func (settings *Settings) IsValid() bool {

	if settings == nil {
		return false
	}

	settings.mutex.RLock()

	backup := settings.Backup
	folder := settings.Folder
	port := settings.Port
	owners := make(map[string]*SettingsOwner, len(settings.Owners))

	for name, owner := range settings.Owners {
		owners[name] = owner
	}

	settings.mutex.RUnlock()

	if backup == "" || folder == "" || port == 0 {
		return false
	}

	if !utils_paths.IsFolder(backup) || !utils_paths.IsFolder(folder) {
		return false
	}

	if port <= 1025 || port >= 65535 {
		return false
	}

	if backup == folder {
		return false
	}

	for name, owner := range owners {

		if !utils_strings.IsName(name) || owner == nil {
			return false
		}

		if owner.Name != "" && owner.Name != name {
			return false
		}

		if !owner.IsValid() {
			return false
		}

	}

	return true

}
