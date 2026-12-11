package backend

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/theme"
)

// Event is one thing that happened, tagged with the window it belongs to.
// Every window's events share one stream, in OS order. Window is zero for
// backend-wide events such as [RawTraySupportEvent].
type Event struct {
	Window WindowID
	Raw    RawEvent
}

// RawEvent is a fact a backend reports from [Backend.PollEvents]: host input, window
// lifecycle and state, appearance and system changes. The app turns them into
// DOM events. The set of implementations is closed: only the Raw*Event types
// of this package satisfy it, and they are always delivered as pointers.
type RawEvent interface{ rawEvent() }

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

// RawCloseRequestEvent reports that the user asked to close the window. The
// window stays open until the app calls [Window.Close].
type RawCloseRequestEvent struct{}

func (*RawCloseRequestEvent) rawEvent() {}

// RawVisibilityEvent reports that the window was shown or hidden.
type RawVisibilityEvent struct{ Visible bool }

func (*RawVisibilityEvent) rawEvent() {}

// RawWindowStateEvent reports that the window moved, was maximized, minimized
// or put into fullscreen: the app reads the state again.
type RawWindowStateEvent struct{}

func (*RawWindowStateEvent) rawEvent() {}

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
