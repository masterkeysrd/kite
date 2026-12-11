package gfx

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
)

func TestRunWithCancelledContextOpensNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	mounted := false
	cfg := WindowConfig{Title: "t", Width: 320, Height: 240}
	err := Run(ctx, cfg, func(*WindowHandle) { mounted = true })
	if err != nil {
		t.Fatalf("Run() with a cancelled context = %v, want nil", err)
	}
	if !mounted {
		t.Error("mount callback was not called")
	}
}

func TestRunReportsOpenErrors(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("a browser canvas is required")
	}
	if runtime.GOOS == "windows" {
		// Windows is a supported platform with no main-thread or display
		// requirement, so Run opens a real window and never returns.
		t.Skip("Run succeeds on Windows; there is no open error to report")
	}
	if runtime.GOOS == "linux" {
		t.Setenv("KITE_GFX_BACKEND", "")
		t.Setenv("WAYLAND_DISPLAY", "")
		t.Setenv("DISPLAY", "")
	}
	done := make(chan error, 1)
	go func() { done <- Run(context.Background(), WindowConfig{}, nil) }()
	var err error
	select {
	case err = <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not return")
	}
	switch runtime.GOOS {
	case "darwin":
		if err == nil {
			t.Fatal("Run() = nil off the main thread, want an error")
		}
	case "linux":
		if err == nil {
			t.Fatal("Run() = nil without WAYLAND_DISPLAY/DISPLAY, want an error")
		}
	default:
		if !errors.Is(err, ErrUnsupportedPlatform) {
			t.Fatalf("Run() = %v, want ErrUnsupportedPlatform", err)
		}
	}
}

func TestRunRejectsInvalidAppConfigBeforeOpening(t *testing.T) {
	bad := AppConfig{Renderer: RendererConfig{Driver: GPUDriver(99)}}
	if _, err := NewApp(bad); err == nil {
		t.Fatal("NewApp accepted an unknown driver")
	}
}

func TestAddWindowEngineHasClipboard(t *testing.T) {
	app, err := NewApp(AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	win := app.AddWindow(WindowConfig{})
	defer win.Engine().Close()
	if win.Engine().Clipboard() == nil {
		t.Fatal("window engine has no clipboard by default")
	}
}

type runFakeWindow struct{}

func (runFakeWindow) Size() (float32, float32, float32) { return 100, 100, 1 }
func (runFakeWindow) SetTitle(string)                   {}
func (runFakeWindow) SetCursor(backend.Cursor)          {}
func (runFakeWindow) ColorScheme() event.ColorScheme    { return event.ColorSchemeLight }
func (runFakeWindow) Wake()                             {}
func (runFakeWindow) Run(backend.Handler) error         { return nil }
func (runFakeWindow) Close()                            {}
func (runFakeWindow) BeginFrame() backend.Surface       { return nil }
func (runFakeWindow) EndFrame() error                   { return nil }

type runFakeApp struct {
	mu      sync.Mutex
	opts    []backend.WindowOptions
	tray    *tray.MemoryTray
	quit    chan struct{}
	once    sync.Once
	started chan struct{}
}

var _ backend.App = (*runFakeApp)(nil)

func (a *runFakeApp) OpenWindow(
	o backend.WindowOptions,
	_ backend.Handler,
) (backend.Window, error) {
	a.mu.Lock()
	a.opts = append(a.opts, o)
	a.mu.Unlock()
	return runFakeWindow{}, nil
}
func (a *runFakeApp) OpenTray() (tray.Tray, error)               { return a.tray, nil }
func (*runFakeApp) UploadTextures([]backend.TextureUpload) error { return nil }
func (*runFakeApp) Wake()                                        {}
func (a *runFakeApp) Quit()                                      { a.once.Do(func() { close(a.quit) }) }
func (a *runFakeApp) Run() error {
	close(a.started)
	<-a.quit
	return nil
}

func TestRunTrayBindsPanelToTray(t *testing.T) {
	fake := &runFakeApp{
		tray:    tray.NewMemoryTray(),
		quit:    make(chan struct{}),
		started: make(chan struct{}),
	}
	app, err := NewAppOnBackend(AppConfig{Accessory: true}, &host.Backend{App: fake})
	if err != nil {
		t.Fatal(err)
	}
	var panel *PanelHandle
	ctx := t.Context()
	done := make(chan error, 1)
	go func() {
		done <- runTrayOn(ctx, app, TrayConfig{Title: "T"}, PanelConfig{Width: 100, Height: 100},
			func(p *PanelHandle) { panel = p })
	}()
	select {
	case <-fake.started:
	case <-time.After(5 * time.Second):
		t.Fatal("app did not start")
	}
	if panel == nil {
		t.Fatal("mount callback was not called with the panel handle")
	}
	if fake.tray.Title() != "T" {
		t.Errorf("tray title = %q, want T", fake.tray.Title())
	}
	if panel.visible() {
		t.Error("tray panel must start hidden")
	}
	fake.tray.Click(tray.ClickEvent{Button: tray.ButtonLeft})
	if !panel.visible() {
		t.Error("left click on the tray did not show the panel")
	}
	panel.Engine().Close()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("runTrayOn: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("runTrayOn did not return after the panel engine closed")
	}
}
