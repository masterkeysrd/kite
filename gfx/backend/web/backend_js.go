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
	cfg Config

	mu   sync.Mutex
	app  *webplat.App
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
func (*Backend) Traits() backend.Traits { return backend.Traits{ShortcutOS: "js"} }

func (b *Backend) started() (*webplat.App, *present.Renderer) {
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
	app, err := webplat.OpenApp(opts, b.cfg.Canvas)
	if err != nil {
		return err
	}
	drv, open := openGPU()
	r := present.NewRenderer()
	r.Bind(drv, open)
	b.app, b.r = app, r
	return nil
}

// UploadTextures applies pixel updates to the texture pages shared by all
// windows. Uploads that arrive before the first window draws are kept until
// its canvas exists.
func (b *Backend) UploadTextures(uploads []backend.TextureUpload) error {
	_, r := b.started()
	if r == nil {
		return errNotStarted
	}
	return r.UploadTextures(uploads)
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
	sc := r.NewSwapchain()
	pw, err := app.CreateWindow(opts, in)
	if err != nil {
		return nil, err
	}
	w := &window{Window: pw, Swapchain: sc}
	w.Attach(w, pw.Emit)
	return w, nil
}

// PollEvents waits until an app event arrives, until passes, or Wake is
// called, then returns the pending app events appended to buf. The zero until
// never waits. A backend that is not started has no events.
func (b *Backend) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
	app, _ := b.started()
	if app == nil {
		return buf
	}
	buf = app.PollEvents(until, buf)
	if _, r := b.started(); r != nil {
		r.Dispatch()
	}
	return buf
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
		r.Dispatch()
		app.Close()
	})
	return b.err
}

// window is a canvas window that presents. Embedding the concrete window
// keeps every optional capability it implements.
type window struct {
	*webplat.Window
	*present.Swapchain
}

var _ backend.Window = (*window)(nil)

func (w *window) Show()  { w.NativeChange(present.Show, w.Window) }
func (w *window) Hide()  { w.NativeChange(present.Hide, w.Window) }
func (w *window) Close() { w.NativeChange(present.Close, w.Window) }
