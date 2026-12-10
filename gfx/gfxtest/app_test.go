package gfxtest_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

type fakeWindow struct {
	closed atomic.Bool
}

var _ platform.Window = (*fakeWindow)(nil)

func (*fakeWindow) SurfaceHandle() uintptr            { return 0 }
func (*fakeWindow) Size() (float32, float32, float32) { return 400, 300, 1 }
func (*fakeWindow) SetTitle(string)                   {}
func (*fakeWindow) SetCursor(style.CursorShape)       {}
func (*fakeWindow) ColorScheme() event.ColorScheme    { return event.ColorSchemeLight }
func (*fakeWindow) Wake()                             {}
func (*fakeWindow) Run(platform.Handler) error        { return nil }
func (w *fakeWindow) Close()                          { w.closed.Store(true) }

type fakeApp struct {
	mu      sync.Mutex
	windows []*fakeWindow
	opened  chan struct{}
	quit    chan struct{}
	once    sync.Once
	trays   int
}

var _ platform.App = (*fakeApp)(nil)

func newFakeApp() *fakeApp {
	return &fakeApp{opened: make(chan struct{}, 8), quit: make(chan struct{})}
}

func (a *fakeApp) OpenWindow(platform.WindowOptions, platform.Handler) (platform.Window, error) {
	w := &fakeWindow{}
	a.mu.Lock()
	a.windows = append(a.windows, w)
	a.mu.Unlock()
	a.opened <- struct{}{}
	return w, nil
}

func (a *fakeApp) OpenTray() (tray.Tray, error) {
	a.mu.Lock()
	a.trays++
	a.mu.Unlock()
	return nil, errors.New("fakeApp: native tray must not be opened")
}

func (*fakeApp) Wake()   {}
func (a *fakeApp) Quit() { a.once.Do(func() { close(a.quit) }) }
func (a *fakeApp) Run() error {
	<-a.quit
	return nil
}

func TestNewAppRunsAgainstFakePlatform(t *testing.T) {
	var factoryCalls atomic.Int32
	pApp := newFakeApp()
	app := gfxtest.NewApp(gfx.AppConfig{}, gfxtest.AppBackends{
		Platform: pApp,
		SurfaceFactory: func(gfxtest.PlatformWindow) (gfx.Surface, error) {
			factoryCalls.Add(1)
			return nil, nil
		},
	})
	app.AddWindow(gfx.WindowConfig{Title: "A", Width: 200, Height: 100})
	app.AddPanel(gfx.PanelConfig{Width: 100, Height: 100, StartVisible: true})

	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()

	for i := 0; i < 2; i++ {
		select {
		case <-pApp.opened:
		case <-time.After(5 * time.Second):
			t.Fatalf("surface %d did not open on the fake platform", i)
		}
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
	if got := factoryCalls.Load(); got != 2 {
		t.Fatalf("SurfaceFactory calls = %d, want 2", got)
	}
	for i, w := range pApp.windows {
		if !w.closed.Load() {
			t.Errorf("window %d not closed on shutdown", i)
		}
	}
}

func TestAddTrayUsesProvidedBackend(t *testing.T) {
	pApp := newFakeApp()
	app := gfxtest.NewApp(gfx.AppConfig{}, gfxtest.AppBackends{Platform: pApp})
	mem := tray.NewMemoryTray()
	th := gfxtest.AddTray(app, gfx.TrayConfig{Title: "Hello", Tooltip: "Tip"}, mem)

	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()

	deadline := time.Now().Add(5 * time.Second)
	for mem.Title() != "Hello" && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if got := mem.Title(); got != "Hello" {
		t.Fatalf("MemoryTray title = %q, want Hello", got)
	}
	if th.Tray() == nil {
		t.Fatal("TrayHandle.Tray() is nil")
	}
	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}
	pApp.mu.Lock()
	defer pApp.mu.Unlock()
	if pApp.trays != 0 {
		t.Fatalf("native OpenTray called %d times, want 0", pApp.trays)
	}
}
