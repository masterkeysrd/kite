//go:build js && wasm

package web

import (
	"errors"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
	webplat "github.com/masterkeysrd/kite/internal/gfx/platform/web"
	"github.com/masterkeysrd/kite/internal/gfx/present"
)

var errNotStarted = errors.New("web: the backend is not started")

// Backend runs a GFX app in browser canvases. Wake is safe from any
// goroutine; every other method runs on the goroutine that calls PollEvents.
type Backend struct {
	backend.NoCapture
	cfg Config

	mu   sync.Mutex
	app  *webplat.System
	r    *present.Renderer
	once sync.Once
	err  error
}

var _ backend.Backend = (*Backend)(nil)

// New returns a browser backend configured by cfg. It does not touch the
// page; [Backend.Start] does.
func New(cfg Config) (*Backend, error) { return &Backend{cfg: cfg}, nil }

// Traits returns the browser conventions: Ctrl-style shortcuts and the
// generic fallback visuals.
func (*Backend) Traits() backend.Traits {
	return backend.Traits{ShortcutOS: "js", QuitDeadline: backend.DefaultQuitDeadline}
}

func (b *Backend) started() (*webplat.System, *present.Renderer) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.app, b.r
}

// Start opens the browser application and the WebGL driver. It is called
// once, before windows are created.
func (b *Backend) Start(opts backend.StartOptions) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.app != nil {
		return errors.New("web: the backend is already started")
	}
	app := &webplat.System{Canvas: b.cfg.Canvas}
	if err := app.Start(opts); err != nil {
		return err
	}
	r := present.NewRenderer()
	r.BindDevices(openCanvas)
	b.app, b.r = app, r
	return nil
}

// CreateWindow creates a canvas window, hidden, whose events are posted to in.
func (b *Backend) CreateWindow(
	opts backend.WindowOptions,
	in backend.Inbox,
) (backend.Window, error) {
	app, r := b.started()
	if app == nil {
		return nil, errNotStarted
	}
	return r.Compose(app, opts, in)
}

// PollEvents waits until an app event arrives, until passes, or Wake is
// called, then returns the pending app events appended to buf. The zero until
// never waits. A backend that is not started has no events.
func (b *Backend) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
	app, _ := b.started()
	if app == nil {
		return buf
	}
	return app.PollEvents(until, buf)
}

// Wake makes a waiting PollEvents return early, or the next one return at
// once. It is safe from any goroutine and does nothing before Start.
func (b *Backend) Wake() {
	if app, _ := b.started(); app != nil {
		app.Wake()
	}
}

// WindowsClosed reports whether every canvas close has run on the app thread.
func (b *Backend) WindowsClosed() bool {
	_, r := b.started()
	return r == nil || r.WindowsClosed()
}

// Close closes the windows the platform still holds, the swapchains and the
// WebGL driver, once. It is safe to call more than once and before Start.
func (b *Backend) Close() error {
	app, r := b.started()
	if app == nil {
		return nil
	}
	b.once.Do(func() {
		b.err = r.Close()
		app.Close()
	})
	return b.err
}
