package gfx

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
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
