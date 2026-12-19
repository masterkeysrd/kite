package term

import (
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/internal/term/runtime"
	"github.com/masterkeysrd/kite/internal/term/terminal"
	"github.com/masterkeysrd/kite/term/backend"
)

// Engine runs the event loop and renders the mounted document.
type Engine = runtime.Terminal

// Options holds the underlying engine configuration.
type Options = runtime.Options

// MouseMode selects the level of mouse reporting.
type MouseMode = runtime.MouseMode

// Timer is a scheduled engine timer.
type Timer = runtime.Timer

// Scheduler queues background and main-thread work.
type Scheduler = scheduler.Scheduler

// Clock supplies time for frame scheduling.
type Clock = runtime.Clock

// Backend supplies terminal input and receives rendered frames.
type Backend = backend.Backend

// Document is the root of the logical DOM tree.
type Document = dom.Document

// Terminal exposes host services to a document.
type Terminal = terminal.Terminal

// Clipboard provides asynchronous access to text and MIME-typed data.
type Clipboard = terminal.Clipboard

const (
	// MouseModeOff disables mouse reporting.
	MouseModeOff = runtime.MouseModeOff
	// MouseModeClick reports clicks only.
	MouseModeClick = runtime.MouseModeClick
	// MouseModeDrag reports clicks and motion while a button is held (default).
	MouseModeDrag = runtime.MouseModeDrag
	// MouseModeTrack reports all mouse motion, including hover.
	MouseModeTrack = runtime.MouseModeTrack
)

// RealClock returns a clock backed by the standard library.
func RealClock() Clock {
	return runtime.RealClock()
}

type config struct {
	opts         Options
	mouseMode    MouseMode
	hasMouseMode bool
}

// EngineOption configures an engine before it starts.
type EngineOption func(*config)

// New constructs an engine for b. Options apply in order; nil options are ignored.
func New(b Backend, opts ...EngineOption) *Engine {
	var cfg config
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	eng := runtime.New(b, cfg.opts)
	if cfg.hasMouseMode {
		eng.SetMouseMode(cfg.mouseMode)
	}

	return eng
}

// WithOptions replaces the engine options without changing the mouse mode.
// Pass it first to use opts as a base for subsequent options.
func WithOptions(opts Options) EngineOption {
	return func(cfg *config) {
		cfg.opts = opts
	}
}

// WithMouseMode selects which mouse events the terminal reports.
func WithMouseMode(mode MouseMode) EngineOption {
	return func(cfg *config) {
		cfg.mouseMode = mode
		cfg.hasMouseMode = true
	}
}

// WithClipboard selects the clipboard provider used by the document.
func WithClipboard(cb Clipboard) EngineOption {
	return func(cfg *config) {
		cfg.opts.Clipboard = cb
	}
}

// WithInline selects inline rendering instead of the alternate screen.
func WithInline(enabled bool) EngineOption {
	return func(cfg *config) {
		cfg.opts.Inline = enabled
	}
}

// WithProfiler enables or disables frame profiling at startup.
func WithProfiler(enabled bool) EngineOption {
	return func(cfg *config) {
		cfg.opts.Profiler = enabled
	}
}

// WithClock selects the time source for frame scheduling.
func WithClock(clk Clock) EngineOption {
	return func(cfg *config) {
		cfg.opts.Clock = clk
	}
}

// WithShutdownTimeout sets the shutdown timeout for pending work.
func WithShutdownTimeout(d time.Duration) EngineOption {
	return func(cfg *config) {
		cfg.opts.ShutdownTimeout = d
	}
}

// WithWorkers sets the size of the background worker pool.
func WithWorkers(n int) EngineOption {
	return func(cfg *config) {
		cfg.opts.NumWorkers = n
	}
}

type KeyEvent = event.KeyEvent
type MouseEvent = event.MouseEvent
type Rect = geom.Rect
type Key = key.Key

const (
	DefaultWorkers             = runtime.DefaultWorkers
	DefaultMacroTaskBudget     = runtime.DefaultMacroTaskBudget
	DefaultMacroTaskDuration   = runtime.DefaultMacroTaskDuration
	UnlimitedMacroTaskDuration = runtime.UnlimitedMacroTaskDuration
	MinFrameInterval           = runtime.MinFrameInterval
)

var (
	ErrExecUnsupported = runtime.ErrExecUnsupported
	ErrExecBusy        = runtime.ErrExecBusy
)
