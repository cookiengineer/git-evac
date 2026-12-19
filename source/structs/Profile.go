package structs

import "git-evac/types"
import "io/fs"
import os_user "os/user"
import "sync"

type Profile struct {
	mutex        sync.RWMutex
	Backups      map[string]*BackupOwner     `json:"backups"`
	Repositories map[string]*RepositoryOwner `json:"repositories"`
	Settings     *Settings                   `json:"settings"`
	Console      *Console                    `json:"console"`
	Warnings     []types.Warning             `json:"warnings"`
	Filesystem   *fs.FS                      `json:"-"`
}

func NewProfile(console *Console, settings *Settings) *Profile {

	var profile Profile

	profile.Backups = make(map[string]*BackupOwner)
	profile.Repositories = make(map[string]*RepositoryOwner)
	profile.Warnings = make([]types.Warning, 0)

	if console != nil {
		profile.Console = console
	} else {
		profile.Console = NewConsole(nil, nil, 0)
	}

	if settings != nil {

		profile.Settings = settings

	} else {

		user, err := os_user.Current()

		if err == nil {
			profile.Settings = NewSettings(user.HomeDir+"/Backup", user.HomeDir+"/Software", 3000)
		} else {
			profile.Settings = NewSettings("", "", 3000)
		}

	}

	profile.Filesystem = nil

	return &profile

}

func (profile *Profile) AddWarning(warning types.Warning) {

	profile.mutex.Lock()
	profile.Warnings = append(profile.Warnings, warning)
	profile.mutex.Unlock()

}

func (profile *Profile) SetWarnings(warnings []types.Warning) {

	profile.mutex.Lock()
	profile.Warnings = append([]types.Warning{}, warnings...)
	profile.mutex.Unlock()

}

func (profile *Profile) SnapshotWarnings() []types.Warning {

	profile.mutex.RLock()
	defer profile.mutex.RUnlock()

	result := make([]types.Warning, len(profile.Warnings))
	copy(result, profile.Warnings)
	return result

}

func (profile *Profile) Update(settings *Settings) {

	if settings == nil {
		return
	}

	profile.mutex.Lock()
	if profile.Settings == nil {
		profile.Settings = NewSettings(settings.GetBackup(), settings.GetFolder(), settings.GetPort())
		profile.Settings.SetConfig(settings.GetConfig())
	}
	target := profile.Settings
	profile.mutex.Unlock()

	target.SetBackup(settings.GetBackup())
	target.SetFolder(settings.GetFolder())
	target.SetPort(settings.GetPort())
	if settings.GetConfig() != "" {
		target.SetConfig(settings.GetConfig())
	}
	target.SetOwners(settings.GetOwners())

}

func (profile *Profile) RefreshStatus() {

	for owner_name, owner := range profile.SnapshotRepositories() {

		settings_owner := profile.Settings.GetOwner(owner_name)

		for repository_name, repo := range owner.SnapshotRepositories() {
			repo.Status()
			profile.UpdateRepositorySettingsStatus(settings_owner, owner_name, repository_name, repo)
		}

	}

}

func (profile *Profile) Refresh() {

	profile.RefreshBackups()
	profile.RefreshLocalRepositories()
	profile.RefreshServiceRepositories()
	profile.RefreshStatus()

}

func (profile *Profile) SnapshotRepositories() map[string]*RepositoryOwner {

	profile.mutex.RLock()
	defer profile.mutex.RUnlock()

	result := make(map[string]*RepositoryOwner, len(profile.Repositories))

	for name, owner := range profile.Repositories {
		result[name] = owner
	}

	return result

}

func (profile *Profile) SnapshotBackups() map[string]*BackupOwner {

	profile.mutex.RLock()
	defer profile.mutex.RUnlock()

	result := make(map[string]*BackupOwner, len(profile.Backups))

	for name, owner := range profile.Backups {
		result[name] = owner
	}

	return result

}
