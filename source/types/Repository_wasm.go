//go:build wasm

package types

import "strings"

func (repo *Repository) AddRemote(owner_name string, repo_name string, schema *Remote) bool {

	if schema == nil {
		return false
	}

	remote_url := schema.ToURL(owner_name, repo_name)
	if remote_url == "" {
		return false
	}

	repo.mutex.Lock()
	defer repo.mutex.Unlock()

	repo.Remotes[schema.GetName()] = NewRemote(schema.GetName(), remote_url)
	return true

}

func (repo *Repository) ApplyIdentity(identity *Identity) error {

	if identity != nil && identity.IsValid() {
		repo.SetIdentity(identity.GetName())
	}

	return nil

}

func (repo *Repository) ReadIdentityConfig() LocalIdentityConfig {
	return LocalIdentityConfig{}
}

func (repo *Repository) RemoveRemote(remote_name string) bool {

	repo.mutex.Lock()
	defer repo.mutex.Unlock()

	_, ok := repo.Remotes[remote_name]

	if ok == true {
		delete(repo.Remotes, remote_name)
		return true
	}

	return false

}

func (repo *Repository) IsCloned() bool {
	repo.mutex.RLock()
	defer repo.mutex.RUnlock()
	return repo.Cloned
}

func (repo *Repository) Init() bool {
	return false
}

func (repo *Repository) Status() bool {
	return false
}

func (repo *Repository) WorkDir() string {
	return strings.TrimSuffix(repo.GetFolder(), "/.git")
}

func (repo *Repository) ExistsOnDisk() bool {
	return false
}
