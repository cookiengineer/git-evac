package structs

import "git-evac/types"
import services_forgejo "git-evac/services/forgejo"
import services_github "git-evac/services/github"
import services_gitlab "git-evac/services/gitlab"
import services_gitea "git-evac/services/gitea"
import services_gogs "git-evac/services/gogs"
import utils_strings "git-evac/utils/strings"
import "os"
import "sort"

func (profile *Profile) RefreshLocalRepositories() {

	folder := profile.Settings.GetFolder()

	settings_owners := profile.Settings.GetOwners()

	stat, err := os.Stat(folder)

	if err == nil && stat.IsDir() {

		profile.Console.Group("Refresh Local Repositories")

		info_owners, err_owners := os.ReadDir(folder)

		if err_owners == nil {

			owners_on_disk := make(map[string]bool)
			repositories_on_disk := make(map[string]bool)

			for _, info_owner := range info_owners {

				if info_owner.IsDir() == true {

					owner_name := info_owner.Name()

					owners_on_disk[owner_name] = true

					if profile.HasRepositoryOwner(owner_name) == false {
						profile.AddRepositoryOwner(owner_name, folder+"/"+owner_name)
					}

					info_repositories, err_repositories := os.ReadDir(folder + "/" + owner_name)

					if err_repositories == nil {

						for _, info_repository := range info_repositories {

							if info_repository.IsDir() == true {

								stat, err := os.Stat(folder + "/" + owner_name + "/" + info_repository.Name() + "/.git")

								if err == nil && stat.IsDir() == true {

									repository_name := info_repository.Name()

									repositories_on_disk[owner_name+"/"+repository_name] = true

									if profile.HasRepository(owner_name, repository_name) == false {

										profile.Console.Log("> Add " + owner_name + "/" + repository_name)
										owner := profile.GetRepositoryOwner(owner_name)

										if owner != nil {
											owner.AddRepository(repository_name)
										}

									} else {
										if repo := profile.GetRepository(owner_name, repository_name); repo != nil {
											repo.SetService(false)
										}
									}

								}

							}

						}

					}

				}

			}

			for owner_name, owner := range profile.SnapshotRepositories() {

				if owners_on_disk[owner_name] == false {

					_, configured := settings_owners[owner_name]

					if !configured {
						if profile.RemoveRepositoryOwner(owner_name) == true {
							profile.Console.Log("> Remove " + owner_name)
						}
					}

				} else {

					for repository_name, repository := range owner.SnapshotRepositories() {

						if repositories_on_disk[owner_name+"/"+repository_name] == false {

							if repository.IsServiceRepository() {
								continue
							}

							if owner.RemoveRepository(repository_name) == true {
								profile.Console.Log("> Remove " + owner_name + "/" + repository_name)
							}

						}

					}

				}

			}

		}

		profile.Console.GroupEnd("Refresh Local Repositories")

	} else {
		profile.Console.Warn("No Repositories in Folder \"" + folder + "\"")
	}

	// Ensure configured owners exist even before their folder has been created
	// on disk. This allows discovering/cloning repositories for new owners.
	for owner_name := range settings_owners {
		if profile.HasRepositoryOwner(owner_name) == false {
			profile.AddRepositoryOwner(owner_name, folder+"/"+owner_name)
		}
	}

}

func (profile *Profile) RefreshServiceRepositories() {

	folder := profile.Settings.GetFolder()

	settings_owners := profile.Settings.GetOwners()
	owner_names := make([]string, 0, len(settings_owners))

	for owner_name := range settings_owners {
		owner_names = append(owner_names, owner_name)
	}
	sort.Strings(owner_names)

	profile.Console.Group("Refresh Service Repositories")

	for _, owner_name := range owner_names {

		settings_owner := settings_owners[owner_name]

		if settings_owner == nil {
			continue
		}

		services_snapshot := settings_owner.SnapshotServices()
		service_names := make([]string, 0, len(services_snapshot))

		for name := range services_snapshot {
			service_names = append(service_names, name)
		}
		sort.Strings(service_names)

		for _, service_name := range service_names {

			service := services_snapshot[service_name]

			if service == nil || !service.IsValid() {
				continue
			}

			remote_repositories := make([]*types.Repository, 0)

			switch service.GetType() {
			case "forgejo":
				remote_repositories = services_forgejo.FetchRepositories(service.GetURL(), owner_name, service.GetToken(), folder+"/"+owner_name)
			case "github":
				remote_repositories = services_github.FetchRepositories(service.GetURL(), owner_name, service.GetToken(), folder+"/"+owner_name)
			case "gitlab":
				remote_repositories = services_gitlab.FetchRepositories(service.GetURL(), owner_name, service.GetToken(), folder+"/"+owner_name)
			case "gitea":
				remote_repositories = services_gitea.FetchRepositories(service.GetURL(), owner_name, service.GetToken(), folder+"/"+owner_name)
			case "gogs":
				remote_repositories = services_gogs.FetchRepositories(service.GetURL(), owner_name, service.GetToken(), folder+"/"+owner_name)
			}

			for _, repository := range remote_repositories {

				if repository == nil {
					continue
				}

				repository_name := repository.GetName()

				if !utils_strings.IsName(repository_name) {
					continue
				}

				if profile.HasRepository(owner_name, repository_name) == false {

					profile.Console.Log("> Init " + owner_name + "/" + repository_name)

					owner := profile.GetRepositoryOwner(owner_name)

					if owner != nil {

						owner.AddRepository(repository_name)

						repo := owner.GetRepository(repository_name)

						if repo != nil {

							repo.SetService(true)

							effective := settings_owner.Effective(repository_name)

							if effective != nil {

								remote_names := make([]string, 0)
								effective_remotes := effective.SnapshotRemotes()
								for name := range effective_remotes {
									remote_names = append(remote_names, name)
								}
								sort.Strings(remote_names)

								for _, name := range remote_names {
									remote := effective_remotes[name]
									if remote != nil {
										repo.AddRemote(owner_name, repository_name, remote)
									}
								}

							}

						}

					}

				}

			}

		}

	}

	profile.Console.GroupEnd("Refresh Service Repositories")

}

// UpdateRepositorySettingsStatus computes the remote/identity drift flags for a
// repository without mutating its Git configuration.
func (profile *Profile) UpdateRepositorySettingsStatus(settings_owner *SettingsOwner, owner_name string, repository_name string, repository *types.Repository) {

	if repository == nil {
		return
	}

	if settings_owner == nil || !repository.IsCloned() {
		repository.SetSettingsStatus(false, false, []string{}, []string{}, []string{}, []string{})
		return
	}

	effective := settings_owner.Effective(repository_name)

	if effective == nil {
		return
	}

	missing := make([]string, 0)
	mismatched := make([]string, 0)
	extra := make([]string, 0)

	effective_remotes := effective.SnapshotRemotes()
	effective_names := make([]string, 0, len(effective_remotes))

	for name := range effective_remotes {
		effective_names = append(effective_names, name)
	}
	sort.Strings(effective_names)

	for _, name := range effective_names {

		remote := effective_remotes[name]
		if remote == nil {
			continue
		}

		expected_url := remote.ToURL(owner_name, repository_name)
		if expected_url == "" {
			mismatched = append(mismatched, name)
			continue
		}

		actual := repository.GetRemote(name)

		if actual == nil {
			missing = append(missing, name)
		} else if actual.GetURL() != expected_url {
			mismatched = append(mismatched, name)
		}

	}

	// Explicit pin removals: owner-level remotes that are absent from the
	// effective map but still exist on the repository.
	owner_remotes := settings_owner.SnapshotRemotes()
	owner_remote_names := make([]string, 0, len(owner_remotes))

	for name := range owner_remotes {
		owner_remote_names = append(owner_remote_names, name)
	}
	sort.Strings(owner_remote_names)

	for _, name := range owner_remote_names {
		if _, ok := effective_remotes[name]; ok {
			continue
		}
		if repository.GetRemote(name) != nil {
			extra = append(extra, name)
		}
	}

	needs_remote_fix := len(missing) > 0 || len(mismatched) > 0 || len(extra) > 0

	identity_mismatch := make([]string, 0)
	identity := settings_owner.EffectiveIdentity(repository_name)

	if identity != nil {

		actual := repository.ReadIdentityConfig()

		if actual.Name != identity.GetGitUserName() {
			identity_mismatch = append(identity_mismatch, "user.name")
		}
		if actual.Email != identity.GetGitUserEmail() {
			identity_mismatch = append(identity_mismatch, "user.email")
		}
		if actual.SSHCommand != identity.GetSSHCommand() {
			identity_mismatch = append(identity_mismatch, "core.sshCommand")
		}

		repository.SetIdentity(identity.GetName())

	} else {
		repository.SetIdentity("")
	}

	repository.SetSettingsStatus(needs_remote_fix, len(identity_mismatch) > 0, missing, mismatched, extra, identity_mismatch)

}

func (profile *Profile) AddRepositoryOwner(owner_name string, owner_folder string) bool {

	var result bool

	profile.mutex.Lock()

	_, ok := profile.Repositories[owner_name]

	if ok == false {

		profile.Repositories[owner_name] = NewRepositoryOwner(owner_name, owner_folder)
		result = true

	}

	profile.mutex.Unlock()

	return result

}

func (profile *Profile) RemoveRepositoryOwner(owner_name string) bool {

	var result bool

	if owner_name != "" {

		profile.mutex.Lock()

		_, ok := profile.Repositories[owner_name]

		if ok == true {
			delete(profile.Repositories, owner_name)
			result = true
		}

		profile.mutex.Unlock()

	}

	return result

}

func (profile *Profile) GetRepositoryOwner(owner_name string) *RepositoryOwner {

	var result *RepositoryOwner = nil

	profile.mutex.RLock()

	owner, ok := profile.Repositories[owner_name]

	if ok == true {
		result = owner
	}

	profile.mutex.RUnlock()

	return result

}

func (profile *Profile) GetRepository(owner_name string, repo_name string) *types.Repository {

	var result *types.Repository = nil

	owner := profile.GetRepositoryOwner(owner_name)

	if owner != nil {
		result = owner.GetRepository(repo_name)
	}

	return result

}

func (profile *Profile) RemoveRepository(owner_name string, repo_name string) bool {

	var result bool

	owner := profile.GetRepositoryOwner(owner_name)

	if owner != nil {
		result = owner.RemoveRepository(repo_name)
	}

	return result

}

func (profile *Profile) HasRepositoryOwner(owner_name string) bool {

	var result bool

	profile.mutex.RLock()

	_, ok := profile.Repositories[owner_name]

	if ok == true {
		result = true
	}

	profile.mutex.RUnlock()

	return result

}

func (profile *Profile) HasRepository(owner_name string, repo_name string) bool {

	var result bool

	owner := profile.GetRepositoryOwner(owner_name)

	if owner != nil {
		result = owner.HasRepository(repo_name)
	}

	return result

}
