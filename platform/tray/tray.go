package tray

import (
	"errors"

	coretray "github.com/masterkeysrd/kite/core/tray"
)

// Re-exported core/tray contracts so standalone callers only need to import platform/tray.
type (
	Tray       = coretray.Tray
	Config     = coretray.Config
	Icon       = coretray.Icon
	Button     = coretray.Button
	ClickEvent = coretray.ClickEvent
)

const (
	ButtonLeft   = coretray.ButtonLeft
	ButtonRight  = coretray.ButtonRight
	ButtonMiddle = coretray.ButtonMiddle
)

// ErrUnsupportedPlatform is returned when creating a native system tray on an
// operating system without a tray implementation.
var ErrUnsupportedPlatform = errors.New("platform/tray: system tray is not supported on this platform")

var createNative = newNative

// New creates a native OS system tray item and applies optional initial [Config].
func New(cfg ...Config) (Tray, error) {
	t, err := createNative()
	if err != nil {
		return nil, err
	}
	if len(cfg) > 0 {
		applyConfig(t, cfg[0])
	}
	return t, nil
}

func applyConfig(t Tray, cfg Config) {
	if !cfg.Icon.IsZero() {
		t.SetIcon(cfg.Icon)
	}
	if cfg.Title != "" {
		t.SetTitle(cfg.Title)
	}
	if cfg.Tooltip != "" {
		t.SetTooltip(cfg.Tooltip)
	}
	if !cfg.Menu.IsEmpty() {
		t.SetMenu(cfg.Menu.Clone())
	}
	if cfg.OnClick != nil {
		t.OnClick(cfg.OnClick)
	}
}
