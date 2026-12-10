package gfx

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
)

type runFakeWindow struct{}

func (runFakeWindow) SurfaceHandle() uintptr            { return 0 }
func (runFakeWindow) Size() (float32, float32, float32) { return 100, 100, 1 }
func (runFakeWindow) SetTitle(string)                   {}
func (runFakeWindow) SetCursor(style.CursorShape)       {}
func (runFakeWindow) ColorScheme() event.ColorScheme    { return event.ColorSchemeLight }
func (runFakeWindow) Wake()                             {}
func (runFakeWindow) Run(platform.Handler) error        { return nil }
func (runFakeWindow) Close()                            {}

type runFakeApp struct {
	mu      sync.Mutex
	opts    []platform.WindowOptions
	tray    *tray.MemoryTray
	quit    chan struct{}
	once    sync.Once
	started chan struct{}
}

var _ platform.App = (*runFakeApp)(nil)

func (a *runFakeApp) OpenWindow(
	o platform.WindowOptions,
	_ platform.Handler,
) (platform.Window, error) {
	a.mu.Lock()
	a.opts = append(a.opts, o)
	a.mu.Unlock()
	return runFakeWindow{}, nil
}
func (a *runFakeApp) OpenTray() (tray.Tray, error) { return a.tray, nil }
func (*runFakeApp) Wake()                          {}
func (a *runFakeApp) Quit()                        { a.once.Do(func() { close(a.quit) }) }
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
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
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
	if panel.Visible() {
		t.Error("tray panel must start hidden")
	}
	fake.tray.Click(tray.ClickEvent{Button: tray.ButtonLeft})
	if !panel.Visible() {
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
