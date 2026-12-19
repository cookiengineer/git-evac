//go:build wasm

package components

import (
	std_html "html"
	"strings"

	"git-evac/types"
	"github.com/cookiengineer/gooey/bindings/dom"
	"github.com/cookiengineer/gooey/components"
	"github.com/cookiengineer/gooey/components/interfaces"
	"github.com/cookiengineer/gooey/components/utils"
)

// Warning is a reusable component that renders non-fatal action and startup
// warnings (for example fetch failures, partial pushes or invalid config).
type Warning struct {
	Component *components.Component
	warnings  []types.Warning
}

func ToWarning(element *dom.Element) *Warning {

	var warning Warning
	component := components.NewComponent(element)
	warning.Component = &component
	warning.warnings = make([]types.Warning, 0)
	warning.Render()
	return &warning

}

func (warning *Warning) Disable() bool { return false }
func (warning *Warning) Enable() bool  { return false }

func (warning *Warning) SetScheduler(scheduler interfaces.Scheduler) {
	if warning.Component != nil {
		warning.Component.SetScheduler(scheduler)
	}
}

func (warning *Warning) Mount() bool {
	return warning.Component != nil && warning.Component.Element != nil
}

func (warning *Warning) Query(query string) interfaces.Component {
	selectors := utils.SplitQuery(query)
	if len(selectors) == 1 && warning.Component != nil && warning.Component.Element != nil {
		if utils.MatchesQuery(warning.Component.Element, selectors[0]) {
			return warning
		}
	}
	return nil
}

func RenderWarningsList(warnings []types.Warning) string {

	if len(warnings) == 0 {
		return ""
	}

	var html strings.Builder
	html.WriteString("<h3>Warnings</h3>")

	for _, item := range warnings {

		html.WriteString("<article class=\"warning\" data-kind=\"")
		html.WriteString(std_html.EscapeString(item.Kind))
		html.WriteString("\">")

		html.WriteString("<strong>")
		if item.Kind != "" {
			html.WriteString(std_html.EscapeString(strings.ToUpper(item.Kind)))
			html.WriteString(": ")
		}
		html.WriteString(std_html.EscapeString(item.Message))
		html.WriteString("</strong>")

		if item.Remote != "" {
			html.WriteString("<div class=\"warning-remote\">Remote: ")
			html.WriteString(std_html.EscapeString(item.Remote))
			html.WriteString("</div>")
		}

		if item.Source != "" {
			html.WriteString("<div class=\"warning-source\">")
			html.WriteString(std_html.EscapeString(item.Source))
			html.WriteString("</div>")
		}

		if item.Details != "" {
			html.WriteString("<pre class=\"warning-details\">")
			html.WriteString(std_html.EscapeString(item.Details))
			html.WriteString("</pre>")
		}

		html.WriteString("</article>")

	}

	return html.String()

}

func (warning *Warning) Render() *dom.Element {

	if warning.Component == nil || warning.Component.Element == nil {
		return nil
	}

	element := warning.Component.Element
	element.SetAttribute("data-type", "warnings")

	if len(warning.warnings) == 0 {
		element.SetInnerHTML("")
		element.SetAttribute("data-count", "0")
		return element
	}

	element.SetInnerHTML(RenderWarningsList(warning.warnings))
	element.SetAttribute("data-count", formatCount(len(warning.warnings)))
	return element

}

func formatCount(value int) string {
	if value == 0 {
		return "0"
	}
	digits := ""
	for value > 0 {
		digits = string(rune('0'+value%10)) + digits
		value /= 10
	}
	return digits
}

func (warning *Warning) SetWarnings(warnings []types.Warning) {
	warning.warnings = append([]types.Warning{}, warnings...)
	warning.Render()
}

func (warning *Warning) AddWarnings(warnings []types.Warning) {
	warning.warnings = append(warning.warnings, warnings...)
	warning.Render()
}

func (warning *Warning) String() string {
	if warning.Component != nil {
		return warning.Component.String()
	}
	return ""
}

func (warning *Warning) Unmount() bool {
	return true
}
