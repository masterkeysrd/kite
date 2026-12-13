package gfx

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/present"
	"github.com/masterkeysrd/kite/internal/gpu"
)

func newRunFakeApp() *runFakeApp {
	return &runFakeApp{
		tray:    tray.NewMemoryTray(),
		wake:    make(chan struct{}, 1),
		started: make(chan struct{}),
	}
}

func TestRunWithCancelledContextOpensNothing(t *testing.T) {
	fake := newRunFakeApp()
	app, err := NewApp(fake, AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	app.AddWindow(WindowConfig{Title: "t", Width: 320, Height: 240})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := app.Run(ctx); err != nil {
		t.Fatalf("Run() with a cancelled context = %v, want nil", err)
	}
	if got := len(fake.opts); got != 0 {
		t.Errorf("windows created = %d, want 0", got)
	}
}

func TestNewAppRejectsInvalidInput(t *testing.T) {
	bad := AppConfig{Renderer: RendererConfig{Rasterizer: Rasterizer(99)}}
	if _, err := NewApp(newRunFakeApp(), bad); err == nil {
		t.Error("NewApp accepted an unknown rasterizer")
	}
	if _, err := NewApp(nil, AppConfig{}); err == nil {
		t.Error("NewApp accepted a nil backend")
	}
}

func TestAddWindowEngineHasClipboard(t *testing.T) {
	app, err := NewApp(newRunFakeApp(), AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	win := app.AddWindow(WindowConfig{})
	defer win.Engine().Close()
	if win.Engine().Clipboard() == nil {
		t.Fatal("window engine has no clipboard by default")
	}
}

type runFakeWindow struct {
	id      backend.WindowID
	visible atomic.Bool
}

func (w *runFakeWindow) ID() backend.WindowID            { return w.id }
func (*runFakeWindow) Size() (float32, float32, float32) { return 100, 100, 1 }
func (*runFakeWindow) SetTitle(string)                   {}
func (*runFakeWindow) SetCursor(backend.Cursor)          {}
func (*runFakeWindow) ColorScheme() event.ColorScheme    { return event.ColorSchemeLight }
func (*runFakeWindow) Close()                            {}
func (*runFakeWindow) BeginFrame() backend.Surface       { return nil }
func (*runFakeWindow) EndFrame() error                   { return nil }
func (w *runFakeWindow) Show()                           { w.visible.Store(true) }
func (w *runFakeWindow) Hide()                           { w.visible.Store(false) }
func (w *runFakeWindow) Visible() bool                   { return w.visible.Load() }

type runFakeApp struct {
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

// inject queues an app event for PollEvents.
func (a *runFakeApp) inject(ev backend.RawEvent) {
	a.mu.Lock()
	a.pending = append(a.pending, ev)
	a.mu.Unlock()
	a.Wake()
}

// post delivers a window event to the inbox of window i.
func (a *runFakeApp) post(i int, ev backend.RawEvent) {
	a.mu.Lock()
	in := a.inboxes[i]
	a.mu.Unlock()
	in.Post(ev)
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
	return &runFakeWindow{id: id}, nil
}
func (*runFakeApp) SupportsTray() bool                               { return true }
func (a *runFakeApp) AddTray(backend.TrayOptions) (tray.Tray, error) { return a.tray, nil }
func (*runFakeApp) UploadTextures([]backend.TextureUpload) error     { return nil }
func (a *runFakeApp) Wake() {
	select {
	case a.wake <- struct{}{}:
	default:
	}
}

func (a *runFakeApp) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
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

type stopFrame struct {
	frame platform.Frame
	done  func(error)
}

type stopWindow struct {
	*runFakeWindow
	app *stopBackend
	sc  *present.Swapchain
}

type stopNative struct{ w *stopWindow }

func (n stopNative) Show()  { n.w.runFakeWindow.Show() }
func (n stopNative) Hide()  { n.w.runFakeWindow.Hide() }
func (n stopNative) Wake()  { n.w.app.Wake() }
func (n stopNative) Close() { n.w.app.closed++ }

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
	w.sc.NativeChange(present.Close, stopNative{w})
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
		runFakeWindow: &runFakeWindow{id: backend.NewWindowID()},
		app:           b, sc: b.r.NewSwapchain(),
	}
	w.sc.Attach(w, func(backend.RawEvent) {})
	if b.inFlight != 0 && b.opened == b.windows {
		w.sc.NativeChange(present.Show, stopNative{w})
		if w.sc.BeginFrame() == nil {
			return nil, errors.New("missing first token")
		}
		if err := w.sc.EndFrame(); err != nil {
			return nil, err
		}
		b.r.Dispatch()
	}
	return w, nil
}

func (b *stopBackend) PollEvents(until time.Time, buf []backend.RawEvent) []backend.RawEvent {
	if !until.IsZero() {
		<-b.wake
	}
	b.r.Dispatch()
	select {
	case b.frame = <-b.queued:
	default:
	}
	if !b.quit && (b.inFlight == 0 || b.frame.frame != nil) {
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
			app, err := NewApp(b, AppConfig{})
			if err != nil {
				t.Fatal(err)
			}
			for range tc.windows {
				app.AddWindow(WindowConfig{Width: 100, Height: 100})
			}
			if tc.openErr != nil {
				app.AddWindow(WindowConfig{Width: 100, Height: 100})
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

func TestTrayPanelBindsToTray(t *testing.T) {
	fake := newRunFakeApp()
	app, err := NewApp(fake, AppConfig{Accessory: true})
	if err != nil {
		t.Fatal(err)
	}
	panel := app.AddPanel(PanelConfig{Width: 100, Height: 100})
	app.AddTray(TrayConfig{Title: "T"}).BindPanel(panel)
	done := make(chan error, 1)
	go func() { done <- app.Run(t.Context()) }()
	select {
	case <-fake.started:
	case <-time.After(5 * time.Second):
		t.Fatal("app did not start")
	}
	if fake.tray.Title() != "T" {
		t.Errorf("tray title = %q, want T", fake.tray.Title())
	}
	if panel.visible() {
		t.Error("tray panel must start hidden")
	}
	fake.tray.Click(tray.ClickEvent{Button: tray.ButtonLeft})
	deadline := time.Now().Add(2 * time.Second)
	for !panel.visible() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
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
