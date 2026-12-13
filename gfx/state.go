package gfx

import (
	"strings"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/backend"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/host"
)

// ControlsSide is the edge of the titlebar where the OS caption buttons sit.
type ControlsSide uint8

const (
	// ControlsRight places the caption buttons on the trailing edge (Windows,
	// Linux).
	ControlsRight ControlsSide = iota
	// ControlsLeft places the caption buttons on the leading edge (macOS
	// traffic lights).
	ControlsLeft
)

// DisplayInfo describes the monitor a window is on: Bounds is the full
// monitor rectangle and WorkArea the part left after taskbars and docks, both
// in logical screen points, and Scale is the monitor's device pixels per
// logical point.
type DisplayInfo = backend.DisplayInfo

// WindowState is a snapshot of the actual state of a window or panel, after
// every capability fallback. Read it with State; the values the app asked for
// are in Config. The struct is comparable.
//
// Values the backend cannot read are zero and the matching Known flag is
// false: Position is unknown on Wayland, and every flag is false on a backend
// that implements none of the matching operations (see the platform matrix in
// docs/platforms/index.md). Position, Display, Minimized and Fullscreen are
// read from the OS when the window opens and again after every setter, resize
// and focus change.
type WindowState struct {
	// Title is the window title.
	Title string
	// Size is the content size in logical points.
	Size Size
	// MinSize is the smallest content size the user can resize to; a zero
	// axis means no limit.
	MinSize Size
	// MaxSize is the largest content size the user can resize to; a zero
	// axis means no limit.
	MaxSize Size
	// Resizable reports whether the user can resize the window.
	Resizable bool
	// Scale is the number of device pixels per logical point.
	Scale float32
	// Position is the window's top-left corner in logical screen points,
	// valid when PositionKnown is true.
	Position Point
	// PositionKnown is false where the OS does not allow reading the position
	// (Wayland) or the backend does not report it yet.
	PositionKnown bool
	// Visible reports whether the surface is shown.
	Visible bool
	// Focused reports whether the surface has keyboard focus.
	Focused bool
	// Maximized reports whether the window is maximized.
	Maximized bool
	// Minimized reports whether the window is iconified, valid when
	// MinimizedKnown is true.
	Minimized bool
	// MinimizedKnown is false until a backend can read the minimized state.
	MinimizedKnown bool
	// Fullscreen reports whether the window is fullscreen, valid when
	// FullscreenKnown is true.
	Fullscreen bool
	// FullscreenKnown is false until a backend can read the fullscreen state.
	FullscreenKnown bool
	// AlwaysOnTop reports whether the surface floats above other windows.
	AlwaysOnTop bool
	// Opacity is the whole-window opacity in [0, 1].
	Opacity float32
	// Backdrop is the native backdrop material in effect, after fallback;
	// BackdropOpaque means the surface is opaque.
	Backdrop Backdrop
	// ColorScheme is the effective light or dark appearance.
	ColorScheme ColorScheme
	// TitleBar is the titlebar in effect, after resolution: the area, and
	// whether the OS ([PresentNative]) or Kite ([PresentManaged]) draws the
	// window controls.
	TitleBar TitleBarConfig
	// SafeInset is the content area covered by native caption buttons.
	SafeInset Edges
	// ControlsSide is the edge where the caption buttons sit.
	ControlsSide ControlsSide
	// Display is the monitor the window is on, valid when DisplayKnown is
	// true.
	Display DisplayInfo
	// DisplayKnown is false until a backend can report the current monitor.
	DisplayKnown bool
	// AppMenu is the application menu presentation in effect, after
	// resolution: [PresentNative] when the OS menu bar (macOS, KDE Global
	// Menu) shows it, [PresentManaged] when the [AppMenu] slot does.
	AppMenu Presentation
	// ContextMenu is the context menu presentation in effect, after
	// resolution: always [PresentNative] or [PresentManaged].
	ContextMenu Presentation
	// Pinned reports whether a panel stays open across blur and Escape. It is
	// always false for windows.
	Pinned bool
}

// Changed is a bitmask of the [WindowState] fields that differ between two
// snapshots. Check a field with Has.
type Changed uint32

// The [WindowState] fields a [Changed] mask can report.
const (
	// ChangedTitle reports a new Title.
	ChangedTitle Changed = 1 << iota
	// ChangedSize reports a new Size.
	ChangedSize
	// ChangedScale reports a new Scale.
	ChangedScale
	// ChangedPosition reports a new Position or PositionKnown.
	ChangedPosition
	// ChangedVisible reports a new Visible.
	ChangedVisible
	// ChangedFocused reports a new Focused.
	ChangedFocused
	// ChangedMaximized reports a new Maximized.
	ChangedMaximized
	// ChangedMinimized reports a new Minimized or MinimizedKnown.
	ChangedMinimized
	// ChangedFullscreen reports a new Fullscreen or FullscreenKnown.
	ChangedFullscreen
	// ChangedAlwaysOnTop reports a new AlwaysOnTop.
	ChangedAlwaysOnTop
	// ChangedOpacity reports a new Opacity.
	ChangedOpacity
	// ChangedBackdrop reports a new Backdrop.
	ChangedBackdrop
	// ChangedColorScheme reports a new ColorScheme.
	ChangedColorScheme
	// ChangedTitleBar reports a new TitleBar.
	ChangedTitleBar
	// ChangedSafeInset reports a new SafeInset.
	ChangedSafeInset
	// ChangedControlsSide reports a new ControlsSide.
	ChangedControlsSide
	// ChangedDisplay reports a new Display or DisplayKnown.
	ChangedDisplay
	// ChangedAppMenu reports a new AppMenu.
	ChangedAppMenu
	// ChangedContextMenu reports a new ContextMenu.
	ChangedContextMenu
	// ChangedPinned reports a new Pinned.
	ChangedPinned
	// ChangedMinSize reports a new MinSize.
	ChangedMinSize
	// ChangedMaxSize reports a new MaxSize.
	ChangedMaxSize
	// ChangedResizable reports a new Resizable.
	ChangedResizable
)

var changedNames = [...]string{
	"Title", "Size", "Scale", "Position", "Visible", "Focused", "Maximized",
	"Minimized", "Fullscreen", "AlwaysOnTop", "Opacity", "Backdrop",
	"ColorScheme", "TitleBar", "SafeInset", "ControlsSide", "Display",
	"AppMenu", "ContextMenu", "Pinned", "MinSize", "MaxSize", "Resizable",
}

// Has reports whether every flag in f is set in c.
func (c Changed) Has(f Changed) bool { return c&f == f }

// String lists the set flags joined by "|", or "none".
func (c Changed) String() string {
	var names []string
	for i, n := range changedNames {
		if c&(1<<uint(i)) != 0 {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, "|")
}

// diffState returns the fields that differ between prev and next.
func diffState(prev, next WindowState) Changed {
	var c Changed
	set := func(differs bool, f Changed) {
		if differs {
			c |= f
		}
	}
	set(prev.Title != next.Title, ChangedTitle)
	set(prev.Size != next.Size, ChangedSize)
	set(prev.Scale != next.Scale, ChangedScale)
	set(prev.Position != next.Position || prev.PositionKnown != next.PositionKnown,
		ChangedPosition)
	set(prev.Visible != next.Visible, ChangedVisible)
	set(prev.Focused != next.Focused, ChangedFocused)
	set(prev.Maximized != next.Maximized, ChangedMaximized)
	set(prev.Minimized != next.Minimized || prev.MinimizedKnown != next.MinimizedKnown,
		ChangedMinimized)
	set(prev.Fullscreen != next.Fullscreen || prev.FullscreenKnown != next.FullscreenKnown,
		ChangedFullscreen)
	set(prev.AlwaysOnTop != next.AlwaysOnTop, ChangedAlwaysOnTop)
	set(prev.Opacity != next.Opacity, ChangedOpacity)
	set(prev.Backdrop != next.Backdrop, ChangedBackdrop)
	set(prev.ColorScheme != next.ColorScheme, ChangedColorScheme)
	set(prev.TitleBar != next.TitleBar, ChangedTitleBar)
	set(prev.SafeInset != next.SafeInset, ChangedSafeInset)
	set(prev.ControlsSide != next.ControlsSide, ChangedControlsSide)
	set(prev.Display != next.Display || prev.DisplayKnown != next.DisplayKnown,
		ChangedDisplay)
	set(prev.AppMenu != next.AppMenu, ChangedAppMenu)
	set(prev.ContextMenu != next.ContextMenu, ChangedContextMenu)
	set(prev.Pinned != next.Pinned, ChangedPinned)
	set(prev.MinSize != next.MinSize, ChangedMinSize)
	set(prev.MaxSize != next.MaxSize, ChangedMaxSize)
	set(prev.Resizable != next.Resizable, ChangedResizable)
	return c
}

// WindowStateEvent carries a [WindowState] change to DOM listeners.
type WindowStateEvent struct {
	event.BaseEvent
	// State is the snapshot after the change.
	State WindowState
	// Changed lists the fields that differ from the previous snapshot.
	Changed Changed
}

var (
	_ event.Event         = (*WindowStateEvent)(nil)
	_ event.InternalEvent = (*WindowStateEvent)(nil)
)

func newWindowStateEvent(s WindowState, c Changed, update host.WindowUpdate) *WindowStateEvent {
	base := update.StateChange
	if base == nil {
		base = input.NewWindowStateChange()
	}
	return &WindowStateEvent{
		BaseEvent: *base,
		State:     s,
		Changed:   c,
	}
}

// CloseAction is what a window does when the user asks to close it.
type CloseAction uint8

const (
	// CloseAllow closes the window and, once every window is closed, ends
	// the app. It is the zero value.
	CloseAllow CloseAction = iota
	// CloseHide hides the window and keeps it alive, for example to keep a
	// tray app running.
	CloseHide
	// ClosePrevent ignores the request, for example while an "unsaved
	// changes" dialog is open.
	ClosePrevent
)
