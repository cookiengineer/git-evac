# Architecture

## Workflow

Git Evac uses a WebView, which in return does Web Requests via the Fetch API to the local backend,
which in return executes the same actions.

The HTTP server binds to `127.0.0.1` only and enforces localhost-origin checks for mutating
requests. All mutating actions use `POST` or `PATCH`, never `GET`.

An example workflow can look like this:

1. Click on a `Pull` button in the [RepositoriesTable](/app/components/RepositoriesTable.go)
2. Opens a `Dialog` with the [SchedulerTable](/app/components/SchedulerTable.go)
3. Click on `Confirm` in the Dialog calls `SchedulerTable.Start()`
4. The [Scheduler](/app/structs/Scheduler.go) method calls [actions.Pull](/app/actions/Pull.go)
5. The [actions.Pull](/app/actions/Pull.go) method requests `PATCH /api/pull/<owner>/<repository>`
6. The [routes.Pull](/source/server/routes/Pull.go) method calls `actions.Pull()`
7. The [actions.Pull](/source/actions/Pull.go) method executes the necessary git commands and handles potential error cases
8. Action responses contain the updated repository plus any structured `warnings` (e.g. failed
   non-origin fetches or partial push failures). Non-2xx responses contain `{"error": "...", "warnings": [...]}`.

Read-only refresh/status operations never modify Git configuration. Remote and identity changes
are applied explicitly through `FixRemotes` and `FixIdentity` actions, which can be batch-selected
from the Repositories view and confirmed in a dialog.

## CLI Actions

The `git-evac` binary dispatches `serve`, `backup`, and `restore` through the
[cli package](/source/cli). `serve` is the default when no action is given and
moves the server/WebView startup out of `main.go` into
[cli.Serve](/source/cli/Serve.go). `backup` and `restore` run headlessly and call
the same [actions](/source/actions) as the HTTP routes.

Backups are named `<repo>.tar.gz` for clean repositories and
`<repo>@<hostname>.tar.gz` for repositories where `NeedsCommit()` or
`NeedsFix()` is true. Rotation keeps a `.bak` file for each variant. Restore
resolves `<repo>.tar.gz` first and otherwise selects the newest hostname-tagged
archive; batch CLI restore resolves the newest archive per logical repository.

## API Routes and Schemas

Idempotency and Management of State is pretty important to prevent data loss. All methods use the
correct HTTP verbs to reflect their idempotency. Each action on a repository returns an updated
[schemas.Repository](/source/schemas/Repository.go) instance including optional
[types.Warning](/source/types/Warning.go) entries.

### Basic APIs

|  ?  | Verb          | Path                             | Route                                                        | Response                                                |
|:---:|:--------------|:---------------------------------|:-------------------------------------------------------------|:--------------------------------------------------------|
| [x] | `GET`         | `/api/backups`                   | [routes.Backups](/source/server/routes/Backups.go)           | [schemas.Backups](/source/schemas/Backups.go)           |
| [x] | `GET`         | `/api/repositories`              | [routes.Repositories](/source/server/routes/Repositories.go) | [schemas.Repositories](/source/schemas/Repositories.go) |
| [ ] | `GET`         | `/api/diff/<owner>/<repository>` | planned                                                      | -                                                       |
| [x] | `GET`, `POST` | `/api/settings`                  | [routes.Settings](/source/server/routes/Settings.go)         | [schemas.Settings](/source/schemas/Settings.go)         |
| [x] | `GET`         | `/api/warnings`                  | [routes.Warnings](/source/server/routes/Warnings.go)         | [schemas.Warnings](/source/schemas/Warnings.go)         |

### Git Repository APIs

|  ?  | Verb            | Path                                     | Route                                                        | Response                                                 |
|:---:|:----------------|:-----------------------------------------|:-------------------------------------------------------------|:---------------------------------------------------------|
| [x] | `PATCH`, `POST` | `/api/backup/<owner>/<repository>`       | [routes.Backup](/source/server/routes/Backup.go)             | [schemas.Repository](/source/schemas/Repository.go)      |
| [x] | `POST`, `PATCH` | `/api/clone/<owner>/<repository>`        | [routes.Clone](/source/server/routes/Clone.go)               | [schemas.Repository](/source/schemas/Repository.go)      |
| [x] | `POST`, `PATCH` | `/api/commit/<owner>/<repository>`       | [routes.Commit](/source/server/routes/Commit.go)             | [schemas.Repository](/source/schemas/Repository.go)      |
| [x] | `POST`, `PATCH` | `/api/fix/<owner>/<repository>`          | [routes.Terminal](/source/server/routes/Terminal.go)         | [schemas.Repository](/source/schemas/Repository.go)      |
| [x] | `PATCH`, `POST` | `/api/fixremotes/<owner>/<repository>`   | [routes.FixRemotes](/source/server/routes/FixRemotes.go)     | [schemas.Repository](/source/schemas/Repository.go)      |
| [x] | `PATCH`, `POST` | `/api/fixidentity/<owner>/<repository>`  | [routes.FixIdentity](/source/server/routes/FixIdentity.go)   | [schemas.Repository](/source/schemas/Repository.go)      |
| [x] | `PATCH`, `POST` | `/api/pull/<owner>/<repository>`         | [routes.Pull](/source/server/routes/Pull.go)                 | [schemas.Repository](/source/schemas/Repository.go)      |
| [x] | `PATCH`, `POST` | `/api/push/<owner>/<repository>`         | [routes.Push](/source/server/routes/Push.go)                 | [schemas.Repository](/source/schemas/Repository.go)      |
| [x] | `PATCH`, `POST` | `/api/restore/<owner>/<repository>`      | [routes.Restore](/source/server/routes/Restore.go)           | [schemas.Repository](/source/schemas/Repository.go)      |
| [x] | `GET`           | `/api/status/<owner>/<repository>`       | [routes.Status](/source/server/routes/Status.go)             | [schemas.Repository](/source/schemas/Repository.go)      |
| [x] | `POST`, `PATCH` | `/api/terminal/<owner>/<repository>`     | [routes.Terminal](/source/server/routes/Terminal.go)         | [schemas.Repository](/source/schemas/Repository.go)      |

`Commit` and `Fix` open a terminal at the repository folder so the user can commit or resolve
conflicts manually. Both are implemented through the shared terminal action.
