//go:build wasm

package components

import (
	"sort"

	"github.com/cookiengineer/gooey/bindings/dom"
	"github.com/cookiengineer/gooey/components"
	"github.com/cookiengineer/gooey/components/interfaces"
	"github.com/cookiengineer/gooey/components/utils"
)

// FixRemotesDialog previews the owner-level remote templates rendered for a
// specific repository. Confirming the dialog applies them through the
// FixRemotes action without persisting per-repository overrides or touching
// identities.
type FixRemotesDialog struct {
	Component *components.Component
	OwnerName string
	RepoName  string
	Remotes   map[string]string
}

func NewFixRemotesDialog(owner_name string, repo_name string, remotes map[string]string) FixRemotesDialog {

	var dialog FixRemotesDialog

	element := document.CreateElement("div")
	component := components.NewComponent(element)

	dialog.Component = &component
	dialog.OwnerName = owner_name
	dialog.RepoName = repo_name
	dialog.Remotes = make(map[string]string, len(remotes))

	for name, url := range remotes {
		dialog.Remotes[name] = url
	}

	dialog.Build()

	return dialog

}

func (dialog *FixRemotesDialog) Disable() bool { return false }
func (dialog *FixRemotesDialog) Enable() bool  { return false }

func (dialog *FixRemotesDialog) SetScheduler(scheduler interfaces.Scheduler) {
	if dialog.Component != nil {
		dialog.Component.SetScheduler(scheduler)
	}
}

func (dialog *FixRemotesDialog) Mount() bool {
	return dialog.Component != nil && dialog.Component.Element != nil
}

func (dialog *FixRemotesDialog) Query(query string) interfaces.Component {
	selectors := utils.SplitQuery(query)
	if len(selectors) == 1 && dialog.Component != nil && dialog.Component.Element != nil {
		if utils.MatchesQuery(dialog.Component.Element, selectors[0]) {
			return dialog
		}
	}
	return nil
}

func (dialog *FixRemotesDialog) Render() *dom.Element {
	if dialog.Component == nil {
		return nil
	}
	return dialog.Component.Element
}

func (dialog *FixRemotesDialog) String() string {
	if dialog.Component != nil {
		return dialog.Component.String()
	}
	return ""
}

func (dialog *FixRemotesDialog) Unmount() bool {
	return true
}

func (dialog *FixRemotesDialog) Build() {

	if dialog.Component == nil || dialog.Component.Element == nil {
		return
	}

	element := dialog.Component.Element
	element.SetInnerHTML("")

	fieldset := document.CreateElement("fieldset")
	fieldset.SetAttribute("data-name", "fix-remotes")

	legend := document.CreateElement("legend")
	legend.SetInnerHTML("Remotes to apply")
	fieldset.Append(legend)

	names := make([]string, 0, len(dialog.Remotes))
	for name := range dialog.Remotes {
		names = append(names, name)
	}
	sort.Strings(names)

	if len(names) == 0 {
		div := document.CreateElement("div")
		div.SetAttribute("data-empty", "true")
		label := document.CreateElement("label")
		label.SetInnerHTML("No remotes configured for this owner")
		div.Append(label)
		fieldset.Append(div)
	}

	for _, name := range names {

		div := document.CreateElement("div")
		div.SetAttribute("data-remote", name)

		label := document.CreateElement("label")
		span := document.CreateElement("span")
		span.SetInnerHTML(escapeHTML(name))
		label.Append(span)
		div.Append(label)

		input := document.CreateElement("input")
		input.SetAttribute("type", "text")
		input.SetAttribute("data-field", "url")
		input.SetAttribute("readonly", "")
		setValue(input, dialog.Remotes[name])
		div.Append(input)

		fieldset.Append(div)

	}

	element.Append(fieldset)

}
