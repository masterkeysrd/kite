package skyglow

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
)

// Config configures the native backend. The zero value auto-detects
// everything.
type Config struct {
	// Driver selects the GPU driver. The zero value lets the platform pick.
	Driver backend.GPUDriver
	// GPUValidation turns on the driver's validation layers.
	GPUValidation backend.Toggle
	// DisplayBackend selects the Linux display server. The zero value
	// prefers Wayland and falls back to X11.
	DisplayBackend backend.LinuxDisplayBackend
	// WaylandDecoration selects how Wayland windows are decorated.
	WaylandDecoration backend.LinuxWaylandDecoration
}

func (c Config) hostConfig() host.Config {
	return host.Config{
		Renderer:    host.RendererConfig{Driver: c.Driver},
		Diagnostics: host.DiagnosticsConfig{GPUValidation: c.GPUValidation},
		Linux: host.LinuxConfig{
			DisplayBackend:    c.DisplayBackend,
			WaylandDecoration: c.WaylandDecoration,
		},
	}
}

// Backend runs a GFX app in native windows. Every method except Wake must be
// called on the thread that calls PollEvents, which is the main thread on
// macOS.
type Backend struct {
	host *host.Host

	mu  sync.Mutex
	app *host.App
}

var (
	_ backend.Backend     = (*Backend)(nil)
	_ backend.TrayService = (*Backend)(nil)
)

var errNotStarted = errors.New("skyglow: the backend is not started")

// New returns a native backend configured by cfg. It captures the process
// environment and resolves cfg against it, with the precedence explicit
// config field, then KITE_* environment variable, then auto-detection. An
// invalid explicit value is an error. New does not connect to the display;
// [Backend.Start] does.
func New(cfg Config) (*Backend, error) {
	h, err := host.Open(cfg.hostConfig())
	if err != nil {
		return nil, fmt.Errorf("skyglow: %w", err)
	}
	return &Backend{host: h}, nil
}

func (b *Backend) started() *host.App {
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
	app := b.host.OpenApp(nil)
	if err := app.Start(opts); err != nil {
		return fmt.Errorf("skyglow: %w", err)
	}
	b.app = app
	return nil
}

// UploadTextures applies pixel updates to the texture pages shared by all
// windows.
func (b *Backend) UploadTextures(uploads []backend.TextureUpload) error {
	app := b.started()
	if app == nil {
		return errNotStarted
	}
	return app.UploadTextures(uploads)
}

// CreateWindow creates a native window, hidden.
func (b *Backend) CreateWindow(opts backend.WindowOptions) (backend.Window, error) {
	app := b.started()
	if app == nil {
		return nil, errNotStarted
	}
	return app.CreateWindow(opts)
}

// PollEvents waits until an OS event arrives, until passes, or Wake is called,
// then returns the pending events appended to buf. The zero until never waits.
// A backend that is not started has no events and returns buf at once.
func (b *Backend) PollEvents(until time.Time, buf []backend.Event) []backend.Event {
	app := b.started()
	if app == nil {
		return buf
	}
	return app.PollEvents(until, buf)
}

// Wake makes a waiting PollEvents return early, or the next one return at
// once. It is safe from any goroutine and does nothing before Start.
func (b *Backend) Wake() {
	if app := b.started(); app != nil {
		app.Wake()
	}
}

// SupportsTray reports whether a tray is available right now.
func (b *Backend) SupportsTray() bool {
	app := b.started()
	return app != nil && app.SupportsTray()
}

// AddTray adds an item to the system tray.
func (b *Backend) AddTray(opts backend.TrayOptions) (tray.Tray, error) {
	app := b.started()
	if app == nil {
		return nil, errNotStarted
	}
	return app.AddTray(opts)
}

// SetModalDelivery sets fn to receive the pending events immediately while an
// OS modal loop keeps PollEvents from returning. It does nothing before Start.
func (b *Backend) SetModalDelivery(fn func([]backend.Event)) {
	if app := b.started(); app != nil {
		app.SetModalDelivery(fn)
	}
}

// Close releases the platform application, the swapchains and the GPU driver.
// It is safe to call more than once and before Start.
func (b *Backend) Close() error {
	app := b.started()
	if app == nil {
		return nil
	}
	return app.Close()
}
