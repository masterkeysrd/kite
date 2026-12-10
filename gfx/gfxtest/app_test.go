package gfxtest_test

import (
	"context"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
)

func runApp(t *testing.T, app *gfx.App) func() error {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	return func() error {
		t.Helper()
		app.Quit()
		select {
		case err := <-done:
			return err
		case <-time.After(5 * time.Second):
			t.Fatal("Run did not return after Quit")
			return nil
		}
	}
}

func waitOpened(t *testing.T, fp *gfxtest.FakePlatform) *gfxtest.FakeWindow {
	t.Helper()
	select {
	case w := <-fp.Opened():
		return w
	case <-time.After(5 * time.Second):
		t.Fatal("surface did not open on the fake platform")
		return nil
	}
}

func TestNewAppRunsAgainstFakePlatform(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	app.AddWindow(gfx.WindowConfig{Title: "A", Width: 200, Height: 100, FixedSize: true})
	app.AddPanel(gfx.PanelConfig{Width: 100, Height: 120, StartVisible: true})

	stop := runApp(t, app)
	win := waitOpened(t, fp)
	panel := waitOpened(t, fp)

	if win.Panel() || win.Title() != "A" || win.Resizable() {
		t.Errorf("window = panel %v title %q resizable %v",
			win.Panel(), win.Title(), win.Resizable())
	}
	if w, h := win.Dimensions(); w != 200 || h != 100 {
		t.Errorf("window size = %vx%v, want 200x100", w, h)
	}
	if !panel.Panel() || !panel.Frameless() || !panel.Visible() {
		t.Errorf("panel = panel %v frameless %v visible %v",
			panel.Panel(), panel.Frameless(), panel.Visible())
	}
	if err := stop(); err != nil {
		t.Fatalf("Run: %v", err)
	}
	for i, w := range fp.Windows() {
		if !w.Closed() {
			t.Errorf("window %d not closed on shutdown", i)
		}
	}
}

func TestWindowDefaultsAndHidden(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	app.AddWindow(gfx.WindowConfig{})
	app.AddWindow(gfx.WindowConfig{Hidden: true})
	app.AddPanel(gfx.PanelConfig{})

	stop := runApp(t, app)
	def := waitOpened(t, fp)
	hidden := waitOpened(t, fp)
	panel := waitOpened(t, fp)

	w, h := def.Dimensions()
	if w != 800 || h != 600 || def.Title() != "Kite" {
		t.Errorf("default window = %vx%v %q", w, h, def.Title())
	}
	if !def.Resizable() || !def.Visible() {
		t.Errorf("default window resizable %v visible %v",
			def.Resizable(), def.Visible())
	}
	if hidden.Visible() {
		t.Error("Hidden window opened visible")
	}
	if w, h := panel.Dimensions(); w != 320 || h != 400 || panel.Visible() {
		t.Errorf("default panel = %vx%v visible %v, want 320x400 hidden", w, h, panel.Visible())
	}
	if err := stop(); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestSetTitleReachesPlatform(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	h := app.AddWindow(gfx.WindowConfig{Title: "Before"})
	stop := runApp(t, app)
	win := waitOpened(t, fp)
	select {
	case <-fp.Running():
	case <-time.After(5 * time.Second):
		t.Fatal("app did not reach its event loop")
	}
	h.SetTitle("After")
	eventually(t, func() bool { return win.Title() == "After" }, "the platform title")
	if got := h.State().Title; got != "After" {
		t.Errorf("State.Title = %q, want After", got)
	}
	if got := h.Config().Title; got != "After" {
		t.Errorf("Config.Title = %q, want After", got)
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}

func TestFakePlatformBindTray(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	mem := tray.NewMemoryTray()
	fp.BindTray(mem)
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	th := app.AddTray(gfx.TrayConfig{Title: "Hello", Tooltip: "Tip"})

	stop := runApp(t, app)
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
	if trays := fp.Trays(); len(trays) != 1 || trays[0] != tray.Tray(mem) {
		t.Fatalf("fake platform trays = %v, want the bound MemoryTray", trays)
	}
	if err := stop(); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestFakePlatformHostedAppMenu(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	fp.HostAppMenu()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	app.AddWindow(gfx.WindowConfig{AppMenu: menu.New(menu.Item{ID: "file", Label: "File"})})
	stop := runApp(t, app)
	win := waitOpened(t, fp)
	deadline := time.Now().Add(5 * time.Second)
	for win.AppMenu().IsEmpty() && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if win.AppMenu().IsEmpty() {
		t.Fatal("hosted app menu was not recorded")
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}
