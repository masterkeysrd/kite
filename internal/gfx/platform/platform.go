package platform

import (
	"errors"

	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

var ErrUnsupportedPlatform = errors.New(
	"gfx/platform: native windowing not yet implemented on this OS",
)

type WindowOptions = contract.WindowOptions
type WindowRole = contract.WindowRole
type Handler = contract.Handler
type Window = contract.Window
type AppOptions = contract.AppOptions
type App = contract.App

const (
	WindowRoleNormal = contract.WindowRoleNormal
	WindowRolePanel  = contract.WindowRolePanel
)

func DefaultWindowOptions() WindowOptions {
	return contract.DefaultWindowOptions()
}

func OpenWindow(opts WindowOptions) (Window, error) {
	return openWindow(opts)
}

func OpenApp(opts AppOptions) (App, error) {
	return openApp(opts)
}
