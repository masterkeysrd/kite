package event

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/theme"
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

// RawVisibility reports whether the window is shown.
type RawVisibility struct{ Visible bool }

func (*RawVisibility) rawInput() {}

// RawOcclusion reports complete occlusion independently of showing.
type RawOcclusion struct{ Occluded bool }

func (*RawOcclusion) rawInput() {}

// DisplayState is the port-neutral display mode of a window.
type DisplayState uint8

const (
	// DisplayUnknown means the platform cannot read the mode.
	DisplayUnknown DisplayState = iota
	// DisplayNormal denotes a restored window.
	DisplayNormal
	// DisplayMinimized hides the document independently of occlusion.
	DisplayMinimized
	// DisplayMaximized denotes a maximized window.
	DisplayMaximized
	// DisplayFullscreen denotes a fullscreen window.
	DisplayFullscreen
)

// RawWindowState carries the platform frame snapshot.
type RawWindowState struct {
	State         DisplayState
	Position      geom.Point
	PositionKnown bool
}

func (*RawWindowState) rawInput() {}

// RawResize reports logical viewport dimensions and device scale.
type RawResize struct{ Width, Height, Scale float32 }

func (*RawResize) rawInput() {}

// RawColorScheme reports a change to the host color preference.
type RawColorScheme struct{ Scheme event.ColorScheme }

func (*RawColorScheme) rawInput() {}

// RawTheme reports a change to the host's OS theme snapshot (system color
// scheme, accent color, and accessibility preferences).
type RawTheme struct{ Theme theme.Theme }

func (*RawTheme) rawInput() {}

// RawBackdropActive reports a change in whether the host's native translucent
// backdrop is currently active.
type RawBackdropActive struct{ Active bool }

func (*RawBackdropActive) rawInput() {}

// RawBackdrop pairs native activation with the effective material.
type RawBackdrop struct {
	Active   bool
	Material theme.Backdrop
}

func (*RawBackdrop) rawInput() {}

// RawClipboard delivers clipboard text to the focused target.
type RawClipboard struct{ Content string }

func (*RawClipboard) rawInput() {}
