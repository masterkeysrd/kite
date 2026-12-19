//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import (
	"time"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// System services window commands on the X connection's polling thread.
type System struct {
	*App
	Env      backend.Environment
	commands platform.Queue
}
type window struct{ *platform.Commands }

// ShowContextMenu leaves context menus to the application.
func (*Window) ShowContextMenu(menu.Menu, float32, float32) bool { return false }

// ShowWindowMenu declines the system menu.
func (*Window) ShowWindowMenu(float32, float32) bool { return false }

// PlacePopup declines parent-relative roles; X11 uses screen coordinates.
func (*Window) PlacePopup(platform.Placement) bool { return false }

// NeedsAlphaSurface leaves alpha selection to the active backdrop.
func (*Window) NeedsAlphaSurface() bool { return false }

var _ platform.WindowSystem = (*System)(nil)
var _ platform.Window = (*window)(nil)

// Start opens the display and eventfd.
func (s *System) Start(opts backend.StartOptions) error {
	a, err := OpenApp(opts, s.Env)
	s.App = a
	return err
}

// PollEvents drains commands after the eventfd interrupts polling.
func (s *System) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
	buf = s.App.PollEvents(until, buf)
	s.commands.Drain()
	return buf
}

// CreateWindow binds an X window to the display queue.
func (s *System) CreateWindow(
	opts backend.WindowOptions, in backend.Inbox, target platform.Target,
) (platform.Window, error) {
	n, err := s.App.CreateWindow(opts, in)
	if err != nil {
		return nil, err
	}
	return &window{platform.Bind(n, &s.commands, s.App, target)}, nil
}
