package host

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/gfx/backend"
)

// ErrUnsupportedPlatform is returned when a native windowing backend is not
// implemented for the current operating system.
var ErrUnsupportedPlatform = errors.New(
	"gfx/platform: native windowing not yet implemented on this OS",
)

// State is the input to [New]: every fact a [Host] holds, supplied directly so
// tests never touch the process environment or open a display.
type State struct {
	Env    Environment
	Traits backend.Traits
	App    Config
	// Backend replaces the native windowing layer with an in-process one. It
	// is nil for real hosts.
	Backend *Backend
}

// Backend is an in-process replacement for the native windowing layer and GPU
// driver, used by test harnesses. A Host built with one selects it exactly
// like it would a native backend: windows opened through [Host.OpenApp] are
// resolved by [Host.PrepareWindow] first.
type Backend struct {
	// App is the platform event loop with its texture sink; its windows
	// present display lists. Required.
	App backend.Backend
}

// Host holds the process-lifetime inputs to window creation: the environment
// snapshot, platform traits and the resolved app-level settings. Backend
// capabilities are per window, so the host does not hold them: callers pass the
// capabilities of the surface they resolve. It is safe for concurrent use.
type Host struct {
	env     Environment
	traits  backend.Traits
	app     AppResolved
	backend *Backend

	mu       sync.Mutex
	warnings []Warning
	debugOut io.Writer
}

// Open captures the process environment, resolves cfg against it with the
// precedence explicit config field > environment variable > auto-detect, and
// returns the Host. Explicit values that are invalid return an error; invalid
// environment values become warnings and fall back to auto. Open does not
// connect to a display.
func Open(cfg Config) (*Host, error) {
	env := CaptureEnvironment()
	return New(State{Env: env, Traits: traitsFor(env), App: cfg})
}

// OpenBackend is like [Open] but replaces the native windowing layer with b.
// It is the entry point for in-process backends such as test fakes.
func OpenBackend(cfg Config, b *Backend) (*Host, error) {
	env := CaptureEnvironment()
	return New(State{Env: env, Traits: traitsFor(env), App: cfg, Backend: b})
}

// New builds a Host from explicit state, resolving st.App against st.Env.
func New(st State) (*Host, error) {
	if st.Backend != nil && st.Backend.App == nil {
		return nil, errors.New("gfx: Backend.App is required")
	}
	app, err := resolveApp(st.Env, st.Traits, st.App)
	if err != nil {
		return nil, err
	}
	return &Host{
		env:     st.Env,
		traits:  st.Traits,
		app:     app,
		backend: st.Backend,
	}, nil
}

// Backend returns the injected in-process backend, or nil when the Host opens
// native windows.
func (h *Host) Backend() *Backend { return h.backend }

// Environment returns the captured environment snapshot.
func (h *Host) Environment() Environment { return h.env }

// Traits returns the platform conventions recorded at open time.
func (h *Host) Traits() backend.Traits { return h.traits }

// Resolved returns the resolved app-level settings.
func (h *Host) Resolved() AppResolved { return h.app }

// SetDebugOutput sets where the host writes diagnostics when debug is on. The
// current resolved config is written immediately.
func (h *Host) SetDebugOutput(w io.Writer) {
	if w == nil || !h.app.Debug.Value {
		return
	}
	h.mu.Lock()
	h.debugOut = w
	h.mu.Unlock()
	_, _ = io.WriteString(w, h.app.String())
}

// Warnings returns the app-level warnings followed by every distinct warning
// recorded while opening surfaces.
func (h *Host) Warnings() []Warning {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := append([]Warning(nil), h.app.Warnings...)
	return append(out, h.warnings...)
}

// Warn records a warning for field, deduplicated like the warnings produced
// while resolving surfaces. Live setters use it to report operations the
// backend cannot perform.
func (h *Host) Warn(field, message string) {
	h.record([]Warning{{Field: field, Message: message}})
}

func (h *Host) record(ws []Warning) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, w := range ws {
		if containsWarning(h.warnings, w) {
			continue
		}
		h.warnings = append(h.warnings, w)
		if h.debugOut != nil {
			_, _ = fmt.Fprintf(h.debugOut, "gfx: warning: %s\n", w)
		}
	}
}

func containsWarning(ws []Warning, w Warning) bool {
	return slices.Contains(ws, w)
}

// PrepareWindow resolves opts against the host and returns the options a
// backend should open: the environment snapshot and the resolved Linux
// display backend and Wayland decoration are filled in. Capability fallbacks
// are reported as warnings and recorded, not applied: the backend applies its
// own per-window fallbacks.
func (h *Host) PrepareWindow(opts backend.WindowOptions) (backend.WindowOptions, []Warning, error) {
	res, warns, err := h.Resolve(SpecFromOptions(opts))
	if err != nil {
		return opts, nil, err
	}
	h.record(warns)
	opts.Env = h.env
	opts.Linux.DisplayBackend = res.DisplayBackend
	opts.Linux.WaylandDecoration = res.WaylandDecoration
	return opts, warns, nil
}

// appOptions is everything the host hands the platform when it starts an app:
// what the app asked for ([backend.StartOptions]) plus the host's own
// resolved configuration.
type appOptions struct {
	backend.StartOptions
	// DisplayBackend is the resolved Linux display server.
	DisplayBackend backend.LinuxDisplayBackend
	// Env is the process environment snapshot backends consult.
	Env backend.Environment
	// GPU selects the GPU driver the app renders with.
	GPU backend.GPUOptions
}

// OpenApp returns a shared application loop that is not started yet: call
// [App.Start] before creating windows. Windows created through the returned
// app are prepared with [Host.PrepareWindow] automatically. teardown, when
// non-nil, runs once when the app finishes (after its loop ends, or on
// [App.Close]) and before the GPU driver closes; callers close their windows
// there.
func (h *Host) OpenApp(teardown func()) *App {
	app := &App{h: h, teardown: teardown}
	if h.backend != nil {
		app.win = h.backend.App
		app.up = h.backend.App
	}
	return app
}

// start opens the platform application loop and the GPU driver, from what the
// app asked for and the host's own configuration.
func (h *Host) start(app *App, start backend.StartOptions) error {
	if h.backend != nil {
		return h.backend.App.Start(start)
	}
	opts := appOptions{
		StartOptions:   start,
		DisplayBackend: h.app.DisplayBackend.Value,
		Env:            h.env,
		GPU: backend.GPUOptions{
			Driver:     h.app.Driver.Value,
			Validation: h.app.GPUValidation.Value,
		},
	}
	r := newRenderer()
	win, err := openApp(opts, r)
	if err != nil {
		return err
	}
	drv, open, err := openGPU(opts.GPU)
	if err != nil {
		return err
	}
	r.bind(drv, open)
	app.win, app.r = win, r
	return nil
}
