//go:build wasm

package components

import std_html "html"

func escapeHTML(value string) string {
	return std_html.EscapeString(value)
}
