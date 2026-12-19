//go:build wasm

package controllers

import (
	app_actions "git-evac-app/actions"
	"git-evac/types"
)

type warningView interface {
	SetWarnings([]types.Warning)
}

func refreshWarnings(view warningView, extra ...types.Warning) {

	warnings := make([]types.Warning, 0)

	if schema, err := app_actions.Warnings(); err == nil && schema != nil {
		warnings = append(warnings, schema.Warnings...)
	}

	warnings = append(warnings, extra...)

	if view != nil {
		view.SetWarnings(warnings)
	}

}
