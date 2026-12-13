package skyglow

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/present"
)

// ErrUnsupportedPlatform is returned by [Backend.Start] when native windowing
// is not implemented for the current operating system.
var ErrUnsupportedPlatform = errors.New(
	"skyglow: native windowing is not implemented on this OS",
)

var errNotStarted = errors.New("skyglow: the backend is not started")

// platformApp is what a platform application (Cocoa, Win32, Wayland, X11)
// provides, seen through the per-OS adapter: an OS event loop hosting windows.
// Its windows are already wrapped, so they present.
type platformApp interface {
	CreateWindow(opts backend.WindowOptions, in backend.Inbox) (backend.Window, error)
	PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent
	Wake()
}

// appOptions is everything the backend hands the platform when it starts an
// app: what the app asked for plus the backend's own resolved configuration.
type appOptions struct {
	backend.StartOptions
	// DisplayBackend is the resolved Linux display server.
	DisplayBackend backend.LinuxDisplayBackend
	// Env is the process environment snapshot the platform consults.
	Env backend.Environment
}

// Backend runs a GFX app in native windows. Wake and UploadTextures are safe
// from any goroutine; every other method must be called on the thread that
// calls PollEvents, which is the main thread on macOS. One GPU goroutine draws
// every window's frames in order and is the only code that touches the GPU
// driver.
type Backend struct {
	cfg    resolved
	env    backend.Environment
	traits backend.Traits

	mu   sync.Mutex
	app  platformApp
	r    *present.Renderer
	once sync.Once
	err  error
}

var (
	_ backend.Backend     = (*Backend)(nil)
	_ backend.TrayService = (*Backend)(nil)
)

// New returns a native backend configured by cfg. It captures the process
// environment and resolves cfg against it, with the precedence explicit
// config field, then KITE_* environment variable, then auto-detection. An
// invalid explicit value is an error; an invalid environment value is a
// warning (see [Backend.Warnings]) and falls back to auto. New does not
// connect to the display; [Backend.Start] does.
func New(cfg Config) (*Backend, error) {
	env := captureEnvironment()
	traits := traitsFor(env)
	r, err := resolveConfig(env, traits, cfg)
	if err != nil {
		return nil, fmt.Errorf("skyglow: %w", err)
	}
	return &Backend{cfg: r, env: env, traits: traits}, nil
}

// DefaultTraits returns the platform conventions of the running desktop
// without creating a backend. Headless engines use it to follow the
// conventions of the machine they run on.
func DefaultTraits() backend.Traits { return traitsFor(captureEnvironment()) }

// Traits returns the platform conventions of the running desktop.
func (b *Backend) Traits() backend.Traits { return b.traits }

// Warnings returns the settings that were ignored or downgraded while
// resolving the configuration, such as an invalid environment value, each as
// "Field: message".
func (b *Backend) Warnings() []string {
	out := make([]string, 0, len(b.cfg.warnings))
	for _, w := range b.cfg.warnings {
		out = append(out, w.String())
	}
	return out
}

func (b *Backend) started() platformApp {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.app
}

// Start opens the platform application and the GPU driver. It is called once,
// before windows are created. It fails with an error when the display or the
// driver is unavailable.
func (b *Backend) Start(opts backend.StartOptions) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.app != nil {
		return errors.New("skyglow: the backend is already started")
	}
	r := present.NewRenderer()
	app, err := openApp(appOptions{
		StartOptions:   opts,
		DisplayBackend: b.cfg.displayBackend.Value,
		Env:            b.env,
	}, r)
	if err != nil {
		return fmt.Errorf("skyglow: %w", err)
	}
	drv, open, err := openGPU(backend.GPUOptions{
		Driver:     b.cfg.driver.Value,
		Validation: b.cfg.gpuValidation.Value,
	})
	if err != nil {
		if c, ok := app.(interface{ Close() }); ok {
			c.Close()
		}
		return fmt.Errorf("skyglow: %w", err)
	}
	r.Bind(drv, open)
	b.app, b.r = app, r
	return nil
}

// UploadTextures applies pixel updates to the texture pages shared by all
// windows.
func (b *Backend) UploadTextures(uploads []backend.TextureUpload) error {
	b.mu.Lock()
	r := b.r
	b.mu.Unlock()
	if r == nil {
		return errNotStarted
	}
	return r.UploadTextures(uploads)
}

// CreateWindow creates a native window, hidden, whose events are posted to in.
// Linux settings the window leaves on auto inherit the backend's resolved
// display server and Wayland decoration.
func (b *Backend) CreateWindow(
	opts backend.WindowOptions,
	in backend.Inbox,
) (backend.Window, error) {
	app := b.started()
	if app == nil {
		return nil, errNotStarted
	}
	opts.Env = b.env
	if opts.Linux.DisplayBackend == backend.LinuxBackendAuto {
		opts.Linux.DisplayBackend = b.cfg.displayBackend.Value
	}
	if opts.Linux.WaylandDecoration == backend.LinuxDecorAuto {
		opts.Linux.WaylandDecoration = b.cfg.waylandDecoration.Value
	}
	return app.CreateWindow(opts, in)
}

// PollEvents waits until an OS event arrives, until passes, or Wake is called,
// then returns the pending app events appended to buf; window events go to
// their inboxes. The zero until never waits. A backend that is not started has
// no events and returns buf at once.
func (b *Backend) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
	app := b.started()
	if app == nil {
		return buf
	}
	buf = app.PollEvents(until, buf)
	if b.r != nil {
		b.r.Dispatch()
	}
	return buf
}

// Wake makes a waiting PollEvents return early, or the next one return at
// once. It is safe from any goroutine and does nothing before Start.
func (b *Backend) Wake() {
	if app := b.started(); app != nil {
		app.Wake()
	}
}

// SupportsTray reports whether a tray is available right now, as the platform
// reports it. It is false before Start and for a platform that cannot tell.
func (b *Backend) SupportsTray() bool {
	s, ok := b.started().(interface{ SupportsTray() bool })
	return ok && s.SupportsTray()
}

// AddTray adds an item to the system tray and applies the options that are
// set.
func (b *Backend) AddTray(opts backend.TrayOptions) (tray.Tray, error) {
	app := b.started()
	if app == nil {
		return nil, errNotStarted
	}
	var t tray.Tray
	switch p := app.(type) {
	case interface{ OpenTray() (tray.Tray, error) }:
		var err error
		if t, err = p.OpenTray(); err != nil {
			return nil, err
		}
	case backend.TrayService:
		return p.AddTray(opts)
	default:
		return nil, errors.New("skyglow: the platform has no system tray")
	}
	if opts.Icon != nil {
		t.SetIcon(tray.Icon{Image: opts.Icon})
	}
	if opts.Tooltip != "" {
		t.SetTooltip(opts.Tooltip)
	}
	if !opts.Menu.IsEmpty() {
		t.SetMenu(opts.Menu)
	}
	return t, nil
}

// WindowsClosed reports whether every native close has run on the app thread.
func (b *Backend) WindowsClosed() bool {
	return b.r == nil || b.r.WindowsClosed()
}

// Close releases the platform application, the swapchains still open and the
// GPU driver, once. The caller closes its windows first. It is safe to call
// more than once and before Start.
func (b *Backend) Close() error {
	b.mu.Lock()
	app, r := b.app, b.r
	b.mu.Unlock()
	if app == nil {
		return nil
	}
	b.once.Do(func() {
		if r != nil {
			b.err = r.Close()
			r.Dispatch()
		}
		if c, ok := app.(interface{ Close() }); ok {
			c.Close()
		}
	})
	return b.err
}
