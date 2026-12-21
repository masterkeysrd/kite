package platformtest

import (
	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// Window is a [backend.Window] for frame-only targets and unit-test stubs
// that are never reachable through a [backend.Backend]. It has no event loop,
// so it answers every callback inline, on the calling goroutine: it reports
// no capabilities, so each answer is false. Tests embed it and override what
// they observe.
type Window struct{}

var _ backend.Window = Window{}

// SetAppMenu ignores native menus on this target.
func (Window) SetAppMenu(menu.Menu) {}

// SetContentSize keeps the test viewport fixed.
func (Window) SetContentSize(float32, float32) {}

// SetPinned ignores native pinning.
func (Window) SetPinned(bool) {}

// ShowAnchored shows without native positioning.
func (w Window) ShowAnchored(geom.Rect, bool) { w.Show() }

// ID returns the zero ID.
func (Window) ID() backend.WindowID { return 0 }

// Size reports a 1×1 window at scale 1.
func (Window) Size() (float32, float32, float32) { return 1, 1, 1 }

// ColorScheme reports the light scheme.
func (Window) ColorScheme() theme.Scheme { return theme.SchemeLight }

// Capabilities reports none.
func (Window) Capabilities() backend.Caps { return 0 }

// SetTitle ignores the title.
func (Window) SetTitle(string) {}

// SetCursor ignores the cursor.
func (Window) SetCursor(backend.Cursor) {}

// SetIMECaretRect ignores candidate placement without a display.
func (Window) SetIMECaretRect(backend.IMECaret) {}

// SetCanvasColor ignores the color.
func (Window) SetCanvasColor(backend.Color) {}

// MapPoint answers false inline.
func (Window) MapPoint(_ geom.Point, done func(geom.Point, bool)) { done(geom.Point{}, false) }

// ShowAtScreen ignores the point.
func (Window) ShowAtScreen(geom.Point) {}

// PlaceChild answers false inline.
func (Window) PlaceChild(_ backend.ChildPlacement, done func(bool)) { done(false) }

// BeginFrame returns no surface.
func (Window) BeginFrame() backend.Surface { return nil }

// EndFrame discards the absent recording.
func (Window) EndFrame() (backend.FrameOutcome, error) { return backend.FrameDiscarded, nil }

// Maximize reports no window management.
func (Window) Maximize(done func(bool)) { done(false) }

// Minimize reports no window management.
func (Window) Minimize(done func(bool)) { done(false) }

// Restore reports no window management.
func (Window) Restore(done func(bool)) { done(false) }

// SetFullscreen reports no fullscreen support.
func (Window) SetFullscreen(_ bool, done func(bool)) { done(false) }

// Show does nothing.
func (Window) Show() {}

// Hide does nothing.
func (Window) Hide() {}

// Close does nothing.
func (Window) Close() {}

// ShowContextMenu answers false inline.
func (Window) ShowContextMenu(_ menu.Menu, _ geom.Point, done func(bool)) { done(false) }

// ShowWindowMenu answers false inline.
func (Window) ShowWindowMenu(_ geom.Point, done func(bool)) { done(false) }

// SetTransparency answers false inline.
func (Window) SetTransparency(_ float32, done func(bool)) { done(false) }

// SetTitleBarStyle answers false inline.
func (Window) SetTitleBarStyle(_ backend.TitleBarStyle, done func(bool)) { done(false) }

// SetBackdrop answers false inline.
func (Window) SetBackdrop(_ theme.Backdrop, done func(bool)) { done(false) }

// StartOutboundDrag answers [backend.DragEffectNone] inline.
func (Window) StartOutboundDrag(_ backend.OutboundDrag, done func(backend.DragEffect)) {
	done(backend.DragEffectNone)
}

// UpdateAccessibility ignores the tree.
func (Window) UpdateAccessibility(a11y.Tree) {}

// AnnounceAccessibility ignores the message.
func (Window) AnnounceAccessibility(a11y.Announcement) {}
