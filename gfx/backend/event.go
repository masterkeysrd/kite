package backend

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/theme"
)

// RawEvent is a fact a backend reports: host input, window lifecycle and
// state, appearance and system changes. Window events go to the window's
// [Inbox]; [Backend.PollEvents] returns only the app events
// ([RawQuitRequestEvent], [RawDisplayLostEvent], [RawTraySupportEvent]). The
// app turns them into DOM events. The set of implementations is closed: only
// the Raw*Event types of this package satisfy it, and they are always
// delivered as pointers.
type RawEvent interface{ rawEvent() }

// Inbox receives the events of one window. The backend calls Post on the
// platform thread, inside OS callbacks and modal loops included, and from the
// window's renderer goroutine for [RawFrameEvent]. Post never blocks, and the
// events of one window arrive in the order the OS produced them. An Inbox is
// safe for concurrent use.
type Inbox interface {
	Post(RawEvent)
}

// RawMouseEvent describes motion, a button transition, or wheel movement in
// logical window units.
type RawMouseEvent struct {
	X, Y, DeltaX, DeltaY float32
	Button               event.MouseButton
	Up, Move             bool
	Mod                  event.Modifiers
}

func (*RawMouseEvent) rawEvent() {}

// RawKeyEvent reports a logical key press or release.
type RawKeyEvent struct {
	key.Key
	Up bool
}

func (*RawKeyEvent) rawEvent() {}

// RawPasteEvent delivers text pasted or committed by the host.
type RawPasteEvent struct{ Text string }

func (*RawPasteEvent) rawEvent() {}

// RawFocusInEvent reports that the host window gained focus.
type RawFocusInEvent struct{}

func (*RawFocusInEvent) rawEvent() {}

// RawFocusOutEvent reports that the host window lost focus.
type RawFocusOutEvent struct{}

func (*RawFocusOutEvent) rawEvent() {}

// RawResizeEvent reports viewport dimensions in logical window units and the
// device pixels per logical unit.
type RawResizeEvent struct{ Width, Height, Scale float32 }

func (*RawResizeEvent) rawEvent() {}

// RawFrameEvent says frames of a window finished: every frame up to Done
// (frames are numbered per window from 1, in [Window.BeginFrame] order) is on
// screen or dropped, its buffer is free, and the texture regions it used may
// be reused. It also means a nil BeginFrame can be retried.
type RawFrameEvent struct{ Done uint64 }

func (*RawFrameEvent) rawEvent() {}

// RawExposeEvent reports that the window can show content again and
// everything must be redrawn. A backend drops the frames it ended while the
// window was not shown (never shown, or hidden) or could not take a buffer (a
// Wayland surface without a role or before its first configure); it posts this
// event when the window is shown and can take one, so the next frame draws the
// whole window.
type RawExposeEvent struct{}

func (*RawExposeEvent) rawEvent() {}

// RawCloseRequestEvent reports that the user asked to close the window. The
// window stays open until the app calls [Window.Close].
type RawCloseRequestEvent struct{}

func (*RawCloseRequestEvent) rawEvent() {}

// RawVisibilityEvent reports that the window was shown or hidden.
type RawVisibilityEvent struct{ Visible bool }

func (*RawVisibilityEvent) rawEvent() {}

// DisplayState is how a window is shown.
type DisplayState uint8

const (
	// DisplayStateUnknown means the platform cannot read the state.
	DisplayStateUnknown DisplayState = iota
	// DisplayStateNormal identifies a restored window.
	DisplayStateNormal
	// DisplayStateMinimized identifies an iconified window.
	DisplayStateMinimized
	// DisplayStateMaximized identifies a maximized window.
	DisplayStateMaximized
	// DisplayStateFullscreen identifies a fullscreen window.
	DisplayStateFullscreen
)

// String returns the display state name.
func (s DisplayState) String() string {
	names := [...]string{"unknown", "normal", "minimized", "maximized", "fullscreen"}
	if int(s) >= len(names) {
		return "DisplayState(?)"
	}
	return names[s]
}

// DisplayFlags holds simultaneous native window state flags.
type DisplayFlags uint8

const (
	// DisplayMinimized indicates native minimization.
	DisplayMinimized DisplayFlags = 1 << iota
	// DisplayMaximized indicates native maximization.
	DisplayMaximized
	// DisplayFullscreen indicates native fullscreen mode.
	DisplayFullscreen
)

// DisplayStateOf resolves a readable snapshot. Minimization takes precedence
// over fullscreen, and fullscreen takes precedence over maximization.
func DisplayStateOf(flags DisplayFlags) DisplayState {
	switch {
	case flags&DisplayMinimized != 0:
		return DisplayStateMinimized
	case flags&DisplayFullscreen != 0:
		return DisplayStateFullscreen
	case flags&DisplayMaximized != 0:
		return DisplayStateMaximized
	default:
		return DisplayStateNormal
	}
}

// RawWindowStateEvent snapshots the window frame on the platform thread.
// Position is in logical screen coordinates when PositionKnown is true.
type RawWindowStateEvent struct {
	State         DisplayState
	Position      geom.Point
	PositionKnown bool
}

func (*RawWindowStateEvent) rawEvent() {}

// RawOcclusionEvent reports whether the OS completely obscures the window.
// Platforms without an occlusion signal omit this event.
type RawOcclusionEvent struct{ Occluded bool }

func (*RawOcclusionEvent) rawEvent() {}

// RawCapsChangeEvent reports that the capabilities of the window changed while
// it was open, for example when the desktop's Global Menu registrar started or
// stopped. The app reads [CapsOf] again.
type RawCapsChangeEvent struct{}

func (*RawCapsChangeEvent) rawEvent() {}

// RawTraySupportEvent reports that the system tray became available or went
// away. It belongs to no window.
type RawTraySupportEvent struct{ Supported bool }

func (*RawTraySupportEvent) rawEvent() {}

// RawQuitRequestEvent reports that the OS asks the app to quit, such as
// Cmd+Q on macOS or a Windows session ending. It belongs to no window. The
// app decides; by default it quits.
type RawQuitRequestEvent struct{}

func (*RawQuitRequestEvent) rawEvent() {}

// RawDisplayLostEvent reports that the connection to the display server is
// gone (X11 or Wayland read error or hangup). It belongs to no window. By
// default the app quits.
type RawDisplayLostEvent struct{}

func (*RawDisplayLostEvent) rawEvent() {}

// RawColorSchemeEvent reports a change to the host color preference.
type RawColorSchemeEvent struct{ Scheme event.ColorScheme }

func (*RawColorSchemeEvent) rawEvent() {}

// RawThemeEvent reports a change to the host's OS theme snapshot (system color
// scheme, accent color, and accessibility preferences).
type RawThemeEvent struct{ Theme theme.Theme }

func (*RawThemeEvent) rawEvent() {}

// RawBackdropActiveEvent reports a change in whether the host's native translucent
// backdrop is currently active.
type RawBackdropActiveEvent struct{ Active bool }

func (*RawBackdropActiveEvent) rawEvent() {}

// RawClipboardEvent delivers clipboard text to the focused target.
type RawClipboardEvent struct{ Content string }

func (*RawClipboardEvent) rawEvent() {}
