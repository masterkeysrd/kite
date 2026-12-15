package gfx_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/skyglow"
	"github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/internal/testutil"
)

// newMockApp builds an App whose windows, panels and trays open on p, a
// platform double that implements specific optional capabilities these tests
// exercise. Simple tests should prefer gfxtest.FakePlatform.
func newMockApp(t testing.TB, cfg gfx.AppConfig, p backend.Backend) *gfx.App {
	t.Helper()
	app, err := gfx.New(p, cfg)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return app
}

func hasElementTag(root dom.Node, tag string) bool {
	if root == nil {
		return false
	}
	if root.Kind() == dom.KindElement && root.NodeName() == tag {
		return true
	}
	for c := root.FirstChild(); c != nil; c = c.NextSibling() {
		if hasElementTag(c, tag) {
			return true
		}
	}
	return false
}

type mockPlatformWindow struct {
	calls          *testutil.FIFO
	mu             sync.Mutex
	opts           backend.WindowOptions
	in             backend.Inbox
	width          float32
	height         float32
	scale          float32
	visible        bool
	id             backend.WindowID
	pinned         bool
	title          string
	appMenu        menu.Menu
	hasAppMenuHost bool
	nativeCtxMenu  bool
	ctxMenuCalls   atomic.Int32
	shows          atomic.Int32
	setSizeCalls   []geom.Size
	anchors        []geom.Rect
	closed         atomic.Bool
	wakeCh         chan struct{}
	list           *backend.DisplayList
	frames         atomic.Int32
}

var (
	_ backend.Window        = (*mockPlatformWindow)(nil)
	_ backend.AppMenuHoster = (*mockPlatformWindow)(nil)
	_ backend.Anchorer      = (*mockPlatformWindow)(nil)
	_ backend.Dragger       = (*mockPlatformWindow)(nil)
)

func (w *mockPlatformWindow) ID() backend.WindowID { return w.id }

func (w *mockPlatformWindow) Size() (float32, float32, float32) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.width, w.height, w.scale
}
func (w *mockPlatformWindow) SetTitle(s string) {
	w.enqueue(func() {
		w.mu.Lock()
		w.title = s
		w.mu.Unlock()
	})
}
func (w *mockPlatformWindow) SetCursor(backend.Cursor) {}
func (w *mockPlatformWindow) ColorScheme() gfx.ColorScheme {
	return gfx.ColorSchemeLight
}
func (w *mockPlatformWindow) Wake() {
	select {
	case w.wakeCh <- struct{}{}:
	default:
	}
}
func (w *mockPlatformWindow) emit(raw backend.RawEvent) {
	if w.in != nil {
		w.in.Post(raw)
	}
}
func (a *mockPlatformApp) WindowsClosed() bool { return a.calls.Empty() }

func (w *mockPlatformWindow) BeginFrame() backend.Surface {
	if w.list == nil {
		w.list = backend.NewDisplayList()
	}
	w.list.Reset()
	return w.list
}
func (w *mockPlatformWindow) EndFrame() (backend.FrameOutcome, error) {
	first := w.frames.Add(1) == 1
	if w.Visible() {
		w.emit(&backend.RawBeginFrameEvent{})
	}
	if first {
		return backend.FrameKept, nil
	}
	return backend.FrameSubmitted, nil
}
func (w *mockPlatformWindow) Close() {
	w.enqueue(func() { w.closed.Store(true) })
}
func (w *mockPlatformWindow) HasAppMenuHost() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.hasAppMenuHost
}
func (w *mockPlatformWindow) SetAppMenu(m menu.Menu) {
	w.mu.Lock()
	w.appMenu = m.Clone()
	w.mu.Unlock()
}
func (w *mockPlatformWindow) enqueue(job func()) { w.calls.Push(job, w.Wake) }
func (w *mockPlatformWindow) Capabilities() backend.Caps {
	caps := backend.CapContextMenu | backend.CapWindowMenu | backend.CapPanel |
		backend.CapWindowControls | backend.CapWindowSize
	if w.HasAppMenuHost() {
		caps |= backend.CapAppMenu
	}
	return caps
}
func (w *mockPlatformWindow) MapPoint(_ geom.Point, done func(geom.Point, bool)) {
	w.enqueue(func() { done(geom.Point{}, false) })
}
func (*mockPlatformWindow) ShowAtScreen(geom.Point)      {}
func (*mockPlatformWindow) SetCanvasColor(backend.Color) {}
func (w *mockPlatformWindow) PlaceChild(_ backend.ChildPlacement, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *mockPlatformWindow) ShowContextMenu(_ menu.Menu, _ geom.Point, done func(bool)) {
	w.enqueue(func() {
		w.ctxMenuCalls.Add(1)
		w.mu.Lock()
		native := w.nativeCtxMenu
		w.mu.Unlock()
		done(native)
	})
}
func (w *mockPlatformWindow) ShowWindowMenu(_ geom.Point, done func(bool)) {
	w.enqueue(func() { done(true) })
}
func (w *mockPlatformWindow) SetTransparency(_ float32, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *mockPlatformWindow) SetTitleBarStyle(_ backend.TitleBarStyle, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *mockPlatformWindow) SetBackdrop(_ theme.Backdrop, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *mockPlatformWindow) Show() { w.enqueue(w.show) }
func (w *mockPlatformWindow) show() {
	w.shows.Add(1)
	w.mu.Lock()
	changed := !w.visible
	w.visible = true
	w.mu.Unlock()
	if changed {
		w.emit(&backend.RawVisibilityEvent{Visible: true})
		w.emit(&backend.RawBeginFrameEvent{Repaint: true})
	}
	w.Wake()
}
func (w *mockPlatformWindow) Hide() { w.enqueue(w.hide) }
func (w *mockPlatformWindow) hide() {
	w.mu.Lock()
	changed := w.visible
	w.visible = false
	w.mu.Unlock()
	if changed {
		w.emit(&backend.RawVisibilityEvent{Visible: false})
	}
	w.Wake()
}
func (w *mockPlatformWindow) Visible() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.visible
}
func (w *mockPlatformWindow) SetSize(width, height float32) {
	w.mu.Lock()
	w.width = width
	w.height = height
	w.setSizeCalls = append(w.setSizeCalls, geom.Size{Width: width, Height: height})
	w.mu.Unlock()
}
func (w *mockPlatformWindow) SetContentSize(width, height float32) { w.SetSize(width, height) }
func (w *mockPlatformWindow) SetSizeLimits(_, _, _, _ float32)     {}
func (w *mockPlatformWindow) SetResizable(bool)                    {}
func (w *mockPlatformWindow) ShowAnchored(anchor geom.Rect, hasAnchor bool) {
	w.mu.Lock()
	if hasAnchor {
		w.anchors = append(w.anchors, anchor)
	}
	w.mu.Unlock()
	w.Show()
}
func (w *mockPlatformWindow) SetPinned(pinned bool) {
	w.mu.Lock()
	w.pinned = pinned
	w.mu.Unlock()
}

func (w *mockPlatformWindow) StartDrag()                     {}
func (w *mockPlatformWindow) StartResize(backend.ResizeEdge) {}
func (w *mockPlatformWindow) Minimize(done func(bool))       { w.enqueue(func() { done(false) }) }
func (w *mockPlatformWindow) Maximize(done func(bool))       { w.enqueue(func() { done(false) }) }
func (w *mockPlatformWindow) Restore(done func(bool))        { w.enqueue(func() { done(false) }) }
func (w *mockPlatformWindow) SetFullscreen(_ bool, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *mockPlatformWindow) ControlsOnLeft() bool  { return false }
func (w *mockPlatformWindow) SafeInset() geom.Edges { return geom.Edges{} }

type mockPlatformApp struct {
	calls          testutil.FIFO
	mu             sync.Mutex
	windows        []*mockPlatformWindow
	trays          []*tray.MemoryTray
	hasAppMenuHost bool
	wakeCh         chan struct{}
	actions        chan func()
	ready          chan struct{}
	readyOnce      sync.Once
	trayFactory    func() tray.Tray
	runner         func(func())
}

var (
	_ backend.Backend     = (*mockPlatformApp)(nil)
	_ backend.TrayService = (*mockPlatformApp)(nil)
)

func (a *mockPlatformApp) Start(backend.StartOptions) error { return nil }

func (a *mockPlatformApp) Traits() backend.Traits { return skyglow.DefaultTraits() }

func (a *mockPlatformApp) Close() error { return nil }

func (a *mockPlatformApp) SupportsTray() bool { return true }

func newMockPlatformApp() *mockPlatformApp {
	return &mockPlatformApp{
		wakeCh:  make(chan struct{}, 16),
		actions: make(chan func(), 64),
		ready:   make(chan struct{}),
	}
}

func (a *mockPlatformApp) CreateWindow(
	opts backend.WindowOptions,
	in backend.Inbox,
) (backend.Window, error) {
	a.mu.Lock()
	hasHost := a.hasAppMenuHost
	a.mu.Unlock()
	w := &mockPlatformWindow{
		calls:          &a.calls,
		opts:           opts,
		in:             in,
		width:          opts.Width,
		height:         opts.Height,
		scale:          1,
		id:             backend.NewWindowID(),
		hasAppMenuHost: hasHost,
		wakeCh:         a.wakeCh,
	}
	if hasHost && opts.AppMenu != nil {
		w.appMenu = opts.AppMenu.Clone()
	}
	a.mu.Lock()
	a.windows = append(a.windows, w)
	a.mu.Unlock()
	w.emit(&backend.RawBeginFrameEvent{Repaint: true})
	return w, nil
}

func (a *mockPlatformApp) AddTray(backend.TrayOptions) (tray.Tray, error) {
	if a.trayFactory != nil {
		return a.trayFactory(), nil
	}
	mt := tray.NewMemoryTray()
	a.mu.Lock()
	a.trays = append(a.trays, mt)
	a.mu.Unlock()
	return mt, nil
}

func (a *mockPlatformApp) Wake() {
	select {
	case a.wakeCh <- struct{}{}:
	default:
	}
}

// hostOn makes post run its work on eng's frame loop, which owns the document
// and the reconciler.
func testHost(w gfx.Window) *host.Window {
	eng, _ := dom.HostAs[*host.Window](w.Body().OwnerDocument())
	return eng
}

func waitWindow(w *gfx.WindowHandle) {
	ready := make(chan struct{})
	w.Post(func() { close(ready) })
	<-ready
}

func (a *mockPlatformApp) hostOn(eng *host.Window) {
	a.mu.Lock()
	a.runner = eng.PostMacro
	a.mu.Unlock()
}

// post runs fn on the frame loop bound by hostOn, or on the platform loop when
// none is bound.
func (a *mockPlatformApp) post(fn func()) {
	a.mu.Lock()
	run := a.runner
	a.mu.Unlock()
	if run != nil {
		run(fn)
		return
	}
	a.actions <- fn
	a.Wake()
}

func (a *mockPlatformApp) PollEvents(
	until time.Time,
	buf []backend.RawEvent,
) []backend.RawEvent {
	a.calls.Drain()
	a.readyOnce.Do(func() { close(a.ready) })
	for {
		select {
		case fn := <-a.actions:
			fn()
			continue
		default:
		}
		break
	}
	if wait := min(time.Until(until), 10*time.Millisecond); !until.IsZero() && wait > 0 {
		select {
		case <-a.wakeCh:
		case <-time.After(wait):
		}
	}
	return buf
}

// flushMacros returns once every macro posted to win's engine before the call
// has run on the platform thread, so earlier handle setters are fully applied.
func flushMacros(t *testing.T, win *gfx.WindowHandle) {
	t.Helper()
	done := make(chan struct{})
	testHost(win).PostMacro(func() { close(done) })
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for posted setters to run")
	}
}

func waitUntil(t *testing.T, cond func() bool, desc string) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for %s", desc)
}

// onLoop runs fn on the mock platform loop thread, which owns the DOM and
// the reconciler, and returns its result.
func onLoop[T any](t *testing.T, pApp *mockPlatformApp, fn func() T) T {
	t.Helper()
	res := make(chan T, 1)
	pApp.post(func() { res <- fn() })
	select {
	case v := <-res:
		return v
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for the platform loop")
		var zero T
		return zero
	}
}

func hasElement(t *testing.T, pApp *mockPlatformApp, win *gfx.WindowHandle, id string) bool {
	t.Helper()
	return onLoop(t, pApp, func() bool {
		return testHost(win).Document().GetElementByID(id) != nil
	})
}

// osHostedApp builds a mock app whose windows expose an external AppMenu host
// (macOS NSMenu / KDE Global Menu semantics).
func osHostedApp() *mockPlatformApp {
	pApp := newMockPlatformApp()
	pApp.hasAppMenuHost = true
	return pApp
}

// osHostedWindow runs a mock app with one OS-hosted window and an AppMenu
// carrying a "reload" item (primary+r) whose OnClick invokes onClick.
func osHostedWindow(t *testing.T, onClick func()) (*mockPlatformApp, *gfx.App, *gfx.WindowHandle, *mockPlatformWindow, func()) {
	t.Helper()
	pApp := osHostedApp()
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	appMenu := menu.New(
		menu.Submenu("File", menu.Item{ID: "reload", Label: "Reload", Shortcut: "primary+r", OnClick: onClick}),
	)
	win := app.TestWindow(gfx.WindowConfig{
		Title:    "Coord",
		Width:    400,
		Height:   300,
		AppMenu:  appMenu,
		TitleBar: gfx.TitleBarConfig{Area: gfx.TitleBarAreaOverlay},
	})

	pApp.hostOn(testHost(win))
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	waitWindow(win)
	waitUntil(t, pApp.windows[0].Visible, "OS-hosted window shown after first frame")
	cleanup := func() {
		app.Quit()
		if err := <-done; err != nil {
			t.Errorf("app.Run error: %v", err)
		}
	}
	return pApp, app, win, pApp.windows[0], cleanup
}
