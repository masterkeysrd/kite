//go:build js && wasm

package wasm

import (
	"image/color"
	"io"
	"sync"
	"syscall/js"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/style"
)

type clipboard struct {
	mu   sync.Mutex
	data map[string]string
	post func(backend.RawEvent) bool
}

var _ backend.Clipboard = (*clipboard)(nil)

// Set stores an owned copy without requiring browser clipboard permissions.
func (c *clipboard) Set(mime string, data []byte) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.data[mime] = string(data)
}

// Request delivers the last stored value for this MIME type.
func (c *clipboard) Request(mime string) {
	c.mu.Lock()
	value := c.data[mime]
	c.mu.Unlock()

	c.post(&backend.RawClipboardEvent{Content: value, Selection: backend.SystemClipboard})
}

func browserScheme(query js.Value) style.ColorScheme {
	if !query.Truthy() || query.Get("matches").Type() != js.TypeBoolean {
		return style.ColorSchemeUnknown
	}
	if query.Get("matches").Bool() {
		return style.ColorSchemeDark
	}
	return style.ColorSchemeLight
}

func (b *Backend) updateSchemeLocked(scheme style.ColorScheme) {
	if scheme != b.scheme && b.postLocked(&backend.RawColorSchemeEvent{Scheme: scheme}) {
		b.scheme = scheme
	}
}

// Caps reports canvas drawing, input, title and clipboard support.
func (b *Backend) Caps() backend.Caps {
	b.mu.Lock()
	defer b.mu.Unlock()
	return backend.Caps{
		ColorScheme:    b.scheme,
		TrueColor:      true,
		Mouse:          backend.MouseSupportTrack,
		Title:          true,
		BracketedPaste: true,
		Clipboard:      []backend.ClipboardKind{backend.ClipboardSystem},
	}
}

// Clipboard returns a per-canvas, in-memory clipboard.
func (b *Backend) Clipboard() backend.Clipboard {
	return &b.clipboard
}

// ShowCursor selects whether to draw the cursor on the next commit.
func (b *Backend) ShowCursor(visible bool) {
	b.cursor.visible = visible
}

// SetCursorPos moves the cursor in terminal cell coordinates.
func (b *Backend) SetCursorPos(x, y int) {
	b.cursor.pos = geom.CellPoint{X: x, Y: y}
}

// SetCursorShape selects a block, underline or bar cursor.
func (b *Backend) SetCursorShape(shape backend.CursorShape) {
	b.cursor.shape = shape
}

// SetCursorColor selects a color or restores the configured default with nil.
func (b *Backend) SetCursorColor(c color.Color) {
	b.cursor.color = formatColor(c, b.renderer.config.CursorColor)
}

// SetTitle updates the canvas owner's document title.
func (b *Backend) SetTitle(title string) {
	b.canvas.Get("ownerDocument").Set("title", title)
}

// Title reads the current document title.
func (b *Backend) Title() string {
	return b.canvas.Get("ownerDocument").Get("title").String()
}

// Writer discards terminal control sequences, which canvas does not interpret.
func (b *Backend) Writer() io.Writer {
	return io.Discard
}

// Bell is unsupported on canvas.
func (b *Backend) Bell() {
}

// DumpState does not write to the browser filesystem.
func (b *Backend) DumpState() {
}

// SetProgressBar is unsupported on canvas.
func (b *Backend) SetProgressBar(backend.ProgressBarState, int) {
}

// SetProgramStatus is unsupported on canvas.
func (b *Backend) SetProgramStatus(*backend.ProgramStatus) {
}

// SetProgramResume is unsupported on canvas.
func (b *Backend) SetProgramResume(*backend.ProgramResume) {
}

// SetInline selects the frame mode during backend setup.
func (b *Backend) SetInline(inline bool) {
	b.inline = inline
}

// InsertAbove is unsupported because canvas has no terminal scrollback.
func (b *Backend) InsertAbove(*backend.Buffer) {
}
