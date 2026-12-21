package gfx

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/platformtest"
	"github.com/masterkeysrd/kite/internal/gfx/present"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/testutil"
)

func newRunFakeApp() *runFakeApp {
	return &runFakeApp{
		tray:    tray.NewMemoryTray(),
		wake:    make(chan struct{}, 1),
		started: make(chan struct{}),
	}
}

// FixtureHost returns a fixture's immutable host reference without touching its DOM.
func FixtureHost(w Window) *runtime.Window {
	switch h := w.(type) {
	case *WindowHandle:
		return h.host
	case *PanelHandle:
		return h.host
	default:
		return nil
	}
}

// CheckMenuSlot runs the grace-period check on the test document loop.
func (w *WindowHandle) CheckMenuSlot() { w.warnMissingMenuSlot() }

// TestPanel registers a panel for explicit startup after the fixture's windows.
func (a *App) TestPanel(cfg PanelConfig) *PanelHandle {
	p := a.CreatePanel(cfg)
	previous := a.life.start
	a.OnStart(func(ctx context.Context) error {
		if previous != nil {
			if err := previous(ctx); err != nil {
				return err
			}
		}
		_, err := p.Open().Await(ctx)
		return err
	})
	return p
}

// TestWindow registers a window for explicit startup in app fixtures.
func (a *App) TestWindow(cfg WindowConfig) *WindowHandle {
	w := a.CreateWindow(cfg)
	previous := a.life.start
	a.OnStart(func(ctx context.Context) error {
		if previous != nil {
			if err := previous(ctx); err != nil {
				return err
			}
		}
		_, err := w.Open().Await(ctx)
		return err
	})
	return w
}

func TestRunWithCancelledContextOpensNothing(t *testing.T) {
	d := headless.NewDriver(headless.DriverConfig{})
	app, err := New(headless.New(headless.Config{Driver: d}), AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	app.TestWindow(WindowConfig{Title: "t", Width: 320, Height: 240})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := app.Run(ctx); err != nil {
		t.Fatalf("Run() with a cancelled context = %v, want nil", err)
	}
	if got := len(d.Windows()); got != 0 {
		t.Errorf("windows created = %d, want 0", got)
	}
}

func TestNewRejectsInvalidInput(t *testing.T) {
	bad := AppConfig{Renderer: RendererConfig{Rasterizer: Rasterizer(99)}}
	if _, err := New(headless.New(headless.Config{}), bad); err == nil {
		t.Error("New accepted an unknown rasterizer")
	}
	if _, err := New(nil, AppConfig{}); err == nil {
		t.Error("New accepted a nil backend")
	}
}

func TestCreateWindowHasClipboard(t *testing.T) {
	app, err := New(headless.New(headless.Config{}), AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	win := app.CreateWindow(WindowConfig{})
	defer win.Destroy()
	if win.Platform().Clipboard() == nil {
		t.Fatal("window engine has no clipboard by default")
	}
}

func TestHostsSharePlatform(t *testing.T) {
	be := headless.New(headless.Config{})
	app, err := New(be, AppConfig{})
	if err != nil {
		t.Fatal(err)
	}

	win := app.CreateWindow(WindowConfig{})
	defer win.Destroy()
	panel := app.CreatePanel(PanelConfig{})
	defer panel.Destroy()
	popup := app.CreatePopup(win, PopupConfig{})
	defer popup.Destroy()

	first := app.CreateTray(TrayConfig{})
	second := app.CreateTray(TrayConfig{})
	for _, tc := range []struct {
		name string
		host Host
	}{
		{name: "window", host: win},
		{name: "panel", host: panel},
		{name: "popup", host: popup},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := tc.host.Platform()
			want := win.Platform()
			if p.ClipboardProvider() != want.ClipboardProvider() || p.Traits() != be.Traits() {
				t.Fatal("host does not share the app clipboard provider and traits")
			}
			if p.Clipboard() == nil || (tc.host != win && p.Clipboard() == want.Clipboard()) {
				t.Fatal("host does not own its W3C clipboard")
			}
			owner := tc.host.App().app
			if owner != app || first == nil || second == nil || first == second {
				t.Fatal("expected distinct tray handles on the shared app")
			}
			trays := owner.trays
			registered := slices.Contains(trays, first) && slices.Contains(trays, second)
			if !registered || first.app != owner || second.app != owner || len(trays) != 2 {
				t.Fatal("handles do not belong to the host's app")
			}
			if first.Tray() != nil || second.Tray() != nil {
				t.Fatal("unopened handles must not resolve to a backend tray")
			}
		})
	}
}

var _ backend.Window = (*runFakeWindow)(nil)

func (w *runFakeWindow) enqueue(job func())       { w.backend.calls.Push(job, w.backend.Wake) }
func (*runFakeWindow) Capabilities() backend.Caps { return 0 }
func (w *runFakeWindow) MapPoint(_ geom.Point, done func(geom.Point, bool)) {
	w.enqueue(func() { done(geom.Point{}, false) })
}
func (*runFakeWindow) ShowAtScreen(geom.Point)      {}
func (*runFakeWindow) SetCanvasColor(backend.Color) {}
func (w *runFakeWindow) PlaceChild(_ backend.ChildPlacement, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *runFakeWindow) ShowContextMenu(_ menu.Menu, _ geom.Point, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *runFakeWindow) ShowWindowMenu(_ geom.Point, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *runFakeWindow) SetTransparency(_ float32, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *runFakeWindow) SetTitleBarStyle(_ backend.TitleBarStyle, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *runFakeWindow) SetBackdrop(_ theme.Backdrop, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *runFakeWindow) StartOutboundDrag(_ backend.OutboundDrag, done func(backend.DragEffect)) {
	w.enqueue(func() { done(backend.DragEffectNone) })
}
func (w *runFakeWindow) UpdateAccessibility(a11y.Tree)           {}
func (w *runFakeWindow) AnnounceAccessibility(a11y.Announcement) {}

type runFakeWindow struct {
	backend *runFakeApp
	id      backend.WindowID
	visible atomic.Bool
	in      backend.Inbox
	list    *backend.DisplayList
	kept    bool
}

func (a *runFakeApp) WindowsClosed() bool { return a.calls.Empty() }

func (w *runFakeWindow) ID() backend.WindowID { return w.id }

// SetAppMenu ignores native menus on this target.
func (*runFakeWindow) SetAppMenu(menu.Menu) {}

// SetContentSize keeps the test viewport fixed.
func (*runFakeWindow) SetContentSize(float32, float32) {}

// SetPinned ignores native pinning.
func (*runFakeWindow) SetPinned(bool) {}

// ShowAnchored shows without native positioning.
func (w *runFakeWindow) ShowAnchored(geom.Rect, bool) { w.Show() }

func (*runFakeWindow) Size() (float32, float32, float32) { return 100, 100, 1 }
func (*runFakeWindow) SetTitle(string)                   {}
func (*runFakeWindow) SetIMECaretRect(backend.IMECaret)  {}
func (*runFakeWindow) SetCursor(backend.Cursor)          {}
func (*runFakeWindow) ColorScheme() theme.Scheme         { return theme.SchemeLight }
func (*runFakeWindow) Close()                            {}
func (w *runFakeWindow) BeginFrame() backend.Surface {
	w.list.Reset()
	return w.list
}
func (w *runFakeWindow) EndFrame() (backend.FrameOutcome, error) {
	if !w.kept {
		w.kept = true
		return backend.FrameKept, nil
	}
	return backend.FrameSubmitted, nil
}
func (w *runFakeWindow) Maximize(done func(bool)) { w.enqueue(func() { done(false) }) }
func (w *runFakeWindow) Minimize(done func(bool)) { w.enqueue(func() { done(false) }) }
func (w *runFakeWindow) Restore(done func(bool))  { w.enqueue(func() { done(false) }) }
func (w *runFakeWindow) SetFullscreen(_ bool, done func(bool)) {
	w.enqueue(func() { done(false) })
}
func (w *runFakeWindow) Show() {
	w.enqueue(func() {
		w.visible.Store(true)
		w.in.Post(&backend.RawVisibilityEvent{Visible: true})
		w.in.Post(&backend.RawBeginFrameEvent{})
	})
}
func (w *runFakeWindow) Hide() {
	w.enqueue(func() {
		w.visible.Store(false)
		w.in.Post(&backend.RawVisibilityEvent{})
	})
}
func (w *runFakeWindow) Visible() bool { return w.visible.Load() }

type runFakeApp struct {
	backend.NoCapture
	calls   testutil.FIFO
	mu      sync.Mutex
	opts    []backend.WindowOptions
	tray    *tray.MemoryTray
	wake    chan struct{}
	once    sync.Once
	started chan struct{}
	ids     []backend.WindowID
	inboxes []backend.Inbox
	pending []backend.RawEvent
}

var (
	_ backend.Backend     = (*runFakeApp)(nil)
	_ backend.TrayService = (*runFakeApp)(nil)
)

func (*runFakeApp) Start(backend.StartOptions) error { return nil }

func (*runFakeApp) Traits() backend.Traits { return backend.Traits{ShortcutOS: "linux"} }

func (*runFakeApp) Close() error { return nil }

func (a *runFakeApp) CreateWindow(
	o backend.WindowOptions,
	in backend.Inbox,
) (backend.Window, error) {
	a.mu.Lock()
	a.opts = append(a.opts, o)
	id := backend.NewWindowID()
	a.ids = append(a.ids, id)
	a.inboxes = append(a.inboxes, in)
	a.mu.Unlock()
	in.Post(&backend.RawBeginFrameEvent{})
	return &runFakeWindow{id: id, backend: a, in: in, list: backend.NewDisplayList()}, nil
}
func (*runFakeApp) SupportsTray() bool                                  { return true }
func (a *runFakeApp) CreateTray(backend.TrayOptions) (tray.Tray, error) { return a.tray, nil }
func (a *runFakeApp) Wake() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

func (a *runFakeApp) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
	defer a.calls.Drain()
	a.once.Do(func() { close(a.started) })
	a.mu.Lock()
	buf = append(buf, a.pending...)
	idle := len(a.pending) == 0
	a.pending = nil
	a.mu.Unlock()
	if !idle {
		return buf
	}
	if !until.IsZero() {
		select {
		case <-a.wake:
		case <-time.After(time.Until(until)):
		}
	}
	return buf
}

type stopBackend struct {
	*runFakeApp
	r         *present.Renderer
	commands  platform.Queue
	queued    chan stopFrame
	frame     stopFrame
	windows   int
	opened    int
	openErr   error
	inFlight  int
	requested int
	closed    int
	presented int
	released  atomic.Int32
	quit      bool
	joined    bool
	early     bool
}

var _ backend.Inbox = (*stopBackend)(nil)
var _ platform.WindowSystem = stopPlatform{}
var _ platform.Native = stopNative{}

func (*stopBackend) Post(backend.RawEvent) {}

type stopFrame struct {
	frame platform.Frame
	done  func(error)
}

type stopWindow struct {
	*runFakeWindow
	app *stopBackend
	sc  backend.Window
}

type stopNative struct {
	*platformtest.Native
	w *stopWindow
}

func (n stopNative) ID() backend.WindowID                       { return n.w.id }
func (n stopNative) Present(f platform.Frame, done func(error)) { n.w.Present(f, done) }
func (n stopNative) DisplayTicks(t platform.TickTarget) platform.TickSource {
	return n.w.DisplayTicks(t)
}
func (n stopNative) Close() { n.w.app.closed++ }

type stopPlatform struct {
	platform.WindowSystem
	w *stopWindow
}

func (p stopPlatform) CreateWindow(
	_ backend.WindowOptions, _ backend.Inbox, target platform.Target,
) (platform.Window, error) {
	b := p.w.app
	native := stopNative{Native: new(platformtest.Native), w: p.w}
	return platform.Bind(native, &b.commands, b, target), nil
}

func (*stopWindow) DisplayTicks(target platform.TickTarget) platform.TickSource {
	ticks := new(platform.Demand)
	ticks.Bind(target)
	return ticks
}

func (w *stopWindow) Present(f platform.Frame, done func(error)) {
	w.app.queued <- stopFrame{f, done}
	w.app.Wake()
}

func (w *stopWindow) Close() {
	w.app.requested++
	w.sc.Close()
	w.app.Wake()
}

type stopSurface struct {
	gpu.NopSurface
	app *stopBackend
}

func (s stopSurface) Close() error {
	s.app.released.Add(1)
	return nil
}

func (b *stopBackend) CreateWindow(
	_ backend.WindowOptions, _ backend.Inbox,
) (backend.Window, error) {
	if b.opened == b.windows {
		b.quit = true
		return nil, b.openErr
	}
	b.opened++
	w := &stopWindow{
		runFakeWindow: &runFakeWindow{id: backend.NewWindowID(), backend: b.runFakeApp},
		app:           b,
	}
	var err error
	w.sc, err = b.r.Compose(stopPlatform{w: w}, backend.WindowOptions{}, b)
	if err != nil {
		return nil, err
	}
	if b.inFlight != 0 && b.opened == b.windows {
		w.sc.Show()
		if w.sc.BeginFrame() == nil {
			return nil, errors.New("missing first token")
		}
		if _, err := w.sc.EndFrame(); err != nil {
			return nil, err
		}
		b.commands.Drain()
	}
	return w, nil
}

func (b *stopBackend) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
	if !until.IsZero() {
		<-b.wake
	}
	b.calls.Drain()
	b.commands.Drain()
	select {
	case b.frame = <-b.queued:
	default:
	}
	if !b.quit && b.opened == b.windows && b.openErr == nil &&
		(b.inFlight == 0 || b.frame.frame != nil) {
		b.quit = true
		return append(buf, &backend.RawQuitRequestEvent{})
	}
	if b.requested == b.windows && b.frame.frame != nil {
		b.presented++
		b.frame.done(b.frame.frame.Present())
		b.frame = stopFrame{}
	}
	return buf
}

func (b *stopBackend) WindowsClosed() bool { return b.r.WindowsClosed() }

func (b *stopBackend) Close() error {
	b.early = b.closed != b.windows || int(b.released.Load()) != b.inFlight || !b.WindowsClosed()
	err := b.r.Close()
	b.joined = true
	return err
}

func TestRunClosesWindowsBeforeBackend(t *testing.T) {
	for _, tc := range []struct {
		name            string
		windows, frames int
		openErr         error
	}{
		{"queued", 1, 1, nil},
		{"idle", 1, 0, nil},
		{"one of two", 2, 1, nil},
		{"partial startup", 1, 1, errors.New("second window failed")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := &stopBackend{
				runFakeApp: newRunFakeApp(), r: present.NewRenderer(),
				queued: make(chan stopFrame, 1), windows: tc.windows,
				inFlight: tc.frames, openErr: tc.openErr,
			}
			b.r.Bind(gpu.NopDriver{}, func(backend.Window) (gpu.Surface, error) {
				return stopSurface{app: b}, nil
			})
			app, err := New(b, AppConfig{})
			if err != nil {
				t.Fatal(err)
			}
			for range tc.windows {
				app.TestWindow(WindowConfig{Width: 100, Height: 100})
			}
			if tc.openErr != nil {
				app.TestWindow(WindowConfig{Width: 100, Height: 100})
			}
			b.Wake()
			if err := app.Run(t.Context()); !errors.Is(err, tc.openErr) {
				t.Fatalf("Run: %v, want %v", err, tc.openErr)
			}
			if b.early || !b.joined || b.presented != tc.frames || b.requested != tc.windows {
				t.Fatalf("early=%v joined=%v presented=%d closes=%d", b.early, b.joined,
					b.presented, b.requested)
			}
		})
	}
}

func TestTrayPanelToggleHandler(t *testing.T) {
	d := headless.NewDriver(headless.DriverConfig{})
	memory := tray.NewMemoryTray()
	d.BindTray(memory)
	b := headless.New(headless.Config{Driver: d, Caps: backend.CapPanel})
	app, err := New(b, AppConfig{Accessory: true})
	if err != nil {
		t.Fatal(err)
	}
	panel := app.TestPanel(PanelConfig{Hidden: true, Width: 100, Height: 100})
	item := app.CreateTray(TrayConfig{Title: "T"})
	item.OnClick(item.TogglePanel(panel))
	done := make(chan error, 1)
	go func() { done <- app.Run(t.Context()) }()
	select {
	case <-d.Opened():
	case <-time.After(5 * time.Second):
		t.Fatal("app did not start")
	}
	if memory.Title() != "T" {
		t.Errorf("tray title = %q, want T", memory.Title())
	}
	if panel.visible() {
		t.Error("tray panel must start hidden")
	}
	shown := make(chan struct{}, 1)
	panel.Post(func() {
		panel.AddEventListener(event.EventStateChange, func(ev event.Event) {
			change, ok := ev.(*WindowStateEvent)
			if !ok {
				t.Errorf("unexpected state event %T", ev)

				return
			}
			if !change.State.Visible {
				return
			}
			select {
			case shown <- struct{}{}:
			default:
			}
		})
	})
	memory.Click(tray.ClickEvent{Button: event.ButtonLeft})
	select {
	case <-shown:
	case <-time.After(2 * time.Second):
		t.Fatal("panel not shown")
	}
	if !panel.visible() {
		t.Error("left click on the tray did not show the panel")
	}
	app.Quit()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return after Quit")
	}
}
