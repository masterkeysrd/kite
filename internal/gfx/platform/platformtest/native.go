package platformtest

import (
	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// Native is a platform window with no OS behind it, for tests that bind it
// with [platform.Bind]. It reports no capabilities, so every answering
// command answers false; Show and Hide only record visibility, and Present
// presents the frame at once. Tests embed it and override what they observe.
type Native struct {
	visible bool
}

var _ platform.Native = (*Native)(nil)

// SetAppMenu ignores native menus on this target.
func (*Native) SetAppMenu(menu.Menu) {}

// SetContentSize keeps the viewport fixed.
func (*Native) SetContentSize(float32, float32) {}

// SetPinned ignores native pinning.
func (*Native) SetPinned(bool) {}

// ShowAnchored maps the test window without screen positioning.
func (n *Native) ShowAnchored(geom.Rect, bool) { n.Show() }

// Present presents f at once and reports the result to done.
func (*Native) Present(f platform.Frame, done func(error)) { done(f.Present()) }

// SetFullscreen ignores unsupported fullscreen requests.
func (*Native) SetFullscreen(bool) {}

// Maximize ignores unsupported maximization requests.
func (*Native) Maximize() {}

// Minimize ignores unsupported minimization requests.
func (*Native) Minimize() {}

// Restore ignores unsupported restore requests.
func (*Native) Restore() {}

// ID returns the zero ID; tests that need one override it.
func (*Native) ID() backend.WindowID { return 0 }

// NativeSurface returns no drawing target.
func (*Native) NativeSurface() handle.Surface { return nil }

// DisplayTicks returns a demand source bound to t that never starts a clock.
func (*Native) DisplayTicks(t platform.TickTarget) platform.TickSource {
	ticks := new(platform.Demand)
	ticks.Bind(t)
	return ticks
}

// Size reports a 1×1 window at scale 1.
func (*Native) Size() (float32, float32, float32) { return 1, 1, 1 }

// Visible reports whether Show ran after the last Hide.
func (n *Native) Visible() bool { return n.visible }

// ColorScheme reports the light scheme.
func (*Native) ColorScheme() theme.Scheme { return theme.SchemeLight }

// NeedsAlphaSurface reports that the window has no alpha requirement.
func (*Native) NeedsAlphaSurface() bool { return false }

// SetCanvasColor ignores the color.
func (*Native) SetCanvasColor(backend.Color) {}

// Capabilities reports none.
func (*Native) Capabilities() backend.Caps { return 0 }

// ClientToScreen reports that screen coordinates are unknown.
func (*Native) ClientToScreen(float32, float32) (geom.Point, bool) { return geom.Point{}, false }

// ShowAtScreen ignores the point.
func (*Native) ShowAtScreen(geom.Point) {}

// ShowContextMenu reports that no menu opened.
func (*Native) ShowContextMenu(menu.Menu, float32, float32) bool { return false }

// ShowWindowMenu reports that no menu opened.
func (*Native) ShowWindowMenu(float32, float32) bool { return false }

// SetTransparency reports that the fade was not applied.
func (*Native) SetTransparency(float32) bool { return false }

// SetTitleBarStyle reports that the chrome did not change.
func (*Native) SetTitleBarStyle(backend.TitleBarStyle) bool { return false }

// SetBackdrop reports that no backdrop is active.
func (*Native) SetBackdrop(theme.Backdrop) bool { return false }

// StartOutboundDrag answers [backend.DragEffectNone]: no OS drag session runs.
func (*Native) StartOutboundDrag(_ backend.OutboundDrag, done func(backend.DragEffect)) {
	done(backend.DragEffectNone)
}

// UpdateAccessibility ignores the tree.
func (*Native) UpdateAccessibility(a11y.Tree) {}

// AnnounceAccessibility ignores the message.
func (*Native) AnnounceAccessibility(a11y.Announcement) {}

// BackdropActive reports that no backdrop is active.
func (*Native) BackdropActive() bool { return false }

// PlacePopup reports that the window has no child role.
func (*Native) PlacePopup(platform.Placement) bool { return false }

// SetTitle ignores the title.
func (*Native) SetTitle(string) {}

// SetCursor ignores the cursor.
func (*Native) SetCursor(backend.Cursor) {}

// SetIMECaretRect ignores candidate placement without a display.
func (*Native) SetIMECaretRect(backend.IMECaret) {}

// Show records that the window is mapped.
func (n *Native) Show() { n.visible = true }

// Hide records that the window is unmapped.
func (n *Native) Hide() { n.visible = false }

// Close does nothing.
func (*Native) Close() {}
