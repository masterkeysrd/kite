package backend

import (
	"sync"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/ports/tui/style"
)

// RawBracketedPaste is the backend representation of a bracketed-paste
// sequence (ESC[200~ … ESC[201~).
type RawBracketedPaste struct {
	Text string
}

func (RawBracketedPaste) isRawEvent() {}

// RawOscEvent is a raw OSC sequence.
type RawOscEvent struct {
	Code int
	Data string
}

func (RawOscEvent) isRawEvent() {}

// RawUnknownEvent is a catch-all for backend event that the engine does not
// recognize or handle explicitly.
type RawUnknownEvent struct {
	Payload any
}

func (RawUnknownEvent) isRawEvent() {}

type RawClipboardEvent struct {
	Selection rune // e.g. 0 = primary, 1 = secondary, 2 = clipboard
	Content   string
}

func (RawClipboardEvent) isRawEvent() {}

// --- Raw backend event ------------------------------------------------------

// RawEvent is the interface implemented by all raw backend-level input event.
// It is processed by the Synthesizer to produce high-level structured event.
type RawEvent interface {
	isRawEvent()
}

// RawMouseEvent is the backend representation of a mouse action.
type RawMouseEvent struct {
	X, Y   int
	Button event.MouseButton
	Up     bool // true for button-release
	Move   bool // true when no button change (motion)
	DeltaX int  // wheel
	DeltaY int  // wheel
	Mod    event.Modifiers
}

func (*RawMouseEvent) isRawEvent() {}

var rawMouseEventPool = sync.Pool{
	New: func() any {
		return &RawMouseEvent{}
	},
}

func AcquireRawMouseEvent() *RawMouseEvent {
	return rawMouseEventPool.Get().(*RawMouseEvent)
}

func ReleaseRawMouseEvent(e *RawMouseEvent) {
	*e = RawMouseEvent{}
	rawMouseEventPool.Put(e)
}

// RawKeyEvent is the backend representation of a key press or release.
type RawKeyEvent struct {
	key.Key
	Up bool // true for key-release
}

func (RawKeyEvent) isRawEvent() {}

type RawColorSchemeEvent struct{ Scheme style.ColorScheme }

func (RawColorSchemeEvent) isRawEvent() {}

var _ RawEvent = (*RawColorSchemeEvent)(nil)

// RawResizeEvent is the backend representation of a terminal resize.
type RawResizeEvent struct {
	Width, Height int
}

func (RawResizeEvent) isRawEvent() {}

// RawFocusInEvent is the backend representation of terminal focus gained.
type RawFocusInEvent struct{}

func (RawFocusInEvent) isRawEvent() {}

// RawFocusOutEvent is the backend representation of terminal focus lost.
type RawFocusOutEvent struct{}

func (RawFocusOutEvent) isRawEvent() {}

// RawProgramStatusSupportEvent is the backend representation of a confirmation
// that the terminal supports the Program Status Protocol (OSC 7501).
type RawProgramStatusSupportEvent struct{}

func (RawProgramStatusSupportEvent) isRawEvent() {}

const (
	UnknownClipboard = 0   // An unknown or unsupported clipboard type.
	SystemClipboard  = 'c' // The system clipboard (e.g. Ctrl+C/Ctrl+V).
	PrimaryClipboard = 'p' // The primary selection (e.g. mouse selection on Linux).
)
