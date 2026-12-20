package term

import (
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/scheduler"
	internalclip "github.com/masterkeysrd/kite/internal/clipboard"
	"github.com/masterkeysrd/kite/internal/term/runtime"
	"github.com/masterkeysrd/kite/internal/term/terminal"
	"github.com/masterkeysrd/kite/term/backend"
)

// App runs the event loop and renders the mounted document;
// it is the terminal's application and host.
type App = runtime.Terminal

// Options holds the underlying app configuration.
type Options = runtime.Options

// MouseMode selects the level of mouse reporting.
type MouseMode = runtime.MouseMode

// Timer is a scheduled app timer.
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

// Clipboard is the W3C asynchronous clipboard of the terminal host.
type Clipboard = terminal.Clipboard

// ClipboardProvider is the raw clipboard behind a [Clipboard]. The default
// is the terminal's OSC 52 link, which keeps text/plain only.
type ClipboardProvider = terminal.ClipboardProvider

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

// AppOption configures an app before it starts.
type AppOption func(*config)

// New constructs an app for b. Options apply in order; nil options are ignored.
func New(b Backend, opts ...AppOption) *App {
	var cfg config
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}

	app := runtime.New(b, cfg.opts)
	if cfg.hasMouseMode {
		app.SetMouseMode(cfg.mouseMode)
	}

	return app
}

// WithOptions replaces the app options without changing the mouse mode.
// Pass it first to use opts as a base for subsequent options.
func WithOptions(opts Options) AppOption {
	return func(cfg *config) {
		cfg.opts = opts
	}
}

// WithMouseMode selects which mouse events the terminal reports.
func WithMouseMode(mode MouseMode) AppOption {
	return func(cfg *config) {
		cfg.mouseMode = mode
		cfg.hasMouseMode = true
	}
}

// WithClipboard selects the clipboard provider behind the terminal's
// [Clipboard].
func WithClipboard(cb ClipboardProvider) AppOption {
	return func(cfg *config) {
		cfg.opts.Clipboard = cb
	}
}

// WithStrictClipboard applies the W3C permission model to the terminal's
// [Clipboard]. The terminal must have focus, reads and writes need transient
// user activation, and clipboardchange needs sticky activation. The default
// trusts the terminal application and grants every call.
func WithStrictClipboard(strict bool) AppOption {
	return func(cfg *config) {
		cfg.opts.ClipboardPolicy = internalclip.Policy{Strict: strict}
	}
}

// WithInline selects inline rendering instead of the alternate screen.
func WithInline(enabled bool) AppOption {
	return func(cfg *config) {
		cfg.opts.Inline = enabled
	}
}

// WithProfiler enables or disables frame profiling at startup.
func WithProfiler(enabled bool) AppOption {
	return func(cfg *config) {
		cfg.opts.Profiler = enabled
	}
}

// WithClock selects the time source for frame scheduling.
func WithClock(clk Clock) AppOption {
	return func(cfg *config) {
		cfg.opts.Clock = clk
	}
}

// WithShutdownTimeout sets the shutdown timeout for pending work.
func WithShutdownTimeout(d time.Duration) AppOption {
	return func(cfg *config) {
		cfg.opts.ShutdownTimeout = d
	}
}

// WithWorkers sets the size of the background worker pool.
func WithWorkers(n int) AppOption {
	return func(cfg *config) {
		cfg.opts.NumWorkers = n
	}
}

type KeyEvent = event.KeyEvent
type MouseEvent = event.MouseEvent
type PointerEvent = event.PointerEvent
type DragEvent = event.DragEvent
type PointerType = event.PointerType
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
