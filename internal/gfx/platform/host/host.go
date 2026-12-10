package host

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu"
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
	Traits platform.Traits
	// Caps is the backend capability set. It only takes effect when
	// CapsKnown is true.
	Caps      platform.Caps
	CapsKnown bool
	App       Config
	// Backend replaces the native windowing layer with an in-process one. It
	// is nil for real hosts.
	Backend *Backend
}

// Backend is an in-process replacement for the native windowing layer and GPU
// device, used by test harnesses. A Host built with one selects it exactly
// like it would a native backend: windows opened through [Host.OpenApp] are
// resolved by [Host.PrepareWindow] first.
type Backend struct {
	// App is the platform event loop. Required.
	App platform.App
	// Driver is the shared GPU driver. When nil, windows use a no-op driver.
	Driver gpu.Driver
	// OpenSurface creates the presentation surface of one window. When nil,
	// windows use a no-op surface.
	OpenSurface func(platform.Window) (gpu.Surface, error)
}

// Host holds the process-lifetime inputs to window creation: the environment
// snapshot, platform traits, backend capabilities and the resolved app-level
// settings. It is safe for concurrent use.
type Host struct {
	env       Environment
	traits    platform.Traits
	caps      platform.Caps
	capsKnown bool
	app       AppResolved
	backend   *Backend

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
		env:       st.Env,
		traits:    st.Traits,
		caps:      st.Caps,
		capsKnown: st.CapsKnown,
		app:       app,
		backend:   st.Backend,
	}, nil
}

// Backend returns the injected in-process backend, or nil when the Host opens
// native windows.
func (h *Host) Backend() *Backend { return h.backend }

// Environment returns the captured environment snapshot.
func (h *Host) Environment() Environment { return h.env }

// Traits returns the platform conventions recorded at open time.
func (h *Host) Traits() platform.Traits { return h.traits }

// Resolved returns the resolved app-level settings.
func (h *Host) Resolved() AppResolved { return h.app }

// Caps returns the recorded backend capabilities and whether they are known.
func (h *Host) Caps() (platform.Caps, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.caps, h.capsKnown
}

// RecordCaps records the capabilities of the connected backend. Only the
// first call has an effect.
func (h *Host) RecordCaps(c platform.Caps) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.capsKnown {
		h.caps, h.capsKnown = c, true
	}
}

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
func (h *Host) PrepareWindow(opts platform.WindowOptions) (platform.WindowOptions, []Warning, error) {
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

// OpenApp opens a shared native application loop. Windows opened through the
// returned app are prepared with [Host.PrepareWindow] automatically.
func (h *Host) OpenApp(opts platform.AppOptions) (platform.App, error) {
	opts.Env = h.env
	opts.DisplayBackend = h.app.DisplayBackend.Value
	var app platform.App
	if h.backend != nil {
		app = h.backend.App
	} else {
		var err error
		if app, err = openApp(opts); err != nil {
			return nil, err
		}
	}
	return &hostApp{App: app, h: h}, nil
}

func (h *Host) noteOpened(win platform.Window, opts platform.WindowOptions) {
	if opts.Role == platform.WindowRoleNormal && !opts.NonActivating {
		h.RecordCaps(platform.CapsOf(win))
	}
}

type hostApp struct {
	platform.App
	h *Host
}

var _ platform.App = (*hostApp)(nil)

func (a *hostApp) OpenWindow(opts platform.WindowOptions, handler platform.Handler) (platform.Window, error) {
	prepared, _, err := a.h.PrepareWindow(opts)
	if err != nil {
		return nil, err
	}
	win, err := a.App.OpenWindow(prepared, handler)
	if err != nil {
		return nil, err
	}
	a.h.noteOpened(win, prepared)
	return win, nil
}
