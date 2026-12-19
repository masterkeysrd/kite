package terminal

import (
	"context"
	"os/exec"
	"time"

	"github.com/masterkeysrd/kite/term/backend"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/core/theme"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/term/style"
)

// Cursor provides imperative per-frame control over the terminal's hardware cursor.
type Cursor interface {
	// SetPosition places and shows the hardware cursor at physical terminal-cell coordinates.
	SetPosition(x, y int)
	// SetShape selects the hardware cursor visual shape.
	SetShape(shape style.CursorShape)
	// Hide explicitly hides the hardware cursor for the current frame.
	Hide()
}

// Terminal exposes the host environment attached to a document.
type Terminal interface {
	dom.Host
	// GetComputedStyle returns a copy of n's resolved style, or false if absent.
	// Call on the document loop. It may refresh pending style and layout.
	GetComputedStyle(n dom.Node) (style.Computed, bool)
	// ColorScheme returns the effective scheme after applying the preference.
	ColorScheme() style.ColorScheme
	// SetColorSchemePreference overrides detection until theme.PreferenceSystem is set.
	SetColorSchemePreference(theme.Preference)
	// RequestFrame schedules a frame as soon as the rendering loop allows.
	RequestFrame()
	// RequestAnimationFrame schedules a one-shot callback for the next frame.
	// The returned function cancels a pending callback from any goroutine.
	RequestAnimationFrame(fn func(now time.Time)) (cancel func())
	// ExecProcess suspends the terminal, runs cmd to completion, and resumes rendering.
	ExecProcess(context.Context, *exec.Cmd) error
	// Cursor provides hardware cursor control for the current frame.
	Cursor() Cursor
	// Clipboard returns the host clipboard provider.
	Clipboard() Clipboard
	// Scheduler provides access to the host's task queues.
	Scheduler() Scheduler
	// SetTitle changes the terminal window title.
	SetTitle(title string)
	// Bell rings the terminal bell.
	Bell()
	// SetProgressBar updates the terminal progress indicator.
	SetProgressBar(state backend.ProgressBarState, percentage int)
	// SetProgramStatus reports the program's current status.
	SetProgramStatus(status *backend.ProgramStatus)
	// SetProgramResume configures how the terminal can resume the program.
	SetProgramResume(resume *backend.ProgramResume)
	// IsClosed reports whether the host has shut down.
	IsClosed() bool
}

// Scheduler is the port-neutral task scheduler.
type Scheduler = scheduler.Scheduler

type Clipboard = clipboard.Clipboard

const EventProgramStatusSupport event.EventType = "programstatussupport"

// ProgramStatusSupportEvent is dispatched when the terminal confirms support
// for the Program Status Protocol (OSC 7501). It does not bubble.
type ProgramStatusSupportEvent struct {
	event.BaseEvent
}

// NewProgramStatusSupportEvent creates a new ProgramStatusSupportEvent.
func NewProgramStatusSupportEvent() *ProgramStatusSupportEvent {
	return &ProgramStatusSupportEvent{
		BaseEvent: *event.NewBaseEvent(EventProgramStatusSupport, nil, false),
	}
}

var _ event.Event = (*ProgramStatusSupportEvent)(nil)
var _ event.InternalEvent = (*ProgramStatusSupportEvent)(nil)

func FromDocument(doc dom.Document) Terminal {
	t, _ := dom.HostAs[Terminal](doc)
	return t
}

// SetOnDocument binds the terminal to its document once during setup.
func SetOnDocument(doc dom.Document, t Terminal, services *internaldom.HostLoop) {
	internaldom.BindHost(doc, t, services)
}
