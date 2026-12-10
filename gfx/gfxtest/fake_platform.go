package gfxtest

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// FakePlatform is an in-memory stand-in for the operating system's windowing
// layer. An [gfx.App] built with [NewApp] opens its windows, panels and trays
// on it, so tests can run the whole app lifecycle deterministically and then
// inspect what the app asked the platform to do.
//
//	fp := gfxtest.NewFakePlatform()
//	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
//	app.AddWindow(gfx.WindowConfig{Title: "A"})
//	go app.Run(ctx)
//	win := <-fp.Opened()
//
// Every window supports show, hide, resize and pinning like a panel does.
type FakePlatform struct {
	app *fakeApp
}

// NewFakePlatform returns an empty fake platform.
func NewFakePlatform() *FakePlatform {
	return &FakePlatform{app: &fakeApp{
		wake:    make(chan struct{}, 1),
		opened:  make(chan *FakeWindow, 64),
		running: make(chan struct{}),
		quit:    make(chan struct{}),
	}}
}

// HostAppMenu makes every window opened afterwards report that the OS hosts
// its application menu (like the macOS menu bar) and record it in
// [FakeWindow.AppMenu].
func (p *FakePlatform) HostAppMenu() {
	p.app.mu.Lock()
	p.app.hostAppMenu = true
	p.app.mu.Unlock()
}

// BindTray makes the next tray the app opens use t, for example a
// [tray.MemoryTray] the test keeps a reference to. Without it every opened
// tray is a fresh [tray.MemoryTray].
func (p *FakePlatform) BindTray(t tray.Tray) {
	p.app.mu.Lock()
	p.app.nextTrays = append(p.app.nextTrays, t)
	p.app.mu.Unlock()
}

// Opened receives each window and panel as the app opens it.
func (p *FakePlatform) Opened() <-chan *FakeWindow { return p.app.opened }

// Running is closed once the app has opened and wired every surface and
// entered the platform event loop. Wait on it before calling live setters
// from the test goroutine.
func (p *FakePlatform) Running() <-chan struct{} { return p.app.running }

// Windows returns every window and panel opened so far, in opening order.
func (p *FakePlatform) Windows() []*FakeWindow {
	p.app.mu.Lock()
	defer p.app.mu.Unlock()
	return append([]*FakeWindow(nil), p.app.windows...)
}

// Trays returns every tray opened so far, in opening order.
func (p *FakePlatform) Trays() []tray.Tray {
	p.app.mu.Lock()
	defer p.app.mu.Unlock()
	return append([]tray.Tray(nil), p.app.trays...)
}

// Quit ends the fake event loop as [gfx.App.Quit] would.
func (p *FakePlatform) Quit() { p.app.Quit() }

type fakeApp struct {
	mu          sync.Mutex
	windows     []*FakeWindow
	trays       []tray.Tray
	nextTrays   []tray.Tray
	hostAppMenu bool
	wake        chan struct{}
	opened      chan *FakeWindow
	running     chan struct{}
	runOnce     sync.Once
	quit        chan struct{}
	once        sync.Once
}

var _ platform.App = (*fakeApp)(nil)

func (a *fakeApp) OpenWindow(
	opts platform.WindowOptions,
	handler platform.Handler,
) (platform.Window, error) {
	w := &FakeWindow{
		app:     a,
		opts:    opts,
		handler: handler,
		width:   opts.Width,
		height:  opts.Height,
		visible: !opts.Hidden,
		title:   opts.Title,
	}
	a.mu.Lock()
	a.windows = append(a.windows, w)
	hosted := a.hostAppMenu
	a.mu.Unlock()
	select {
	case a.opened <- w:
	default:
	}
	if hosted {
		return &fakeMenuWindow{FakeWindow: w}, nil
	}
	return w, nil
}

func (a *fakeApp) OpenTray() (tray.Tray, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var t tray.Tray
	if len(a.nextTrays) > 0 {
		t, a.nextTrays = a.nextTrays[0], a.nextTrays[1:]
	} else {
		t = tray.NewMemoryTray()
	}
	a.trays = append(a.trays, t)
	return t, nil
}

func (a *fakeApp) Wake() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

func (a *fakeApp) Quit() { a.once.Do(func() { close(a.quit) }) }

func (a *fakeApp) Run() error {
	a.runOnce.Do(func() { close(a.running) })
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		a.mu.Lock()
		wins := append([]*FakeWindow(nil), a.windows...)
		a.mu.Unlock()
		for _, w := range wins {
			if !w.closed.Load() && w.handler.OnFrame != nil {
				w.handler.OnFrame()
			}
		}
		select {
		case <-a.quit:
			return nil
		case <-a.wake:
		case <-tick.C:
		}
	}
}

// FakeWindow is a window or panel opened on a [FakePlatform]. Its methods are
// safe to call from any goroutine.
type FakeWindow struct {
	app     *fakeApp
	opts    platform.WindowOptions
	handler platform.Handler

	mu            sync.Mutex
	title         string
	width, height float32
	visible       bool
	pinned        bool
	anchor        geom.Rect
	hasAnchor     bool
	appMenu       menu.Menu
	closed        atomic.Bool
}

var (
	_ platform.Window      = (*FakeWindow)(nil)
	_ platform.PanelTarget = (*FakeWindow)(nil)
)

// Title returns the window title.
func (w *FakeWindow) Title() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.title
}

// Panel reports whether the app opened this surface as a floating panel.
func (w *FakeWindow) Panel() bool { return w.opts.Role == platform.WindowRolePanel }

// Frameless reports whether the surface was opened without native chrome.
func (w *FakeWindow) Frameless() bool { return w.opts.Frameless }

// Resizable reports whether the user may resize the surface.
func (w *FakeWindow) Resizable() bool { return w.opts.Resizable }

// Transparent reports whether a per-pixel transparent surface was requested.
func (w *FakeWindow) Transparent() bool { return w.opts.Transparent }

// Dimensions returns the content size in logical points.
func (w *FakeWindow) Dimensions() (width, height float32) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.width, w.height
}

// Closed reports whether the platform closed the window.
func (w *FakeWindow) Closed() bool { return w.closed.Load() }

// Visible reports whether the surface is shown.
func (w *FakeWindow) Visible() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.visible
}

// Pinned reports whether the panel is pinned open.
func (w *FakeWindow) Pinned() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.pinned
}

// Anchor returns the tray anchor the surface was last shown against.
func (w *FakeWindow) Anchor() (geom.Rect, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.anchor, w.hasAnchor
}

// AppMenu returns the application menu the app last handed to the fake OS. It
// is only recorded after [FakePlatform.HostAppMenu].
func (w *FakeWindow) AppMenu() menu.Menu {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.appMenu
}

// Resize reports a new size to the app as the OS would.
func (w *FakeWindow) Resize(width, height, scale float32) {
	w.mu.Lock()
	w.width, w.height = width, height
	w.mu.Unlock()
	if w.handler.OnResize != nil {
		w.handler.OnResize(width, height, scale)
	}
}

// RequestClose asks the app to close the window as the OS close button would
// and reports whether the app allowed it.
func (w *FakeWindow) RequestClose() bool {
	if w.handler.OnCloseRequested == nil {
		return true
	}
	return w.handler.OnCloseRequested()
}

func (w *FakeWindow) SurfaceHandle() uintptr { return 0 }
func (w *FakeWindow) Size() (float32, float32, float32) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.width, w.height, 1
}
func (w *FakeWindow) SetTitle(s string) {
	w.mu.Lock()
	w.title = s
	w.mu.Unlock()
}
func (*FakeWindow) SetCursor(style.CursorShape)    {}
func (*FakeWindow) ColorScheme() event.ColorScheme { return event.ColorSchemeLight }
func (w *FakeWindow) Wake()                        { w.app.Wake() }
func (*FakeWindow) Run(platform.Handler) error     { return nil }
func (w *FakeWindow) Close()                       { w.closed.Store(true) }

func (w *FakeWindow) Show() {
	w.mu.Lock()
	w.visible = true
	w.mu.Unlock()
}

func (w *FakeWindow) Hide() {
	w.mu.Lock()
	w.visible = false
	w.mu.Unlock()
}

func (w *FakeWindow) SetSize(width, height float32) {
	w.mu.Lock()
	w.width, w.height = width, height
	w.mu.Unlock()
}

func (w *FakeWindow) ShowAnchored(anchor geom.Rect, hasAnchor bool) {
	w.mu.Lock()
	w.visible = true
	if hasAnchor {
		w.anchor, w.hasAnchor = anchor, true
	}
	w.mu.Unlock()
}

func (w *FakeWindow) SetPinned(pinned bool) {
	w.mu.Lock()
	w.pinned = pinned
	w.mu.Unlock()
}

// fakeMenuWindow is a [FakeWindow] whose OS hosts the application menu.
type fakeMenuWindow struct {
	*FakeWindow
}

var _ platform.AppMenuTarget = (*fakeMenuWindow)(nil)

func (w *fakeMenuWindow) SetAppMenu(m menu.Menu) {
	w.mu.Lock()
	w.appMenu = m.Clone()
	w.mu.Unlock()
}

func (w *fakeMenuWindow) HasAppMenuHost() bool { return true }
