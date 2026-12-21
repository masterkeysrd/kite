//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import (
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// ClientToScreen declines global coordinates on Wayland.
func (*Window) ClientToScreen(float32, float32) (geom.Point, bool) { return geom.Point{}, false }

// ShowAtScreen leaves positioning to the compositor.
func (*Window) ShowAtScreen(geom.Point) {}

// ShowContextMenu leaves context menus to the application.
func (*Window) ShowContextMenu(menu.Menu, float32, float32) bool { return false }

// StartOutboundDrag declines: Wayland drag sources need a serial of the
// originating input event, which Kite does not keep.
func (*Window) StartOutboundDrag(_ backend.OutboundDrag, done func(backend.DragEffect)) {
	done(backend.DragEffectNone)
}

// PlacePopup creates the role on the display thread.
func (w *Window) PlacePopup(p platform.Placement) bool {
	w.popupPosition, w.popupOffset = p.Position, p.Offset
	w.popupMapping = true
	defer func() { w.popupMapping = false }()
	grab := p.Grab && (w.parent == nil || w.parent.xdgPopup == 0 || w.parent.popupGrabbed)
	ok := w.ShowRelativeToParent(p.Rect, p.Width, p.Height, grab)
	if p.Grab && !w.popupGrabbed && p.GrabRefused != nil {
		p.GrabRefused()
	}
	return ok
}

// SetCanvasColor leaves exposed pixels to the submitted buffer.
func (*Window) SetCanvasColor(backend.Color) {}

// System services role and window commands on the display thread.
type System struct {
	*App
	Env      backend.Environment
	commands platform.Queue
	windows  map[backend.WindowID]*Window
}
type window struct {
	*platform.Commands
	system *System
}

var _ platform.WindowSystem = (*System)(nil)
var _ platform.Window = (*window)(nil)

// Start opens the display and eventfd.
func (s *System) Start(opts backend.StartOptions) error {
	a, err := OpenApp(opts, s.Env)
	s.App = a
	s.windows = make(map[backend.WindowID]*Window)
	return err
}

// PollEvents drains commands after the eventfd interrupts polling.
func (s *System) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
	buf = s.App.PollEvents(until, buf)
	s.commands.Drain()
	return buf
}

// CreateWindow binds a top-level or child role to its configure target.
func (s *System) CreateWindow(
	opts backend.WindowOptions, in backend.Inbox, target platform.Target,
) (platform.Window, error) {
	var n *Window
	var err error
	if opts.Parent != nil {
		parent := s.windows[opts.Parent.ID()]
		opts.Parent = nil
		n, err = s.CreatePopup(opts, parent, in)
	} else {
		n, err = s.App.CreateWindow(opts, in)
	}
	if err != nil {
		return nil, err
	}
	s.windows[n.ID()] = n
	n.OnReadyChange(func(ready bool) {
		if ready {
			target.Configured()
		} else {
			target.RequireConfigure()
		}
	})
	return &window{platform.Bind(n, &s.commands, s.App, target), s}, nil
}

// Close: any goroutine; runs on the window system's thread; never waits.
func (w *window) Close(done func()) {
	w.Commands.Close(func() {
		delete(w.system.windows, w.Facts().ID)
		done()
	})
}
