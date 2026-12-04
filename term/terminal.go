package term

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/term/terminal"
	"github.com/masterkeysrd/kite/term/backend"
)

type ProgressBarState = backend.ProgressBarState
type ProgramState = backend.ProgramState
type ProgramStatusKind = backend.ProgramStatusKind
type ProgramStatus = backend.ProgramStatus
type ProgramResume = backend.ProgramResume

const (
	ProgressBarHide             = backend.ProgressBarHide
	ProgressBarNormal           = backend.ProgressBarNormal
	ProgressBarError            = backend.ProgressBarError
	ProgressBarIndeterminate    = backend.ProgressBarIndeterminate
	ProgressBarPaused           = backend.ProgressBarPaused
	ProgramStateIdle            = backend.ProgramStateIdle
	ProgramStateWorking         = backend.ProgramStateWorking
	ProgramStateDone            = backend.ProgramStateDone
	ProgramStateBlocked         = backend.ProgramStateBlocked
	ProgramStateError           = backend.ProgramStateError
	ProgramStateClear           = backend.ProgramStateClear
	ProgramStatusKindPermission = backend.ProgramStatusKindPermission
	ProgramStatusKindQuestion   = backend.ProgramStatusKindQuestion
	ProgramStatusKindAuth       = backend.ProgramStatusKindAuth
)

type Cursor = terminal.Cursor
type Window = terminal.Window
type ProgramStatusSupportEvent = terminal.ProgramStatusSupportEvent

const EventProgramStatusSupport = terminal.EventProgramStatusSupport

func NewProgramStatusSupportEvent() *ProgramStatusSupportEvent {
	return terminal.NewProgramStatusSupportEvent()
}
func TerminalFrom(doc dom.Document) Terminal { return terminal.FromDocument(doc) }
