package types

import "encoding/json"
import "sync"

type LocalIdentityConfig struct {
	Name       string
	Email      string
	SSHCommand string
}

type Repository struct {
	mutex            sync.RWMutex
	Name             string             `json:"name"`
	Folder           string             `json:"folder"` // /path/to/.git
	Branches         []string           `json:"branches"`
	Remotes          map[string]*Remote `json:"remotes"`
	CurrentBranch    string             `json:"current_branch"`
	CurrentRemote    string             `json:"current_remote"`
	IsPublic         bool               `json:"is_public"`
	HasLocalChanges  bool               `json:"has_local_changes"`
	HasRemoteChanges bool               `json:"has_remote_changes"`
	Identity         string             `json:"identity"`

	Cloned            bool     `json:"is_cloned"`
	IsDetached        bool     `json:"is_detached"`
	HasMergeConflict  bool     `json:"has_merge_conflict"`
	StagedChanges     bool     `json:"staged_changes"`
	UnstagedChanges   bool     `json:"unstaged_changes"`
	UntrackedChanges  bool     `json:"untracked_changes"`
	Ahead             int      `json:"ahead"`
	Behind            int      `json:"behind"`
	HasUpstream       bool     `json:"has_upstream"`
	NeedsRemoteFix    bool     `json:"needs_remote_fix"`
	NeedsIdentityFix  bool     `json:"needs_identity_fix"`
	MissingRemotes    []string `json:"missing_remotes"`
	MismatchedRemotes []string `json:"mismatched_remotes"`
	ExtraRemotes      []string `json:"extra_remotes"`
	IdentityMismatch  []string `json:"identity_mismatch"`
	CanFixRemotes     bool     `json:"can_fix_remotes"`
	IsService         bool     `json:"is_service,omitempty"`
}

func NewRepository(name string, folder string) *Repository {

	var repo Repository

	repo.Name = name
	repo.Folder = folder
	repo.Branches = make([]string, 0)
	repo.Remotes = make(map[string]*Remote)

	repo.CurrentBranch = "master"
	repo.CurrentRemote = "origin"
	repo.Identity = ""

	repo.MissingRemotes = make([]string, 0)
	repo.MismatchedRemotes = make([]string, 0)
	repo.ExtraRemotes = make([]string, 0)
	repo.IdentityMismatch = make([]string, 0)

	repo.Status()

	return &repo

}

func (repo *Repository) MarshalJSON() ([]byte, error) {

	repo.mutex.RLock()
	defer repo.mutex.RUnlock()

	type Alias Repository

	return json.Marshal((*Alias)(repo))

}

func (repo *Repository) GetName() string {
	var result string
	repo.mutex.RLock()
	result = repo.Name
	repo.mutex.RUnlock()
	return result
}

func (repo *Repository) GetFolder() string {
	var result string
	repo.mutex.RLock()
	result = repo.Folder
	repo.mutex.RUnlock()
	return result
}

func (repo *Repository) GetCurrentBranch() string {
	var result string
	repo.mutex.RLock()
	result = repo.CurrentBranch
	repo.mutex.RUnlock()
	return result
}

func (repo *Repository) GetCurrentRemote() string {
	var result string
	repo.mutex.RLock()
	result = repo.CurrentRemote
	repo.mutex.RUnlock()
	return result
}

func (repo *Repository) GetIdentity() string {
	var result string
	repo.mutex.RLock()
	result = repo.Identity
	repo.mutex.RUnlock()
	return result
}

func (repo *Repository) SetIdentity(value string) {
	repo.mutex.Lock()
	repo.Identity = value
	repo.mutex.Unlock()
}

func (repo *Repository) SetService(value bool) {
	repo.mutex.Lock()
	repo.IsService = value
	repo.mutex.Unlock()
}

func (repo *Repository) IsServiceRepository() bool {
	repo.mutex.RLock()
	defer repo.mutex.RUnlock()
	return repo.IsService
}

func (repo *Repository) SetCanFixRemotes(value bool) {
	repo.mutex.Lock()
	repo.CanFixRemotes = value
	repo.mutex.Unlock()
}

func (repo *Repository) SetSettingsStatus(needs_remote bool, needs_identity bool, missing []string, mismatched []string, extra []string, identity_mismatch []string) {
	repo.mutex.Lock()
	repo.NeedsRemoteFix = needs_remote
	repo.NeedsIdentityFix = needs_identity
	repo.MissingRemotes = append([]string{}, missing...)
	repo.MismatchedRemotes = append([]string{}, mismatched...)
	repo.ExtraRemotes = append([]string{}, extra...)
	repo.IdentityMismatch = append([]string{}, identity_mismatch...)
	repo.mutex.Unlock()
}

func (repo *Repository) GetRemote(name string) *Remote {

	var result *Remote = nil

	repo.mutex.RLock()

	remote, ok := repo.Remotes[name]

	if ok == true {
		result = remote
	}

	repo.mutex.RUnlock()

	return result

}

func (repo *Repository) SnapshotRemotes() map[string]*Remote {

	repo.mutex.RLock()
	defer repo.mutex.RUnlock()

	result := make(map[string]*Remote, len(repo.Remotes))

	for name, remote := range repo.Remotes {
		result[name] = remote
	}

	return result

}

func (repo *Repository) NeedsClone() bool {

	repo.mutex.RLock()
	defer repo.mutex.RUnlock()

	return !repo.Cloned

}

func (repo *Repository) NeedsCommit() bool {

	repo.mutex.RLock()
	defer repo.mutex.RUnlock()

	return repo.HasLocalChanges || repo.StagedChanges || repo.UnstagedChanges || repo.UntrackedChanges

}

func (repo *Repository) IsDetachedHead() bool {

	repo.mutex.RLock()
	defer repo.mutex.RUnlock()

	return repo.IsDetached

}

func (repo *Repository) HasConflict() bool {

	repo.mutex.RLock()
	defer repo.mutex.RUnlock()

	return repo.HasMergeConflict

}

func (repo *Repository) NeedsFix() bool {

	repo.mutex.RLock()
	defer repo.mutex.RUnlock()

	return repo.IsDetached || repo.HasMergeConflict

}

func (repo *Repository) NeedsRemoteRemediation() bool {

	repo.mutex.RLock()
	defer repo.mutex.RUnlock()

	return repo.NeedsRemoteFix

}

func (repo *Repository) NeedsIdentityRemediation() bool {

	repo.mutex.RLock()
	defer repo.mutex.RUnlock()

	return repo.NeedsIdentityFix

}
