package event

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
)

// RawInput carries normalized host input before DOM event synthesis.
type RawInput interface{ rawInput() }

// RawMouse describes motion, a button transition, or wheel movement in logical port units.
type RawMouse struct {
	X, Y, DeltaX, DeltaY float32
	Button               event.MouseButton
	Up, Move             bool
	Mod                  event.Modifiers
}

func (*RawMouse) rawInput() {}

// RawKey reports a logical key press or release.
type RawKey struct {
	key.Key
	Up bool
}

func (*RawKey) rawInput() {}

// RawPaste delivers text pasted by the host.
type RawPaste struct{ Text string }

func (*RawPaste) rawInput() {}

// RawFocusIn reports that the host window gained focus.
type RawFocusIn struct{}

func (*RawFocusIn) rawInput() {}

// RawFocusOut reports that the host window lost focus.
type RawFocusOut struct{}

func (*RawFocusOut) rawInput() {}

// RawResize reports viewport dimensions in logical port units.
type RawResize struct{ Width, Height float32 }

func (*RawResize) rawInput() {}

// RawColorScheme reports a change to the host color preference.
type RawColorScheme struct{ Scheme event.ColorScheme }

func (*RawColorScheme) rawInput() {}

// RawClipboard delivers clipboard text to the focused target.
type RawClipboard struct{ Content string }

func (*RawClipboard) rawInput() {}
