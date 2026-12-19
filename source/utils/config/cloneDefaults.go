package config

import "git-evac/structs"

func cloneDefaults(defaults *structs.Settings) *structs.Settings {
	if defaults == nil {
		return structs.NewSettings("", "", 3000)
	}
	settings := structs.NewSettings(defaults.GetBackup(), defaults.GetFolder(), defaults.GetPort())
	settings.SetConfig(defaults.GetConfig())
	return settings
}
