package gfxtest_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
)

func testWindow(a *gfx.App, cfg gfx.WindowConfig) *gfx.WindowHandle {
	w := a.CreateWindow(cfg)
	a.OnStart(func(ctx context.Context) error {
		_, err := w.Open().Await(ctx)
		return err
	})
	return w
}

func TestNewAppClipboard(t *testing.T) {
	for _, supplied := range []bool{false, true} {
		driver := gfxtest.NewDriver()
		var cfg gfx.AppConfig
		var want *clipboard.Memory
		if supplied {
			want = new(clipboard.Memory)
			cfg.Clipboard = want
		}
		app := gfxtest.NewApp(t, cfg, driver)
		if supplied && driver.Clipboard() != nil {
			t.Fatal("driver claimed a supplied provider")
		}
		if !supplied {
			want = driver.Clipboard()
		}
		win := app.CreateWindow(gfx.WindowConfig{})
		defer win.Destroy()
		panel := app.CreatePanel(gfx.PanelConfig{})
		defer panel.Destroy()
		board := win.Platform().Clipboard()
		if want == nil || win.Platform().ClipboardProvider() != want ||
			panel.Platform().ClipboardProvider() != want {
			t.Fatal("window and panel must share the expected test provider")
		}
		panelBoard := panel.Platform().Clipboard()
		if board == nil || panelBoard == nil || panelBoard == board {
			t.Fatal("window and panel must each own a W3C clipboard")
		}
		want.SeedText("notes")
		if got := string(want.RawItems()[0]["text/plain"]); got != "notes" {
			t.Fatalf("clipboard = %q", got)
		}
	}
}

func TestNewAppStrictClipboard(t *testing.T) {
	tests := []struct {
		name    string
		strict  bool
		wantErr error
	}{
		{name: "trusted native app", strict: false},
		{name: "strict W3C policy", strict: true, wantErr: dom.NotAllowedError},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fp := gfxtest.NewDriver()
			app := gfxtest.NewApp(t, gfx.AppConfig{StrictClipboard: tc.strict}, fp)
			win := testWindow(app, gfx.WindowConfig{})

			stop := runApp(t, app)
			waitOpened(t, fp)

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			_, err := win.Platform().Clipboard().WriteText("hello").Await(ctx)
			if !errors.Is(err, tc.wantErr) {
				t.Errorf("WriteText() without a gesture error = %v, want %v", err, tc.wantErr)
			}

			if err := stop(); err != nil {
				t.Fatalf("Run: %v", err)
			}
		})
	}
}

func TestNewAppRunsOnHeadless(t *testing.T) {
	fp := gfxtest.NewDriver()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	first := app.CreateWindow(gfx.WindowConfig{Title: "A", Width: 200, Height: 100, FixedSize: true})
	p := app.CreatePanel(gfx.PanelConfig{Width: 100, Height: 120})
	app.OnStart(func(ctx context.Context) error {
		if _, err := first.Open().Await(ctx); err != nil {
			return err
		}
		_, err := p.Open().Await(ctx)
		return err
	})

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
	checkIdle(t, fp, panel.Visible, "the panel to be shown after creation")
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
	fp := gfxtest.NewDriver()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	first := app.CreateWindow(gfx.WindowConfig{})
	second := app.CreateWindow(gfx.WindowConfig{Hidden: true})
	p := app.CreatePanel(gfx.PanelConfig{Hidden: true})
	app.OnStart(func(ctx context.Context) error {
		if _, err := first.Open().Await(ctx); err != nil {
			return err
		}
		if _, err := second.Open().Await(ctx); err != nil {
			return err
		}
		_, err := p.Open().Await(ctx)
		return err
	})

	stop := runApp(t, app)
	def := waitOpened(t, fp)
	hidden := waitOpened(t, fp)
	panel := waitOpened(t, fp)

	w, h := def.Dimensions()
	if w != 800 || h != 600 || def.Title() != "Kite" {
		t.Errorf("default window = %vx%v %q", w, h, def.Title())
	}
	checkIdle(t, fp, def.Visible, "first frame shown")
	if !def.Resizable() || !def.Visible() {
		t.Errorf("default window resizable %v visible %v",
			def.Resizable(), def.Visible())
	}
	if hidden.Visible() {
		t.Error("Hidden window opened visible")
	}
	if w, h := panel.Dimensions(); w != 320 || h != 400 || panel.Visible() {
		t.Errorf("hidden panel = %vx%v visible %v, want 320x400 hidden", w, h, panel.Visible())
	}
	if err := stop(); err != nil {
		t.Fatalf("Run: %v", err)
	}
}

func TestSetTitleReachesPlatform(t *testing.T) {
	fp := gfxtest.NewDriver()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	h := testWindow(app, gfx.WindowConfig{Title: "Before"})
	stop := runApp(t, app)
	win := waitOpened(t, fp)
	select {
	case <-fp.Running():
	case <-time.After(5 * time.Second):
		t.Fatal("app did not reach its event loop")
	}
	h.SetTitle("After")
	checkIdle(t, fp, func() bool { return win.Title() == "After" }, "the platform title")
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

func TestHeadlessTrayToggle(t *testing.T) {
	fp := gfxtest.NewDriver()
	mem := tray.NewMemoryTray()
	fp.BindTray(mem)
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	th := app.CreateTray(gfx.TrayConfig{Title: "Hello", Tooltip: "Tip"})

	stop := runApp(t, app)
	fp.WaitForIdle()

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

func TestTrayPanelClicksAndBlur(t *testing.T) {
	for _, tc := range []struct {
		name               string
		keep, pin, visible bool
	}{
		{"default", false, false, false},
		{"keep", true, false, true},
		{"pinned", false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fp := gfxtest.NewDriver()
			mem := tray.NewMemoryTray()
			fp.BindTray(mem)
			app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
			p := app.CreatePanel(gfx.PanelConfig{Hidden: true, KeepOpenOnBlur: tc.keep})
			item := app.CreateTray(gfx.TrayConfig{})
			item.OnClick(item.TogglePanel(p))
			app.OnStart(func(ctx context.Context) error {
				_, err := p.Open().Await(ctx)
				return err
			})
			stop := runApp(t, app)
			t.Cleanup(func() {
				if err := stop(); err != nil {
					t.Error(err)
				}
			})
			win := waitOpened(t, fp)
			if win.Visible() {
				t.Fatal("tray panel opened visible")
			}
			anchor := geom.Rect{
				Origin: geom.Point{X: 45, Y: 12},
				Size:   geom.Size{Width: 20, Height: 16},
			}
			click := tray.ClickEvent{Button: event.ButtonLeft, Anchor: anchor, HasAnchor: true}
			mem.Click(click)
			checkIdle(t, fp, win.Visible, "first click")
			if got, ok := win.Anchor(); !ok || got != anchor {
				t.Fatalf("anchor = %v, known = %v, want %v", got, ok, anchor)
			}
			mem.Click(click)
			checkIdle(t, fp, func() bool { return !win.Visible() }, "second click")
			mem.Click(click)
			checkIdle(t, fp, win.Visible, "reopen")
			p.SetPinned(tc.pin)
			win.GainFocus()
			checkIdle(t, fp, func() bool { return p.State().Focused }, "focus")
			win.LoseFocus()
			checkIdle(t, fp, func() bool {
				s := p.State()
				return !s.Focused && s.Visible == tc.visible && win.Visible() == tc.visible
			}, "visibility after blur")
		})
	}
}

func TestFocusedWindowMenu(t *testing.T) {
	makeMenu := func(id string) menu.Menu {
		return menu.New(menu.Item{ID: id, Label: id})
	}
	fp := gfxtest.NewDriver()
	fp.HostAppMenu()
	app := gfxtest.NewApp(t, gfx.AppConfig{Menu: makeMenu("app")}, fp)
	first := app.CreateWindow(gfx.WindowConfig{})
	second := app.CreateWindow(gfx.WindowConfig{Menu: makeMenu("override")})
	app.OnStart(func(ctx context.Context) error {
		if _, err := first.Open().Await(ctx); err != nil {
			return err
		}
		_, err := second.Open().Await(ctx)
		return err
	})
	stop := runApp(t, app)
	t.Cleanup(func() {
		if err := stop(); err != nil {
			t.Error(err)
		}
	})
	a, b := waitOpened(t, fp), waitOpened(t, fp)
	for _, step := range []struct {
		action  func()
		focused *gfx.WindowHandle
		want    string
	}{
		{a.GainFocus, first, "app"},
		{b.GainFocus, second, "override"},
		{func() { app.SetMenu(makeMenu("changed")) }, second, "override"},
		{a.GainFocus, first, "changed"},
		{func() { second.SetMenu(makeMenu("local")) }, first, "changed"},
		{b.GainFocus, second, "local"},
		{func() { second.SetMenu(menu.Menu{}) }, second, "changed"},
		{func() { app.SetMenu(makeMenu("latest")) }, second, "latest"},
	} {
		step.action()
		checkIdle(t, fp, func() bool {
			_, ok := fp.GlobalMenu().FindByID(step.want)
			return ok && app.FocusedWindow() == step.focused
		}, "focused menu: "+step.want)
	}
}

func TestHeadlessHostedAppMenu(t *testing.T) {
	fp := gfxtest.NewDriver()
	fp.HostAppMenu()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	testWindow(app, gfx.WindowConfig{Menu: menu.New(menu.Item{ID: "file", Label: "File"})})
	stop := runApp(t, app)
	win := waitOpened(t, fp)
	fp.WaitForIdle()

	if win.AppMenu().IsEmpty() {
		t.Fatal("hosted app menu was not recorded")
	}
	if err := stop(); err != nil {
		t.Fatal(err)
	}
}
