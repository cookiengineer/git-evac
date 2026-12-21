
# git-evac

Git EVAC (`/ɡɪt ˈɛvæk/`) is my experimental repository management tool. Its purpose is to fix,
pull, push, and manage all local repositories as automated as possible, without having to intervene
actively.

But, as git isn't failsafe, the restrictions fit my workflow. If you have a different workflow,
you have to either use my strictly triangular workflow with feature branches or look for a different
tool.


## Screenshot

![Screenshot](./assets/screenshot.jpg)


## Opinions

- Least common denominator action precedes. [1]
- No rebases that lose reference to `master` branch.
- No shallow clones, use your gogs or gitea instance for that.
- Owners (users or organizations) can be hosted on multiple remotes. [2]
- All remotes and services must use the same repository names.
- All remotes must use the same branch names.
- `origin` remote must be the source of truth for merge conflicts. [3]
- Folder structure is `~/Software/{{owner}}/{{repo}}/.git`.
- Backup structure is `~/Backup/{{owner}}/{{repo}}.tar.gz` for clean repositories
  and `~/Backup/{{owner}}/{{repo}}@{{hostname}}.tar.gz` for repositories with local
  changes or a fix state.

[1] If one of the selected repositories requires a fix for a detached HEAD because
of a merge conflict, you have to do that action first. If you have an uncommited
change, you have to commit first. Only clean work trees can be pushed and pulled
to/from remotes.

[2] Remote name conventions are `origin`, `github`, `gitlab`, `gogs`, or `gitea`.
The services API endpoints are stored per-owner in the settings and need need
to be identically named as their equivalent remote name.

[3] If there is no `origin` remote, you have to fix that.


## Actions

This tool is very opinionated and enforces a triangular workflow, where work on downstream forks has
to be done in either feature-specific branches or on the master branch directly. Git Evac assumes that
local repositories are always in a clean state before `push` and `pull` actions, meaning that no
uncommited changes to the work tree are allowed.

All actions are batchable, meaning that they can be applied to multiple selected repositories in a
queued manner once confirmed in a preceding overview dialog.

- The [Clone](/source/actions/Clone.go) action precedes all other actions. It
  is displayed when the repository was discovered online on `github`, `gitlab`,
  `gitea` or `gogs` services, and wasn't cloned locally (yet).

- The [Fix](/source/actions/Fix.go) action is displayed for a `merge conflict`
  or `detached HEAD`. It opens a terminal at the repository folder so you can
  resolve the state yourself.

- The [Commit](/source/actions/Commit.go) action is displayed when local
  changes exist. It opens a terminal at the repository folder so you can commit
  yourself.

- The [Pull](/source/actions/Pull.go) action fetches all remotes and merges
  `origin/<branch>` when the branch is clean and behind. Non-origin fetch
  failures are reported as warnings in the app; failing merges are errors.

- The [Push](/source/actions/Push.go) action pushes the current branch to all
  remotes in sorted order. If only some remotes fail, the app shows why each
  failed remote rejected the push.

- The [Backup](/source/actions/Backup.go) action atomically creates
  `~/Backup/{{owner}}/{{repo}}.tar.gz` for clean repositories, or
  `~/Backup/{{owner}}/{{repo}}@{{hostname}}.tar.gz` when the repository has local
  changes or needs a fix (detached HEAD or merge conflict). The previous archive
  of the same name is rotated to `.tar.gz.bak` so the latest backup and the
  second-to-last backup are kept. Clean and hostname-tagged archives rotate
  independently.

- The [Restore](/source/actions/Restore.go) action imports a repository from a backup folder's compressed
  file into the `~/Software/<organization or user>/<repository>` repository. It prefers
  `<repository>.tar.gz` and falls back to the newest `<repository>@<hostname>.tar.gz`
  archive. If that repository already exists, it is renamed to `<repository>.bak`
  (or a timestamped `.bak-*` folder if `.bak` already exists) to prevent loss of
  changes. Archives are validated before extraction and failures leave the live repository untouched.


## Services

These are the supported API endpoints which are used to get an overview of
available and hosted remote repositories:

- [x] Codeberg / Forgejo API v1 support (use `https://codeberg.org` or `https://forgejo.example.com`)
- [x] Gitea API v1 support (use `https://gitea.example.com`)
- [x] GitHub API support (use `https://api.github.com` or `https://github.example.com`)
- [x] GitLab API v4 support (use `https://gitlab.com` or `https://gitlab.example.com`)
- [x] Gogs API v1 support (use `https://gogs.example.com`)


## Settings

Settings are stored per owner (organization or username) and are applied explicitly to
local repositories below `~/Software/{{owner}}/{{repo}}` using the `FixRemotes` and
`FixIdentity` actions (available as batch actions in the Repositories view). The settings file
is read from and written atomically to the `--config` path (default
`~/.config/git-evac/git-evac.json`). If an existing config is invalid, it is backed up inside the
same directory, defaults are started, and a warning is shown in the app.

- `Remotes` are URL templates that use the `{{owner}}` and `{{repo}}` placeholders, for example
  `ssh://git@github.com/{{owner}}/{{repo}}.git`. The `FixRemotes` action opens a dialog showing
  the rendered remotes for the repository and, on confirmation, adds missing remotes and updates
  existing remote URLs to the rendered templates. Unrelated remotes are left untouched and
  identities are not modified.
- `Identities` store the SSH key, Git user name and Git user e-mail. The `identity` property of an
  owner selects the default identity for all its repositories.
- `Services` are the API endpoints (and tokens) used to discover hosted repositories.

The separate Pin action has been replaced by the Fix Remotes dialog. Legacy per-repository
override entries in old config files are still readable, but Fix Remotes uses the owner-level
remote definitions as the source of truth.


## Work-in-Progress

Currently, this tool is highly experimental. There's a separate [TODO.md](/docs/TODO.md)
document that structures my cluttered ideas for this project.

As Go doesn't have a reasonable UI framework, I created the [Gooey Framework](https://github.com/cookiengineer/gooey)
so that I can write all App related code in Go, too.

- The [ARCHITECTURE.md](/docs/ARCHITECTURE.md) documents the structure of the App and its locally exposed Web APIs.
- The [TODO.md](/docs/TODO.md) documents what is planned as features and not implemented yet.


## Command Line

The `git-evac` binary supports explicit actions. Running it without arguments still
starts the server and WebView (`serve`).

```bash
# Start the local server and WebView
./build/linux/git-evac_linux_amd64 serve

# Back up every repository of one or more owner folders
./build/linux/git-evac_linux_amd64 backup ~/Software/cookiengineer
./build/linux/git-evac_linux_amd64 backup ~/Software/cookiengineer ~/Software/example

# Restore every repository from an owner backup folder
./build/linux/git-evac_linux_amd64 restore ~/Backup/cookiengineer

# Restore one specific archive (clean or hostname-tagged)
./build/linux/git-evac_linux_amd64 restore ~/Backup/cookiengineer/gotranscribe@hydraone.tar.gz
```

`--config=<file>` is accepted before or after the action and defaults to
`~/.config/git-evac/git-evac.json`. Owner arguments may be paths or bare owner
names below the configured `Software` folder. For batch restore, if both a clean
and hostname-tagged archive exist for a repository, the newest archive by
modification time is restored. `backup` and `restore` run headlessly, continue
after per-repository failures, and exit non-zero if any repository failed.


## Building

Build the [git-evac](/source/cmds/git-evac) command for production usage, it will use the embedded
[public.FS](/source/public/FS.go).

```bash
# Install go compiler/language
sudo pacman -S go;

# look ma, no sudo!
bash build.sh;

# starts a local server and opens a webview window
./build/linux/git-evac_linux_amd64;
```


## Development Workflow (with Hot Reload)

Run the [git-evac-debug](/source/cmds/git-evac-debug) command for development purposes, it uses the
local filesystem and doesn't use the embedded [public.FS](/source/public/FS.go). It automatically
rebuilds the `wasm_exec.js` and `main.wasm` files in the [public](/source/public) folder on the fly
(also known as hot reload).

```bash
cd ./source;

# starts a local development server on http://localhost:3000
go run cmds/git-evac-debug/main.go;
```

You can leave the development server running, and just reload/refresh the page to regenerate
the new WebASM binary automatically. Build errors will be shown in the console.

- Make sure the Browser Cache is disabled in the `Dev Tools > Network` tab.
- For detailed errors, try to rebuild the `main.wasm` with the [build.sh](/build.sh) script.


## License

This project is licensed under the [GNU AGPL 3.0](./AGPL-3.0.md) license.


## Sponsorship

If you like the work that I do and want me to continue working on things
like this; it would be awesome if you would sponsor this project:

https://github.com/sponsors/cookiengineer



## Testing

The sandboxed end-to-end suite lives in [`e2e-tests/`](./e2e-tests). It creates temporary
profiles, folders and Git repositories strictly below `/tmp/git-evac-e2e-*`, overrides the
`Backup` and `Software` paths per test, and never touches the real `~/Backup` or `~/Software`:

```bash
cd source && go test ./...
cd ../e2e-tests && go test ./...
```

The suite also includes a headless Chromium browser smoke test for the Fix Remotes dialog. It builds
the WASM app into a temporary folder, starts Chromium with Chrome DevTools Protocol and a
temporary profile directory under `/tmp/git-evac-chromium-*`, and verifies the Fix Remotes workflow
without blocking the WASM event loop. Set `CHROME_BIN` to override the Chromium executable
path; the test is skipped if `chromium` or `node` is unavailable.
