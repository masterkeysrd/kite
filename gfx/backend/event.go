package backend

import (
	"github.com/masterkeysrd/kite/core/composition"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/core/theme"
)

// RawEvent is a fact a backend reports: host input, window lifecycle and
// state, appearance and system changes. Window events go to the window's
// [Inbox]; [Backend.PollEvents] returns only the app events
// ([RawQuitRequestEvent], [RawDisplayLostEvent], [RawTraySupportEvent] and
// [BackendError]). The inbox accepts [WindowError] for a local failure and
// [BackendError] for a fatal failure. All events are pointers to types in
// this package.
type RawEvent interface{ rawEvent() }

// Inbox receives the events of one window. The backend calls Post on the
// platform thread, inside OS callbacks and modal loops included, and from the
// window's backend for [RawBeginFrameEvent]. Post never blocks, and the
// events of one window arrive in the order the OS produced them. An Inbox is
// safe for concurrent use.
type Inbox interface {
	Post(RawEvent)
}

// RawMouseEvent describes motion, a button transition, or wheel movement in
// logical window units. Action defaults to [mouse.ActionDown]. Only
// [mouse.ActionWheel] uses DeltaX and DeltaY.
type RawMouseEvent struct {
	X, Y, DeltaX, DeltaY float32
	Button               mouse.Button
	Action               mouse.Action
	Mod                  key.Mod
}

func (*RawMouseEvent) rawEvent() {}

// RawKeyEvent reports a logical key press or release.
type RawKeyEvent struct {
	key.Key
	Up bool
	// IsComposing marks a key consumed by the input method.
	IsComposing bool
}

func (*RawKeyEvent) rawEvent() {}

// CompositionPhase identifies a transition in an input method session.
type CompositionPhase uint8

const (
	// CompositionStart begins a session.
	CompositionStart CompositionPhase = iota
	// CompositionUpdate replaces the provisional text.
	CompositionUpdate
	// CompositionEnd commits the session or cancels it with an empty Commit.
	CompositionEnd
)

// RawCompositionEvent reports one IME transition. Cursor and clause ranges
// use UTF-8 byte offsets into Preedit. Do not mutate Clauses after posting.
// CursorHidden asks the text control not to draw its caret while composing.
type RawCompositionEvent struct {
	Phase        CompositionPhase
	Preedit      string
	Cursor       int
	Clauses      []composition.Clause
	Commit       string
	CursorHidden bool
}

func (*RawCompositionEvent) rawEvent() {}

// RawPasteEvent delivers pasted text, never IME commits.
type RawPasteEvent struct{ Text string }

func (*RawPasteEvent) rawEvent() {}

// RawFocusEvent reports whether the host has focus.
type RawFocusEvent struct{ Focused bool }

func (*RawFocusEvent) rawEvent() {}

// RawResizeEvent reports viewport dimensions in logical window units and the
// device pixels per logical unit.
type RawResizeEvent struct{ Width, Height, Scale float32 }

func (*RawResizeEvent) rawEvent() {}

// RawBeginFrameEvent permits one frame. Repaint requests a frame even when
// the document is clean. The window can revoke permission before BeginFrame.
type RawBeginFrameEvent struct{ Repaint bool }

func (*RawBeginFrameEvent) rawEvent() {}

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

// RawCapsChangeEvent carries the complete window capability snapshot. The
// backend publishes it before posting. Consumers use Caps because a later
// change may already be visible through [Window.Capabilities].
type RawCapsChangeEvent struct{ Caps Caps }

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

// RawThemeEvent reports a change to the host's OS theme snapshot (system color
// scheme, accent color, and accessibility preferences).
type RawThemeEvent struct{ Theme theme.Theme }

func (*RawThemeEvent) rawEvent() {}

// RawBackdropActiveEvent reports a change in whether the host's native translucent
// backdrop is currently active.
type RawBackdropActiveEvent struct{ Active bool }

func (*RawBackdropActiveEvent) rawEvent() {}

// DropPhase identifies a transition of a drag that came from outside the app.
type DropPhase uint8

const (
	// DropEnter reports that an external drag entered the window.
	DropEnter DropPhase = iota
	// DropOver reports that an external drag moved over the window.
	DropOver
	// DropLeave reports that an external drag left without dropping.
	DropLeave
	// DropPerform reports that the user released the drag onto the window.
	DropPerform
)

// DroppedFile describes one file of an external drag. A native drop sets Path
// and leaves Data empty so the file is read lazily; a browser or headless
// drop carries the payload in Data.
type DroppedFile struct {
	// Name is the file name, such as "photo.png".
	Name string
	// Type is the optional MIME type, such as "image/png".
	Type string
	// Data is the in-memory payload used when Path is empty.
	Data []byte
	// Path is the OS file system path of a native drop.
	Path string
}

// RawDropEvent reports a drag from outside the app (files from the desktop)
// over the window. Position is in logical window units. Files is set on
// [DropPerform] and may carry metadata on [DropEnter] and [DropOver].
type RawDropEvent struct {
	Phase    DropPhase
	Position geom.Point
	Files    []DroppedFile
}

func (*RawDropEvent) rawEvent() {}
