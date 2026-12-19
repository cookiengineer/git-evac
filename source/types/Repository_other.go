//go:build !wasm

package types

import gitutil "git-evac/utils/git"
import "errors"
import "os"
import "path/filepath"
import "sort"
import "strings"

func workDirFromGitFolder(folder string) string {
	if strings.HasSuffix(folder, "/.git") {
		return folder[0 : len(folder)-5]
	}
	return folder
}

func (repo *Repository) AddRemote(owner_name string, repo_name string, schema *Remote) bool {

	if schema == nil {
		return false
	}

	remote_name := schema.GetName()
	remote_url := schema.ToURL(owner_name, repo_name)

	if remote_url == "" {
		return false
	}

	repo.mutex.Lock()
	defer repo.mutex.Unlock()

	stat, err0 := os.Stat(repo.Folder)

	if err0 == nil && stat.IsDir() && strings.HasSuffix(repo.Folder, "/.git") {

		_, ok := repo.Remotes[remote_name]

		args := []string{"remote", "add", remote_name, remote_url}

		if ok == true {
			args = []string{"remote", "set-url", remote_name, remote_url}
		}

		_, err1 := gitutil.Run(workDirFromGitFolder(repo.Folder), args...)

		if err1 == nil {
			repo.Remotes[remote_name] = NewRemote(remote_name, remote_url)
			return true
		}

		// If the in-memory map is stale, retry with add.
		if ok == true {
			result, err2 := gitutil.Run(workDirFromGitFolder(repo.Folder), "remote", "add", remote_name, remote_url)
			if err2 == nil {
				repo.Remotes[remote_name] = NewRemote(remote_name, remote_url)
				return true
			}
			_ = result
		}

	} else if os.IsNotExist(err0) {

		repo.Remotes[remote_name] = NewRemote(remote_name, remote_url)
		return true

	}

	return false

}

func (repo *Repository) ApplyIdentity(identity *Identity) error {

	if identity == nil {
		return errors.New("Identity is invalid")
	}

	if identity.IsValid() == false {
		return errors.New("Identity is invalid")
	}

	folder := repo.GetFolder()
	workdir := workDirFromGitFolder(folder)

	stat, err0 := os.Stat(folder)

	if err0 != nil || stat.IsDir() == false || strings.HasSuffix(folder, "/.git") == false {
		return errors.New("Repository is not cloned")
	}

	configs := []struct {
		Key   string
		Value string
	}{
		{"user.name", identity.GetGitUserName()},
		{"user.email", identity.GetGitUserEmail()},
		{"core.sshCommand", identity.GetSSHCommand()},
	}

	// Run all updates first and only mark the repository as using this
	// identity after every command succeeded.
	for _, config := range configs {

		if config.Value == "" {
			result, err := gitutil.Run(workdir, "config", "--local", "--unset-all", config.Key)
			if err != nil && result.ExitCode != 5 && result.ExitCode != 1 {
				return gitutil.Error(result, err, "git config --local --unset-all "+config.Key+" failed")
			}
			continue
		}

		result, err := gitutil.Run(workdir, "config", "--local", config.Key, config.Value)

		if err != nil {
			return gitutil.Error(result, err, "git config --local "+config.Key+" failed")
		}

	}

	repo.SetIdentity(identity.GetName())

	return nil

}

func (repo *Repository) ReadIdentityConfig() LocalIdentityConfig {

	var result LocalIdentityConfig

	folder := repo.GetFolder()

	stat, err := os.Stat(folder)

	if err != nil || !stat.IsDir() || !strings.HasSuffix(folder, "/.git") {
		return result
	}

	workdir := workDirFromGitFolder(folder)

	entries := []struct {
		Key    string
		Target *string
	}{
		{"user.name", &result.Name},
		{"user.email", &result.Email},
		{"core.sshCommand", &result.SSHCommand},
	}

	for _, entry := range entries {
		if out, err := gitutil.Run(workdir, "config", "--local", "--get", entry.Key); err == nil {
			*entry.Target = strings.TrimSpace(out.Stdout)
		}
	}

	return result

}

func (repo *Repository) IsCloned() bool {

	if repo == nil {
		return false
	}

	folder := repo.GetFolder()
	stat, err := os.Stat(folder)
	return err == nil && stat.IsDir() && strings.HasSuffix(folder, "/.git")

}

func (repo *Repository) RemoveRemote(remote_name string) bool {

	repo.mutex.Lock()
	defer repo.mutex.Unlock()

	stat, err0 := os.Stat(repo.Folder)

	if err0 == nil && stat.IsDir() && strings.HasSuffix(repo.Folder, "/.git") {

		_, ok := repo.Remotes[remote_name]

		if ok == true {

			_, err1 := gitutil.Run(workDirFromGitFolder(repo.Folder), "remote", "remove", remote_name)

			if err1 == nil {
				delete(repo.Remotes, remote_name)
				return true
			}

		}

	} else if os.IsNotExist(err0) {

		_, ok := repo.Remotes[remote_name]

		if ok == true {
			delete(repo.Remotes, remote_name)
			return true
		}

	}

	return false

}

func (repo *Repository) Init() bool {

	repo.mutex.Lock()
	defer repo.mutex.Unlock()

	folder := repo.Folder

	if !strings.HasSuffix(folder, "/.git") {
		return false
	}

	parent_folder := workDirFromGitFolder(folder)

	if _, err := os.Stat(parent_folder); err == nil {
		return false
	}

	if err := os.MkdirAll(parent_folder, 0755); err != nil {
		return false
	}

	_, err := gitutil.Run(parent_folder, "init")

	if err == nil {
		return true
	}

	return false

}

func (repo *Repository) Status() bool {

	var result bool

	repo.mutex.Lock()
	defer repo.mutex.Unlock()

	// Reset all derived state so a refresh can never leave stale flags behind.
	repo.Branches = make([]string, 0)
	repo.Remotes = make(map[string]*Remote)
	repo.Cloned = false
	repo.IsDetached = false
	repo.HasMergeConflict = false
	repo.StagedChanges = false
	repo.UnstagedChanges = false
	repo.UntrackedChanges = false
	repo.HasLocalChanges = false
	repo.HasRemoteChanges = false
	repo.Ahead = 0
	repo.Behind = 0
	repo.HasUpstream = false
	repo.CurrentBranch = "master"
	repo.CurrentRemote = "origin"
	repo.NeedsRemoteFix = false
	repo.NeedsIdentityFix = false
	repo.MissingRemotes = make([]string, 0)
	repo.MismatchedRemotes = make([]string, 0)
	repo.ExtraRemotes = make([]string, 0)
	repo.IdentityMismatch = make([]string, 0)

	stat, err0 := os.Stat(repo.Folder)

	if err0 != nil || !stat.IsDir() || !strings.HasSuffix(repo.Folder, "/.git") {
		return false
	}

	workdir := workDirFromGitFolder(repo.Folder)
	repo.Cloned = true

	result = true

	// Parse porcelain v2 status, including branch/ahead/behind metadata.
	status, err_status := gitutil.Run(workdir, "status", "--porcelain=v2", "--branch", "--untracked-files=all")

	if err_status == nil {

		lines := strings.Split(status.Stdout, "\n")

		for _, raw := range lines {

			line := strings.TrimRight(raw, "\r")

			if line == "" {
				continue
			}

			if strings.HasPrefix(line, "# branch.head ") {
				branch := strings.TrimSpace(line[len("# branch.head "):])
				if branch == "(detached)" {
					repo.IsDetached = true
					repo.CurrentBranch = "HEAD"
				} else {
					repo.CurrentBranch = branch
				}
				continue
			}

			if strings.HasPrefix(line, "# branch.upstream ") {
				upstream := strings.TrimSpace(line[len("# branch.upstream "):])
				if upstream != "" {
					repo.HasUpstream = true
					if slash := strings.Index(upstream, "/"); slash > 0 {
						repo.CurrentRemote = upstream[0:slash]
					}
				}
				continue
			}

			if strings.HasPrefix(line, "# branch.ab ") {
				parts := strings.Fields(line[len("# branch.ab "):])
				for _, part := range parts {
					if strings.HasPrefix(part, "+") {
						if ahead, err := parseInt(part[1:]); err == nil {
							repo.Ahead = ahead
						}
					} else if strings.HasPrefix(part, "-") {
						if behind, err := parseInt(part[1:]); err == nil {
							repo.Behind = behind
						}
					}
				}
				continue
			}

			if strings.HasPrefix(line, "# ") {
				continue
			}

			if strings.HasPrefix(line, "u ") {
				repo.HasMergeConflict = true
				continue
			}

			if strings.HasPrefix(line, "? ") {
				repo.UntrackedChanges = true
				continue
			}

			if strings.HasPrefix(line, "! ") {
				continue
			}

			if strings.HasPrefix(line, "1 ") || strings.HasPrefix(line, "2 ") {

				fields := strings.SplitN(line, " ", 4)
				if len(fields) < 3 {
					continue
				}

				xy := fields[1]
				if len(xy) < 2 {
					continue
				}

				if xy[0] != '.' && xy[0] != ' ' {
					repo.StagedChanges = true
				}
				if xy[1] != '.' && xy[1] != ' ' {
					repo.UnstagedChanges = true
				}

			}

		}

	} else {
		result = false
	}

	repo.HasLocalChanges = repo.StagedChanges || repo.UnstagedChanges || repo.UntrackedChanges
	repo.HasRemoteChanges = repo.Behind > 0

	// Branches: local heads and remote branches without symbolic HEAD refs.
	branch_names := make(map[string]bool)

	if out, err := gitutil.Run(workdir, "for-each-ref", "--format=%(refname:short)", "refs/heads"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(out.Stdout), "\n") {
			name := strings.TrimSpace(line)
			if name != "" {
				branch_names[name] = true
			}
		}
	}

	if out, err := gitutil.Run(workdir, "for-each-ref", "--format=%(refname:short)", "refs/remotes"); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(out.Stdout), "\n") {
			name := strings.TrimSpace(line)
			if name == "" || strings.HasSuffix(name, "/HEAD") {
				continue
			}
			if slash := strings.Index(name, "/"); slash >= 0 && slash+1 < len(name) {
				branch_names[name[slash+1:]] = true
			}
		}
	}

	branches := make([]string, 0, len(branch_names))
	for name := range branch_names {
		branches = append(branches, name)
	}
	sort.Strings(branches)
	repo.Branches = branches

	// Remotes: use the configured remote list and fetch URLs.
	if out, err := gitutil.Run(workdir, "remote"); err == nil {
		names := make([]string, 0)
		for _, line := range strings.Split(strings.TrimSpace(out.Stdout), "\n") {
			name := strings.TrimSpace(line)
			if name != "" {
				names = append(names, name)
			}
		}
		sort.Strings(names)
		for _, name := range names {
			if url_out, err := gitutil.Run(workdir, "remote", "get-url", name); err == nil {
				url := strings.TrimSpace(url_out.Stdout)
				if url != "" {
					repo.Remotes[name] = NewRemote(name, url)
				}
			}
		}
	}

	return result

}

func parseInt(value string) (int, error) {
	var result int
	if value == "" {
		return 0, errors.New("empty")
	}
	for i := 0; i < len(value); i++ {
		if value[i] < '0' || value[i] > '9' {
			return 0, errors.New("invalid")
		}
		result = result*10 + int(value[i]-'0')
	}
	return result, nil
}

func (repo *Repository) WorkDir() string {
	return workDirFromGitFolder(repo.GetFolder())
}

func (repo *Repository) ExistsOnDisk() bool {
	stat, err := os.Stat(repo.GetFolder())
	return err == nil && stat.IsDir() && filepath.Base(repo.GetFolder()) == ".git"
}
