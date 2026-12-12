package backend

import (
	"image/color"
	"io"
	"math"
	"unsafe"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/term/style"
)

// Backend is the interface that decouples the paint engine from the terminal
// output target. Implementations vend a Surface for the PaintEngine to draw
// onto and commit the result to the screen.
//
// A Backend must be used from a single goroutine except where individual
// method docs note otherwise. The typical frame loop is:
//
//	surface := backend.BeginFrame()
//	engine.Paint(root, surface)
//	if err := backend.EndFrame(); err != nil { … }
type Backend interface {
	// Start initializes the terminal (e.g., enters alt-screen, enables raw mode).
	// The engine calls Start after configuring the backend and before painting.
	Start() error

	// BeginFrame returns a blank surface for a full-screen frame. The mode is
	// chosen at backend creation, not by the frame method. An inline backend
	// uses its last inline size, or the terminal size before the first inline
	// request. Both frame methods always return a blank surface and never panic.
	BeginFrame() Surface

	// BeginInlineFrame returns a blank surface for an inline frame of size.
	// A full-screen backend ignores size and behaves as BeginFrame. The mode
	// chosen at creation does not change. This method never panics.
	BeginInlineFrame(size geom.CellSize) Surface

	// EndFrame commits the current frame to the output target. It returns
	// an error if the commit fails (e.g., a write error to the terminal).
	EndFrame() error

	// Caps returns the terminal capabilities detected at startup. The
	// returned value is immutable after the backend is started.
	Caps() Caps

	// Events returns a read-only channel of input events from the terminal. The
	// channel is closed when the backend stops.
	Events() <-chan RawEvent

	// Restore unconditionally restores the terminal to its state before the
	// backend was started (exit alt-screen, disable raw mode, show cursor).
	// Restore is safe to call from a signal handler or a deferred panic
	// recovery; it must not block.
	Restore()

	Resize(geom.CellSize)

	// Size returns the current dimensions of the backend's output area.
	Size() geom.CellSize

	// Writer returns the terminal's output writer. Used by terminal extensions
	// to send initialization or protocol-specific sequences.
	Writer() io.Writer

	// ShowCursor sets the cursor visibility.
	ShowCursor(bool)

	// SetCursorPos sets the cursor position.
	SetCursorPos(x, y int)

	// SetCursorShape sets the cursor visual shape.
	SetCursorShape(CursorShape)

	// SetCursorColor sets the terminal hardware cursor color.
	SetCursorColor(color.Color)

	// DumpState writes a debug dump of the backend state to a file.
	DumpState()

	// Clipboard returns the clipboard provider for this backend.
	Clipboard() Clipboard

	// SetTitle sets the terminal window title.
	SetTitle(string)

	// Title returns the current terminal window title.
	Title() string

	// Bell triggers the terminal hardware bell.
	Bell()

	// SetProgressBar updates the terminal window's native progress bar.
	SetProgressBar(state ProgressBarState, percentage int)

	// SetProgramStatus reports the program status to the terminal using OSC 7501.
	// Passing nil clears any current program status on the terminal.
	SetProgramStatus(status *ProgramStatus)

	// SetProgramResume reports the command to resume this process using OSC 7577.
	// Passing nil clears any previously registered resume command.
	SetProgramResume(resume *ProgramResume)

	// SetInline configures the backend to run in inline mode (non-alt-screen,
	// relative cursor, dynamic height) instead of fullscreen mode.
	SetInline(inline bool)

	// Clear clears the visible terminal and scrollback, and resets the inline
	// frame origin to the top of the terminal. Output is ordered before
	// subsequent InsertAbove and EndFrame calls.
	Clear()

	// InsertAbove inserts a rendered cell buffer permanently into the terminal
	// scrollback above the active inline frame.
	InsertAbove(buf *Buffer)
}

// FrameInserter is an optional backend capability for inserts generated while
// preparing a new frame. Unlike InsertAbove, it must not restore the previous
// active frame between inserts. The caller must commit a fresh frame afterward.
type FrameInserter interface {
	InsertAboveForFrame(buf *Buffer)
}

// Suspender is an optional backend capability for temporarily releasing the
// terminal to an interactive subprocess (such as an external editor) and
// restoring UI rendering afterward without closing Events.
type Suspender interface {
	Suspend() error
	Resume() error
}

// ProcessStreams is an optional backend capability exposing the underlying
// input/output streams to inherit when launching a subprocess via ExecProcess.
type ProcessStreams interface {
	ExecIO() (io.Reader, io.Writer, io.Writer)
}

// Clipboard is implemented by objects that provide system clipboard access.
type Clipboard interface {
	// Set stores data into the system clipboard with the given MIME type.
	Set(mime string, data []byte)
	// Request asks the terminal to send the current system clipboard
	// content for the given MIME type. The response is typically
	// delivered asynchronously as a RawEvent.
	Request(mime string)
}

type CursorShape uint8

const (
	CursorBlock CursorShape = iota
	CursorUnderline
	CursorBar
)

// Surface is a drawable region in absolute terminal coordinates. Operations
// discard cells outside Bounds and ignore empty input without panicking.
type Surface interface {
	// Bounds returns the drawable rectangle.
	Bounds() geom.CellRect
	// Clip returns a shared view intersected with r, without moving the origin.
	Clip(r geom.CellRect) Surface
	// Set writes c at (x, y) if the point lies inside Bounds.
	Set(x, y int, c Cell)
	// CellAt returns the cell at (x, y), or a zero cell outside Bounds.
	CellAt(x, y int) Cell
	// Fill writes c throughout the intersection of r and Bounds.
	Fill(r geom.CellRect, c Cell)
	// ReadRow copies the visible part of len(dst) cells starting at p into
	// the start of dst and returns the populated prefix.
	ReadRow(p geom.CellPoint, dst []Cell) []Cell
	// WriteRow writes cells starting at p, skipping clipped source positions.
	WriteRow(p geom.CellPoint, cells []Cell)
}

var _ Surface = (*Buffer)(nil)

// Buffer is a simple implementation of Surface that stores cells in a flat slice.
// It is useful for backends that need to buffer frames before rendering.
type Buffer struct {
	Cells  []Cell
	Width  int
	Height int
}

// NewBuffer allocates a blank buffer. Negative dimensions become zero.
// Frames too large for a signed 32-bit byte count produce an empty buffer.
func NewBuffer(width, height int) *Buffer {
	const maxCells = math.MaxInt32 / int(unsafe.Sizeof(Cell{}))
	width, height = max(0, width), max(0, height)
	if height > maxCells || width > maxCells/max(1, height) {
		return &Buffer{}
	}
	return &Buffer{
		Cells:  make([]Cell, width*height),
		Width:  width,
		Height: height,
	}
}

// Set writes c at (x, y), ignoring coordinates outside Bounds.
func (b *Buffer) Set(x, y int, c Cell) {
	if x < 0 || y < 0 || x >= b.Width || y >= b.Height {
		return
	}
	b.Cells[y*b.Width+x] = c
}

// CellAt returns the cell at (x, y) or a zero cell outside Bounds.
func (b *Buffer) CellAt(x, y int) Cell {
	if x < 0 || y < 0 || x >= b.Width || y >= b.Height {
		return Cell{}
	}
	return b.Cells[y*b.Width+x]
}

// Reset clears the frame without changing its bounds.
func (b *Buffer) Reset() {
	clear(b.Cells)
}

// Resize changes the dimensions of the buffer, reallocating Cells if necessary.
func (b *Buffer) Resize(width, height int) {
	if b.Width == width && b.Height == height {
		return
	}
	b.Width = width
	b.Height = height
	size := width * height
	if cap(b.Cells) >= size {
		b.Cells = b.Cells[:size]
		b.Reset()
	} else {
		b.Cells = make([]Cell, size)
	}
}

// Bounds returns the full drawable area in absolute cell coordinates.
func (b *Buffer) Bounds() geom.CellRect {
	return geom.CellRect{Size: b.Size()}
}

// Size returns the buffer dimensions in cells.
func (b *Buffer) Size() geom.CellSize {
	return geom.CellSize{Width: b.Width, Height: b.Height}
}

type Cell struct {
	Content string
	Fg      color.Color
	Bg      color.Color
	Width   int // number of columns this cell occupies (1 for normal chars, >1 for wide chars)

	// Style is a bitmask of text styles (bold, italic, etc.). The exact
	// styles and their bit values are defined by the backend.
	Style CellStyle
}

type CellStyle uint16

const (
	CellBold CellStyle = 1 << iota
	CellFaint
	CellItalic
	CellUnderline
	CellBlink
	CellReverse
	CellConceal
	CellStrikethrough
)

// MouseSupport describes the level of mouse event support available from the terminal.
type MouseSupport uint8

const (
	// MouseSupportNone means the terminal does not support mouse events.
	MouseSupportNone MouseSupport = iota

	// MouseSupportClick means the terminal supports button-press events only.
	MouseSupportClick

	// MouseSupportDrag means the terminal supports drag events (motion while
	// button held) in addition to click events.
	MouseSupportDrag

	// MouseSupportTrack means the terminal supports full motion tracking
	// (mouse-move events even without a button pressed).
	MouseSupportTrack
)

// MouseModeSetter is an optional backend capability for selecting which mouse
// events the terminal reports, independently of its maximum supported mode.
type MouseModeSetter interface {
	SetMouseMode(MouseSupport)
}

// ClipboardKind identifies a supported clipboard protocol.
type ClipboardKind string

const (
	ClipboardOSC52  ClipboardKind = "osc52"
	ClipboardKitty  ClipboardKind = "kitty"
	ClipboardSystem ClipboardKind = "system"
)

// Caps is a snapshot of the terminal capabilities detected at startup by the
// backend. Consumers (paint engine, widget implementations) should treat Caps
// as read-only after the engine starts.
type Caps struct {
	ColorScheme style.ColorScheme
	// TrueColor reports whether the terminal supports 24-bit RGB color. When
	// false, the paint engine down-samples to the highest supported palette.
	TrueColor bool

	// OSC8Hyperlinks reports whether the terminal understands OSC 8 hyperlink
	// sequences. Anchor widgets suppress link rendering when this is false.
	OSC8Hyperlinks bool

	// Mouse is the highest mouse-tracking mode available. The engine never
	// enables a mode higher than MouseMode config allows; Caps.Mouse reflects
	// what the terminal can do, not what is currently enabled.
	Mouse MouseSupport

	// BracketedPaste reports whether the terminal supports bracketed-paste
	// mode (surrounding pasted text with escape markers).
	BracketedPaste bool

	// Sixel reports whether the terminal can render Sixel pixel graphics.
	Sixel bool

	// KittyGraphics reports whether the terminal supports the Kitty terminal
	// graphics protocol.
	KittyGraphics bool

	// Title reports whether the terminal accepts window-title escape sequences
	// (OSC 0 / OSC 2). engine.SetTitle is a no-op when this is false.
	Title bool

	// Bell reports whether the terminal should respond to the BEL character.
	// engine.Bell is a no-op when this is false.
	Bell bool

	// ProgressBar reports whether the terminal supports native progress bar escape sequences.
	ProgressBar bool

	// ProgramStatus reports whether the terminal supports OSC 7501 Program Status Protocol.
	ProgramStatus bool

	// ProgramResume reports whether the terminal supports OSC 7577 Program Resume Protocol.
	ProgramResume bool

	// Clipboard is the list of supported clipboard protocols.
	Clipboard []ClipboardKind
}
