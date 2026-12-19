package cocoa

import (
	"time"

	"github.com/ebitengine/purego/objc"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// System services AppKit commands in common run-loop modes.
type System struct{ *App }
type window struct{ *platform.Commands }
type commandWake struct{}

// ShowWindowMenu declines the system menu on AppKit.
func (*Window) ShowWindowMenu(float32, float32) bool { return false }

// PlacePopup declines parent-relative roles; Cocoa uses screen coordinates.
func (*Window) PlacePopup(platform.Placement) bool { return false }

var commands platform.Queue
var commandSelector = objc.RegisterName("kiteCommands:")
var _ platform.WindowSystem = (*System)(nil)
var _ platform.Window = (*window)(nil)
var _ platform.Waker = commandWake{}

func (commandWake) Wake() {
	foundation.Send3(presents.target, postSelector, uintptr(commandSelector), 0, 0)
}

// Start opens AppKit on the main thread.
func (s *System) Start(opts backend.StartOptions) error {
	a, err := OpenApp(opts)
	s.App = a
	return err
}

// PollEvents pumps AppKit, then runs the window commands accepted before the
// call on the main thread, so they have run when it returns.
func (s *System) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
	buf = s.App.PollEvents(until, buf)
	if foundation.IsMainThread() {
		commands.Drain()
	}
	return buf
}

// CreateWindow binds the native view and display link on the main thread.
func (s *System) CreateWindow(
	opts backend.WindowOptions, in backend.Inbox, target platform.Target,
) (platform.Window, error) {
	n, err := s.App.CreateWindow(opts, in)
	if err != nil {
		return nil, err
	}
	n.BindResize(target)
	return &window{platform.Bind(n, &commands, commandWake{}, target)}, nil
}
