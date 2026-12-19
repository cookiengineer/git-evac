//go:build wasm

package controllers

import "github.com/cookiengineer/gooey/bindings/location"
import "github.com/cookiengineer/gooey/components"
import "github.com/cookiengineer/gooey/components/app"
import "github.com/cookiengineer/gooey/components/interfaces"
import ui_components "github.com/cookiengineer/gooey/components/ui"
import "git-evac/schemas"
import "git-evac/types"
import app_actions "git-evac-app/actions"
import app_components "git-evac-app/components"
import app_views "git-evac-app/views"
import "strconv"
import "strings"

type Repositories struct {
	Main                *app.Main                        `json:"main"`
	Schema              *schemas.Repositories            `json:"schema"`
	View                *app_views.Repositories          `json:"view"`
	FixRemotes          *app_components.FixRemotesDialog `json:"-"`
	FixRemotesOwner     string                           `json:"-"`
	FixRemotesRepo      string                           `json:"-"`
	FixRemotesBusy      bool                             `json:"-"`
	FixRemotesRequestID uint64                           `json:"-"`
}

func NewRepositories(main *app.Main, view interfaces.View) *Repositories {

	var controller Repositories

	controller.Main = main
	controller.View = view.(*app_views.Repositories)

	return &controller

}

func (controller *Repositories) Enter() bool {

	table, ok1 := components.UnwrapComponent[*app_components.RepositoriesTable](controller.View.Query("section > table[data-name=\"repositories\"]"))

	if controller.Main.Dialog != nil && controller.Main.Footer != nil && table != nil && ok1 == true {

		controller.Main.Dialog.Component.AddEventListener("action", components.ToEventListener(func(event string, attributes map[string]any) {

			if event == "action" {

				action, ok := attributes["action"].(string)

				if ok == true {

					if controller.FixRemotes != nil {

						if action == "confirm" {
							controller.confirmFixRemotes()
						} else if action == "cancel" || action == "close" {
							controller.cancelFixRemotes()
						}

					} else if action == "confirm" {

						scheduler_table, ok2 := components.UnwrapComponent[*app_components.SchedulerTable](controller.Main.Dialog.Query("dialog > table[data-name=\"scheduler\"]"))

						if ok2 == true {

							go func() {

								cancel_button := controller.Main.Dialog.Query("dialog > footer > button[data-action=\"cancel\"]")
								confirm_button := controller.Main.Dialog.Query("dialog > footer > button[data-action=\"confirm\"]")

								if confirm_button != nil {
									confirm_button.Disable()
								}

								scheduler_table.Start()
								scheduler_table.Wait()

								if cancel_button != nil {
									cancel_button.Disable()
								}

							}()

						}

					} else if action == "cancel" {

						scheduler_table, ok2 := components.UnwrapComponent[*app_components.SchedulerTable](controller.Main.Dialog.Query("dialog > table[data-name=\"scheduler\"]"))

						if ok2 == true {

							go func() {
								scheduler_table.Stop()
								scheduler_table.Reset()
							}()

						}

						controller.Main.Dialog.Disable()
						controller.Main.Dialog.Hide()

					}

				}

			}

		}, false))

		controller.Main.Footer.Component.AddEventListener("action", components.ToEventListener(func(event string, attributes map[string]any) {

			if event == "action" {

				action, ok := attributes["action"].(string)

				if ok == true {

					if action == "fixremotes" {
						controller.showDialog(table.SelectedNeedingRemoteFix())
						return
					}
					if action == "fixidentity" {
						controller.showDialog(table.SelectedNeedingIdentityFix())
						return
					}

					selected := table.Selected()

					if len(selected) > 0 {

						filtered := make(map[string]string)

						for repository, available_action := range selected {

							if action == "clone" && available_action == "clone" {
								filtered[repository] = "clone"
							} else if action == "fix" && available_action == "fix" {
								filtered[repository] = "fix"
							} else if action == "commit" && available_action == "commit" {
								filtered[repository] = "commit"
							} else if action == "pull" && available_action == "pull-or-push" {
								filtered[repository] = "pull"
							} else if action == "push" && available_action == "pull-or-push" {
								filtered[repository] = "push"
							}

						}

						controller.showDialog(filtered)

					}

				}

			}

		}, false))

		table.Component.AddEventListener("action", components.ToEventListener(func(event string, attributes map[string]any) {

			if event == "action" {

				filtered := make(map[string]string)

				for repository, raw_action := range attributes {

					action, ok := raw_action.(string)

					if ok == true {

						if action == "fixremotes" {

							parts := strings.SplitN(repository, "/", 2)

							if len(parts) == 2 {
								controller.showFixRemotes(parts[0], parts[1])
							}

							return

						}

						filtered[repository] = action

					}

				}

				if len(filtered) == 1 {
					controller.showDialog(filtered)
				}

			}

		}, false))

		table.Component.AddEventListener("select", components.ToEventListener(func(event string, attributes map[string]any) {

			if event == "select" {

				actions_clone := make([]string, 0)
				actions_fix := make([]string, 0)
				actions_commit := make([]string, 0)
				actions_pull := make([]string, 0)
				actions_push := make([]string, 0)
				actions_fixremotes := make([]string, 0)
				actions_fixidentity := make([]string, 0)

				for repository, raw_action := range attributes {

					action, ok := raw_action.(string)

					if ok == true {

						if action == "clone" {
							actions_clone = append(actions_clone, repository)
						} else if action == "fix" {
							actions_fix = append(actions_fix, repository)
						} else if action == "commit" {
							actions_commit = append(actions_commit, repository)
						} else if action == "pull-or-push" {
							actions_pull = append(actions_pull, repository)
							actions_push = append(actions_push, repository)
						} else if action == "pull" {
							actions_pull = append(actions_pull, repository)
						} else if action == "push" {
							actions_push = append(actions_push, repository)
						}

					}

				}

				remote_map := table.SelectedNeedingRemoteFix()
				for repository := range remote_map {
					actions_fixremotes = append(actions_fixremotes, repository)
				}
				identity_map := table.SelectedNeedingIdentityFix()
				for repository := range identity_map {
					actions_fixidentity = append(actions_fixidentity, repository)
				}

				length_all := 0

				for _, owner := range controller.Schema.Owners {
					length_all += len(owner.Repositories)
				}

				label, ok0 := components.UnwrapComponent[*ui_components.Label](controller.Main.Footer.Query("footer > label"))

				if ok0 == true {
					label.SetLabel("Selected " + strconv.Itoa(len(attributes)) + " of " + strconv.Itoa(length_all) + " Repositories")
				}

				buttons_clone, ok1 := components.UnwrapComponent[*ui_components.Button](controller.Main.Footer.Query("footer > button[data-action=\"clone\"]"))
				buttons_fix, ok2 := components.UnwrapComponent[*ui_components.Button](controller.Main.Footer.Query("footer > button[data-action=\"fix\"]"))
				buttons_commit, ok3 := components.UnwrapComponent[*ui_components.Button](controller.Main.Footer.Query("footer > button[data-action=\"commit\"]"))
				buttons_pull, ok4 := components.UnwrapComponent[*ui_components.Button](controller.Main.Footer.Query("footer > button[data-action=\"pull\"]"))
				buttons_push, ok5 := components.UnwrapComponent[*ui_components.Button](controller.Main.Footer.Query("footer > button[data-action=\"push\"]"))

				if ok1 == true {

					buttons_clone.SetLabel("Clone " + strconv.Itoa(len(actions_clone)))

					if len(actions_clone) > 0 {
						buttons_clone.Enable()
					} else {
						buttons_clone.Disable()
					}

				}

				if ok2 == true {

					buttons_fix.SetLabel("Fix " + strconv.Itoa(len(actions_fix)))

					if len(actions_fix) > 0 {
						buttons_fix.Enable()
					} else {
						buttons_fix.Disable()
					}

				}

				if ok3 == true {

					buttons_commit.SetLabel("Commit " + strconv.Itoa(len(actions_commit)))

					if len(actions_commit) > 0 {
						buttons_commit.Enable()
					} else {
						buttons_commit.Disable()
					}

				}

				if ok4 == true {

					buttons_pull.SetLabel("Pull " + strconv.Itoa(len(actions_pull)))

					if len(actions_pull) > 0 {
						buttons_pull.Enable()
					} else {
						buttons_pull.Disable()
					}

				}

				if ok5 == true {

					buttons_push.SetLabel("Push " + strconv.Itoa(len(actions_push)))

					if len(actions_push) > 0 {
						buttons_push.Enable()
					} else {
						buttons_push.Disable()
					}

				}

				buttons_fixremotes, ok6 := components.UnwrapComponent[*ui_components.Button](controller.Main.Footer.Query("footer > button[data-action=\"fixremotes\"]"))
				buttons_fixidentity, ok7 := components.UnwrapComponent[*ui_components.Button](controller.Main.Footer.Query("footer > button[data-action=\"fixidentity\"]"))

				if ok6 == true {
					buttons_fixremotes.SetLabel("Fix Remotes " + strconv.Itoa(len(actions_fixremotes)))
					if len(actions_fixremotes) > 0 {
						buttons_fixremotes.Enable()
					} else {
						buttons_fixremotes.Disable()
					}
				}

				if ok7 == true {
					buttons_fixidentity.SetLabel("Fix Identity " + strconv.Itoa(len(actions_fixidentity)))
					if len(actions_fixidentity) > 0 {
						buttons_fixidentity.Enable()
					} else {
						buttons_fixidentity.Disable()
					}
				}

			}

		}, false))

	}

	if controller.Main.Header != nil {

		controller.Main.Header.Component.AddEventListener("action", components.ToEventListener(func(event string, attributes map[string]any) {

			if event == "action" {

				action, ok := attributes["action"].(string)

				if ok == true {

					if action == "refresh" {
						location.GetLocation().Reload()
					}

				}

			}

		}, false))

	}

	go controller.Update()

	return true

}

func (controller *Repositories) Leave() bool {

	if controller.Main.Header != nil {
		controller.Main.Header.Component.RemoveEventListener("action", nil)
	}

	if controller.Main.Dialog != nil {
		controller.Main.Dialog.Component.RemoveEventListener("action", nil)
	}

	if controller.Main.Footer != nil {
		controller.Main.Footer.Component.RemoveEventListener("action", nil)
	}

	table, ok1 := components.UnwrapComponent[*app_components.RepositoriesTable](controller.View.Query("section > table[data-name=\"repositories\"]"))

	if table != nil && ok1 == true {
		table.Component.RemoveEventListener("action", nil)
		table.Component.RemoveEventListener("select", nil)
	}

	return true

}

func (controller *Repositories) Name() string {
	return "repositories"
}

func (controller *Repositories) Update() {

	if controller.Main != nil {

		schema, err := app_actions.Repositories()

		if err == nil {

			controller.Schema = schema
			controller.Main.Storage.Write("repositories", schema)
			refreshWarnings(controller.View)

			table, ok1 := components.UnwrapComponent[*app_components.RepositoriesTable](controller.View.Query("section > table[data-name=\"repositories\"]"))

			if ok1 == true && len(controller.Schema.Owners) > 0 {

				table.Reset()
				table.SetSchema(controller.Schema)

			}

			if controller.Main.Footer != nil {

				length := 0

				for _, owner := range controller.Schema.Owners {
					length += len(owner.Repositories)
				}

				label, ok0 := components.UnwrapComponent[*ui_components.Label](controller.Main.Footer.Query("footer > label"))

				if ok0 == true {
					label.SetLabel("Selected 0 of " + strconv.Itoa(length) + " Repositories")
				}

				buttons_clone, ok1 := components.UnwrapComponent[*ui_components.Button](controller.Main.Footer.Query("footer > button[data-action=\"clone\"]"))
				buttons_fix, ok2 := components.UnwrapComponent[*ui_components.Button](controller.Main.Footer.Query("footer > button[data-action=\"fix\"]"))
				buttons_commit, ok3 := components.UnwrapComponent[*ui_components.Button](controller.Main.Footer.Query("footer > button[data-action=\"commit\"]"))
				buttons_pull, ok4 := components.UnwrapComponent[*ui_components.Button](controller.Main.Footer.Query("footer > button[data-action=\"pull\"]"))
				buttons_push, ok5 := components.UnwrapComponent[*ui_components.Button](controller.Main.Footer.Query("footer > button[data-action=\"push\"]"))

				if ok1 == true {
					buttons_clone.SetLabel("Clone 0")
					buttons_clone.Disable()
				}

				if ok2 == true {
					buttons_fix.SetLabel("Fix 0")
					buttons_fix.Disable()
				}

				if ok3 == true {
					buttons_commit.SetLabel("Commit 0")
					buttons_commit.Disable()
				}

				if ok4 == true {
					buttons_pull.SetLabel("Pull 0")
					buttons_pull.Disable()
				}

				if ok5 == true {
					buttons_push.SetLabel("Push 0")
					buttons_push.Disable()
				}

				if buttons_fixremotes, ok6 := components.UnwrapComponent[*ui_components.Button](controller.Main.Footer.Query("footer > button[data-action=\"fixremotes\"]")); ok6 == true {
					buttons_fixremotes.SetLabel("Fix Remotes 0")
					buttons_fixremotes.Disable()
				}
				if buttons_fixidentity, ok7 := components.UnwrapComponent[*ui_components.Button](controller.Main.Footer.Query("footer > button[data-action=\"fixidentity\"]")); ok7 == true {
					buttons_fixidentity.SetLabel("Fix Identity 0")
					buttons_fixidentity.Disable()
				}

			}

		}

		controller.Render()

	}

}

func (controller *Repositories) Render() {
	controller.View.Render()
}

func (controller *Repositories) showDialog(selected map[string]string) {

	if controller.Main.Dialog != nil {

		dialog := controller.Main.Dialog
		actions_clone := make(map[string]string)
		actions_fix := make(map[string]string)
		actions_commit := make(map[string]string)
		actions_pull := make(map[string]string)
		actions_push := make(map[string]string)
		actions_fixremotes := make(map[string]string)
		actions_fixidentity := make(map[string]string)

		for repository, action := range selected {

			if action == "clone" {
				actions_clone[repository] = "clone"
			} else if action == "fix" {
				actions_fix[repository] = "fix"
			} else if action == "commit" {
				actions_commit[repository] = "commit"
			} else if action == "pull" {
				actions_pull[repository] = "pull"
			} else if action == "push" {
				actions_push[repository] = "push"
			} else if action == "fixremotes" {
				actions_fixremotes[repository] = "fixremotes"
			} else if action == "fixidentity" {
				actions_fixidentity[repository] = "fixidentity"
			}

		}

		if len(actions_clone) > 0 {

			table := app_components.NewSchedulerTable("scheduler", actions_clone)

			dialog.SetTitle("Clone " + strconv.Itoa(len(actions_clone)) + " Repositories")
			dialog.SetContent(interfaces.Component(&table))

			dialog.Enable()
			dialog.Show()

		} else if len(actions_fix) > 0 {

			table := app_components.NewSchedulerTable("scheduler", actions_fix)

			dialog.SetTitle("Fix " + strconv.Itoa(len(actions_fix)) + " Repositories")
			dialog.SetContent(interfaces.Component(&table))

			dialog.Enable()
			dialog.Show()

		} else if len(actions_commit) > 0 {

			table := app_components.NewSchedulerTable("scheduler", actions_commit)

			dialog.SetTitle("Commit " + strconv.Itoa(len(actions_commit)) + " Repositories")
			dialog.SetContent(interfaces.Component(&table))

			dialog.Enable()
			dialog.Show()

		} else if len(actions_pull) > 0 {

			table := app_components.NewSchedulerTable("scheduler", actions_pull)

			dialog.SetTitle("Pull " + strconv.Itoa(len(actions_pull)) + " Repositories")
			dialog.SetContent(interfaces.Component(&table))

			dialog.Enable()
			dialog.Show()

		} else if len(actions_push) > 0 {

			table := app_components.NewSchedulerTable("scheduler", actions_push)

			dialog.SetTitle("Push " + strconv.Itoa(len(actions_push)) + " Repositories")
			dialog.SetContent(interfaces.Component(&table))

			dialog.Enable()
			dialog.Show()

		} else if len(actions_fixremotes) > 0 {

			table := app_components.NewSchedulerTable("scheduler", actions_fixremotes)

			dialog.SetTitle("Fix Remotes " + strconv.Itoa(len(actions_fixremotes)) + " Repositories")
			dialog.SetContent(interfaces.Component(&table))

			dialog.Enable()
			dialog.Show()

		} else if len(actions_fixidentity) > 0 {

			table := app_components.NewSchedulerTable("scheduler", actions_fixidentity)

			dialog.SetTitle("Fix Identity " + strconv.Itoa(len(actions_fixidentity)) + " Repositories")
			dialog.SetContent(interfaces.Component(&table))

			dialog.Enable()
			dialog.Show()

		}

	}

}

func renderRemoteTemplate(template string, owner_name string, repo_name string) string {
	rendered := strings.ReplaceAll(template, "{{owner}}", owner_name)
	rendered = strings.ReplaceAll(rendered, "{{repo}}", repo_name)
	return rendered
}

func (controller *Repositories) showFixRemotes(owner_name string, repository_name string) {

	if controller.Main.Dialog == nil {
		return
	}

	controller.FixRemotesRequestID += 1
	request_id := controller.FixRemotesRequestID
	controller.FixRemotesBusy = false

	go controller.loadFixRemotesSettings(owner_name, repository_name, request_id)

}

func (controller *Repositories) loadFixRemotesSettings(owner_name string, repository_name string, request_id uint64) {

	settings, err := app_actions.ReadSettings()

	if request_id != controller.FixRemotesRequestID {
		return
	}

	if err != nil || settings == nil || settings.Settings == nil {
		details := "settings could not be loaded"
		if err != nil {
			details = err.Error()
		}
		refreshWarnings(controller.View, types.Warning{Kind: "fixremotes", Message: "Failed to load remote settings", Details: details})
		return
	}

	owner := settings.Settings.GetOwner(owner_name)

	if request_id != controller.FixRemotesRequestID {
		return
	}

	if owner == nil {
		refreshWarnings(controller.View, types.Warning{Kind: "fixremotes", Message: "Owner settings not found", Details: owner_name})
		return
	}

	owner_remotes := owner.SnapshotRemotes()

	if len(owner_remotes) == 0 {
		refreshWarnings(controller.View, types.Warning{Kind: "fixremotes", Message: "Owner has no remotes configured", Details: owner_name})
		return
	}

	rendered := make(map[string]string)

	for name, remote := range owner_remotes {
		if remote == nil {
			continue
		}
		url := renderRemoteTemplate(remote.GetURL(), owner_name, repository_name)
		if url != "" {
			rendered[name] = url
		}
	}

	if len(rendered) == 0 {
		refreshWarnings(controller.View, types.Warning{Kind: "fixremotes", Message: "Owner has no valid remotes configured", Details: owner_name})
		return
	}

	controller.FixRemotesOwner = owner_name
	controller.FixRemotesRepo = repository_name

	dialog_content := app_components.NewFixRemotesDialog(owner_name, repository_name, rendered)
	controller.FixRemotes = &dialog_content

	controller.Main.Dialog.SetTitle("Fix Remotes: " + owner_name + "/" + repository_name)
	controller.Main.Dialog.SetContent(interfaces.Component(controller.FixRemotes))
	controller.Main.Dialog.Enable()
	controller.Main.Dialog.Show()

}

func (controller *Repositories) confirmFixRemotes() {

	if controller.FixRemotes == nil {
		controller.cancelFixRemotes()
		return
	}

	if controller.FixRemotesBusy {
		return
	}

	owner_name := controller.FixRemotesOwner
	repo_name := controller.FixRemotesRepo
	request_id := controller.FixRemotesRequestID
	controller.FixRemotesBusy = true

	go controller.confirmFixRemotesAsync(owner_name, repo_name, request_id)

}

func (controller *Repositories) confirmFixRemotesAsync(owner_name string, repo_name string, request_id uint64) {

	if owner_name == "" || repo_name == "" {
		if request_id == controller.FixRemotesRequestID {
			controller.FixRemotesBusy = false
			controller.cancelFixRemotes()
		}
		return
	}

	response, err := app_actions.FixRemotes(owner_name, repo_name)

	if request_id != controller.FixRemotesRequestID {
		return
	}

	controller.FixRemotesBusy = false

	if err != nil {
		refreshWarnings(controller.View, types.Warning{Kind: "fixremotes", Message: "Failed to apply remotes", Details: err.Error()})
		controller.cancelFixRemotes()
		return
	}

	extra := make([]types.Warning, 0)
	if response != nil {
		extra = append(extra, response.Warnings...)
	}

	refreshWarnings(controller.View, extra...)
	controller.cancelFixRemotes()
	location.GetLocation().Reload()

}

func (controller *Repositories) cancelFixRemotes() {

	controller.FixRemotesRequestID += 1
	controller.FixRemotesBusy = false
	controller.FixRemotes = nil
	controller.FixRemotesOwner = ""
	controller.FixRemotesRepo = ""

	if controller.Main.Dialog != nil {
		controller.Main.Dialog.Disable()
		controller.Main.Dialog.Hide()
	}

}
