package backend

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/theme"
)

// RawEvent is host input a backend reports through [Handler.OnInput] before
// the engine turns it into DOM events. The set of implementations is closed:
// only the Raw*Event types of this package satisfy it, and they are always
// delivered as pointers.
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

// RawResizeEvent reports viewport dimensions in logical window units.
type RawResizeEvent struct{ Width, Height float32 }

func (*RawResizeEvent) rawEvent() {}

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
