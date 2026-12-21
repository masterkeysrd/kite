package web

import (
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// SupportsTray reports that browsers have no native tray.
func (*System) SupportsTray() bool { return false }

// OpenTray creates an in-memory item for the page.
func (*System) OpenTray() (tray.Tray, error) { return tray.NewMemoryTray(), nil }

// ShowAnchored shows the canvas without native screen positioning.
func (w *Window) ShowAnchored(geom.Rect, bool) { w.Show() }

// SetAppMenu leaves menus to the page.
func (*Window) SetAppMenu(menu.Menu) {}

// SetPinned leaves blur handling to the document.
func (*Window) SetPinned(bool) {}

// SetContentSize leaves sizing to the page.
func (*Window) SetContentSize(float32, float32) {}

// ClientToScreen declines global coordinates on a canvas.
func (*Window) ClientToScreen(float32, float32) (geom.Point, bool) { return geom.Point{}, false }

// ShowAtScreen leaves positioning to the browser.
func (*Window) ShowAtScreen(geom.Point) {}

// ShowContextMenu leaves context menus to the application.
func (*Window) ShowContextMenu(menu.Menu, float32, float32) bool { return false }

// ShowWindowMenu declines the browser's window menu.
func (*Window) ShowWindowMenu(float32, float32) bool { return false }

// SetTitleBarStyle declines changes to browser chrome.
func (*Window) SetTitleBarStyle(backend.TitleBarStyle) bool { return false }

// PlacePopup declines native child roles in a browser.
func (*Window) PlacePopup(platform.Placement) bool { return false }

// StartOutboundDrag declines: a canvas cannot start a drag out of the page.
func (*Window) StartOutboundDrag(_ backend.OutboundDrag, done func(backend.DragEffect)) {
	done(backend.DragEffectNone)
}

// SetCanvasColor leaves the background outside the canvas to the page.
func (*Window) SetCanvasColor(backend.Color) {}

// System services canvas commands on the browser thread.
type System struct {
	*App
	Canvas   string
	commands platform.Queue
}
type window struct{ *platform.Commands }

var _ platform.WindowSystem = (*System)(nil)
var _ platform.Window = (*window)(nil)

// Start initializes the browser event sink.
func (s *System) Start(opts backend.StartOptions) error {
	a, err := OpenApp(opts, s.Canvas)
	s.App = a
	return err
}

// PollEvents dispatches pending canvas commands on the JavaScript thread.
func (s *System) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
	buf = s.App.PollEvents(until, buf)
	s.commands.Drain()
	return buf
}

// CreateWindow binds the canvas and its animation clock.
func (s *System) CreateWindow(
	opts backend.WindowOptions, in backend.Inbox, target platform.Target,
) (platform.Window, error) {
	n, err := s.App.CreateWindow(opts, in)
	if err != nil {
		return nil, err
	}
	return &window{platform.Bind(n, &s.commands, s.App, target)}, nil
}
