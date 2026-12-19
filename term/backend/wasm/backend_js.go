//go:build js && wasm

package wasm

import (
	"errors"
	"math"
	"sync"
	"sync/atomic"
	"syscall/js"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/style"
)

// Backend renders a Kite terminal app into one focusable HTML canvas.
type Backend struct {
	canvas                 js.Value
	renderer               *renderer
	frame, previous        *Surface
	terminalSize           geom.CellSize
	inline                 bool
	inlineSize             geom.CellSize
	hasInlineSize          bool
	cursor, previousCursor cursorState
	fullRedraw             bool
	mode                   atomic.Uint32
	mouseDown              atomic.Bool
	events                 chan backend.RawEvent
	mu                     sync.Mutex
	closed                 bool
	restore                sync.Once
	listeners              map[string]js.Func
	scheme                 style.ColorScheme
	schemeQuery            js.Value
	schemeListener         *js.Func
	windowUp               js.Func
	hasWindowUp            bool
	clipboard              clipboard
}

var (
	_ backend.Backend         = (*Backend)(nil)
	_ backend.MouseModeSetter = (*Backend)(nil)
)

func defaults() config {
	return config{
		Cols: 80, Rows: 24,
		FontFamily: "'JetBrains Mono', 'Fira Code', ui-monospace, SFMono-Regular, Menlo, monospace",
		FontSizePx: 14, LineHeight: 1.35, PaddingPx: 12,
		DefaultFG: "#e2e8f0", DefaultBG: "#0f172a", CursorColor: "#38bdf8",
	}
}

// New measures the configured font and prepares the canvas for rendering.
func New(canvas js.Value, opts ...Option) (*Backend, error) {
	if canvas.Type() != js.TypeObject {
		return nil, errors.New("wasm: expected an HTML canvas element")
	}
	if canvas.Get("getContext").Type() != js.TypeFunction {
		return nil, errors.New("wasm: canvas has no getContext method")
	}

	c := defaults()
	for _, opt := range opts {
		opt(&c)
	}
	if c.Cols <= 0 || c.Rows <= 0 {
		return nil, errors.New("wasm: grid dimensions must be positive")
	}
	if c.FontFamily == "" || !finitePositive(c.FontSizePx) || !finitePositive(c.LineHeight) {
		return nil, errors.New("wasm: invalid canvas font metrics")
	}
	if c.PaddingPx < 0 || math.IsNaN(c.PaddingPx) || math.IsInf(c.PaddingPx, 0) {
		return nil, errors.New("wasm: invalid canvas padding")
	}

	ctx := canvas.Call("getContext", "2d")
	if !ctx.Truthy() {
		return nil, errors.New("wasm: canvas 2D context unavailable")
	}
	if !canvas.Call("hasAttribute", "tabindex").Bool() {
		canvas.Set("tabIndex", 0)
	}

	b := &Backend{canvas: canvas, renderer: newRenderer(ctx, c), events: make(chan backend.RawEvent, 256)}
	b.clipboard = clipboard{data: make(map[string]string), post: b.post}
	if win := js.Global(); win.Get("matchMedia").Type() == js.TypeFunction {
		b.schemeQuery = win.Call("matchMedia", "(prefers-color-scheme: dark)")
		b.scheme = browserScheme(b.schemeQuery)
	}
	b.cursor.color = c.CursorColor
	b.reset(geom.CellSize{Width: c.Cols, Height: c.Rows})
	return b, nil
}

func finitePositive(x float64) bool {
	return x > 0 && !math.IsInf(x, 1)
}

// Start binds browser input to the event stream.
func (b *Backend) Start() error {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.closed {
		return errors.New("wasm: cannot restart a restored backend")
	}
	if b.listeners == nil {
		b.bindListeners()
	}
	return nil
}

// Restore removes all listeners and closes Events exactly once.
func (b *Backend) Restore() {
	b.restore.Do(func() {
		b.mu.Lock()
		defer b.mu.Unlock()

		for name, fn := range b.listeners {
			b.canvas.Call("removeEventListener", name, fn)
			fn.Release()
		}
		b.listeners = nil
		if fn := b.schemeListener; fn != nil {
			b.schemeQuery.Call("removeEventListener", "change", *fn)
			fn.Release()
			b.schemeListener = nil
		}
		if b.hasWindowUp {
			if win := js.Global(); win.Get("removeEventListener").Type() == js.TypeFunction {
				win.Call("removeEventListener", "mouseup", b.windowUp)
			}
			b.windowUp.Release()
			b.hasWindowUp = false
		}
		b.closed = true
		close(b.events)
	})
}

// Events returns the raw input stream until Restore.
func (b *Backend) Events() <-chan backend.RawEvent {
	return b.events
}

func (b *Backend) post(e backend.RawEvent) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.postLocked(e)
}

func (b *Backend) postLocked(e backend.RawEvent) bool {
	if b.closed {
		return false
	}
	select {
	case b.events <- e:
		return true
	default:
		return false
	}
}

// SetMouseMode switches the level of browser mouse tracking.
func (b *Backend) SetMouseMode(mode backend.MouseSupport) {
	b.mode.Store(uint32(mode))
}

// BeginFrame returns a blank terminal frame, or the last inline size in inline mode.
func (b *Backend) BeginFrame() backend.Surface {
	size := b.Size()
	if b.inline && b.hasInlineSize {
		size = b.inlineSize
	}
	if b.frame == nil || b.frame.Size() != size {
		b.frame = NewSurface(size)
		b.previous = NewSurface(size)
		b.fullRedraw = true
	} else {
		b.frame.Clear()
	}
	return b.frame.grid
}

// BeginInlineFrame returns a blank inline frame. Full-screen backends ignore size.
func (b *Backend) BeginInlineFrame(size geom.CellSize) backend.Surface {
	if b.inline {
		b.inlineSize = size
		b.hasInlineSize = true
	}
	return b.BeginFrame()
}

// EndFrame paints changed cells and commits the cursor overlay.
func (b *Backend) EndFrame() error {
	b.renderer.commit(b.frame, b.previous, b.fullRedraw, b.previousCursor, b.cursor)
	copy(b.previous.grid.Cells, b.frame.grid.Cells)
	b.previousCursor = b.cursor
	b.fullRedraw = false
	return nil
}

func (b *Backend) reset(size geom.CellSize) {
	b.terminalSize = size
	b.frame = NewSurface(size)
	b.previous = NewSurface(size)
	b.renderer.resize(b.canvas, size)
	b.fullRedraw = true
}

// Resize replaces the grid and notifies the app when the size changes.
func (b *Backend) Resize(size geom.CellSize) {
	if size.Width <= 0 || size.Height <= 0 || size == b.Size() {
		return
	}

	b.reset(size)
	b.EndFrame()
	b.post(&backend.RawResizeEvent{
		Width:  size.Width,
		Height: size.Height,
	})
}

// Size returns the current terminal grid size in cells.
func (b *Backend) Size() geom.CellSize {
	return b.terminalSize
}

// Clear erases the canvas and invalidates the committed frame.
func (b *Backend) Clear() {
	b.frame.Clear()
	b.fullRedraw = true
	b.EndFrame()
}
