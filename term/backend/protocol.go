package backend

// ProgressBarState selects the terminal progress indicator's appearance.
type ProgressBarState uint8

const (
	ProgressBarHide ProgressBarState = iota
	ProgressBarNormal
	ProgressBarError
	ProgressBarIndeterminate
	ProgressBarPaused
)

// ProgramState is the state of a program reported with the Program Status
// Protocol (OSC 7501).
type ProgramState string

const (
	ProgramStateIdle    ProgramState = "idle"
	ProgramStateWorking ProgramState = "working"
	ProgramStateDone    ProgramState = "done"
	ProgramStateBlocked ProgramState = "blocked"
	ProgramStateError   ProgramState = "error"
	ProgramStateClear   ProgramState = "clear"
)

// ProgramStatusKind says what a blocked program is waiting for.
type ProgramStatusKind string

const (
	ProgramStatusKindPermission ProgramStatusKind = "permission"
	ProgramStatusKindQuestion   ProgramStatusKind = "question"
	ProgramStatusKindAuth       ProgramStatusKind = "auth"
)

// ProgramStatus is a report for the Program Status Protocol (OSC 7501).
type ProgramStatus struct {
	// State is the program state. Required.
	State ProgramState
	// ID addresses a record. Empty means the root record.
	ID string
	// App is a stable machine-readable program name.
	App string
	// Kind says what a blocked program waits for. Only used with ProgramStateBlocked.
	Kind ProgramStatusKind
	// Progress is a percentage between 0 and 100.
	Progress int
	// HasProgress reports whether Progress is set.
	HasProgress bool
	// Title is a short human-readable label for the record.
	Title string
	// Message is one human-readable line describing the record.
	Message string
}

// ProgramResume describes the command and working directory used by a
// supporting terminal to restore the process via the Program Resume Protocol
// (OSC 7577) after the terminal restarts.
type ProgramResume struct {
	// Args is the command that resumes the program, starting with a bare
	// command name or absolute path. Required.
	Args []string
	// Dir is the absolute working directory to resume the program in.
	// When empty, the terminal chooses one.
	Dir string
}
