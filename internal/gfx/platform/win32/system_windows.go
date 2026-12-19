package win32

import (
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// System services commands through the message-only HWND.
type System struct{ *App }
type window struct{ *platform.Commands }

var _ platform.WindowSystem = (*System)(nil)
var _ platform.Window = (*window)(nil)

// ShowContextMenu leaves context menus to the application.
func (*Window) ShowContextMenu(menu.Menu, float32, float32) bool { return false }

// PlacePopup declines parent-relative roles; Win32 uses screen coordinates.
func (*Window) PlacePopup(platform.Placement) bool { return false }

// Start creates the message-only window.
func (s *System) Start(opts backend.StartOptions) error {
	a, err := OpenApp(opts)
	s.App = a
	return err
}

// CreateWindow binds an HWND to the owning message queue.
func (s *System) CreateWindow(
	opts backend.WindowOptions, in backend.Inbox, target platform.Target,
) (platform.Window, error) {
	n, err := s.App.CreateWindow(opts, in)
	if err != nil {
		return nil, err
	}
	n.BindResize(target)
	return &window{platform.Bind(n, &s.commands, s.App, target)}, nil
}
