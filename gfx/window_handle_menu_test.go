package gfx_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/internal/gfx/host"
)

func TestManagedContextMenuSkipsNativeContextMenu(t *testing.T) {
	pApp := newMockPlatformApp()
	pApp.hasAppMenuHost = true
	app := newMockApp(t, gfx.AppConfig{}, pApp)

	initialMenu := menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"}))
	win := app.TestWindow(gfx.WindowConfig{
		Title:       "CustomContextMenus",
		Width:       500,
		Height:      360,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
		Menu:        initialMenu,
	})

	pApp.hostOn(testHost(win))

	done := make(chan error, 1)
	go func() {
		done <- app.Run(context.Background())
	}()

	waitUntil(t, func() bool {
		pApp.mu.Lock()
		defer pApp.mu.Unlock()
		return len(pApp.windows) == 1
	}, "custom-context-menu window to open")

	pApp.mu.Lock()
	mw := pApp.windows[0]
	mw.mu.Lock()
	mw.nativeCtxMenu = true
	openedWithAppMenu := mw.opts.AppMenu != nil
	mw.mu.Unlock()
	pApp.mu.Unlock()

	// A managed context menu must NEVER suppress AppMenu hosting or WindowOptions.AppMenu.
	if !openedWithAppMenu {
		t.Fatal("expected a managed context menu to still pass WindowOptions.AppMenu to native window")
	}
	inspect := func(check func(*host.Window) bool) bool {
		answer := make(chan bool, 1)
		win.Post(func() { answer <- check(testHost(win)) })
		return <-answer
	}
	if win.State().AppMenu != gfx.PresentNative || !inspect(host.AppMenuHosted) {
		t.Fatal("expected the app menu to stay OS-hosted under a managed context menu")
	}

	// Updating AppMenu still pushes to the native AppMenuTarget even under a managed context menu.
	pApp.post(func() {
		win.SetMenu(menu.New(menu.Submenu("Edit", menu.Item{ID: "copy", Label: "Copy"})))
	})
	waitUntil(t, func() bool {
		mw.mu.Lock()
		defer mw.mu.Unlock()
		_, ok := mw.appMenu.FindByID("copy")
		return ok
	}, "native AppMenuTarget updated under a managed context menu")
	if !inspect(func(e *host.Window) bool {
		_, ok := e.AppMenu().FindByID("copy")
		return ok
	}) {
		t.Fatal("expected engine AppMenu to retain items")
	}

	// Context menu must bypass native ContextMenuTarget and open Kite's overlay instead.
	var clicked atomic.Int32
	ctxMenu := menu.New(menu.Item{ID: "act", Label: "Custom Action", OnClick: func() { clicked.Add(1) }})
	pApp.post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 40, Y: 40}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool {
		return inspect(func(e *host.Window) bool {
			_, _, open := host.ContextMenu(e)
			return open
		})
	}, "Kite overlay context menu to open")

	if got := mw.ctxMenuCalls.Load(); got != 0 {
		t.Fatalf("native ContextMenuTarget calls = %d, want 0 under a managed context menu", got)
	}
	triggered := make(chan bool, 1)
	pApp.post(func() {
		triggered <- testHost(win).TriggerMenu("act")
	})
	if !<-triggered {
		t.Fatal("expected TriggerMenu(act) to succeed on overlay context menu")
	}
	waitUntil(t, func() bool { return clicked.Load() == 1 }, "overlay context menu callback")

	// Switching live to PresentNative restores native ContextMenuTarget without clearing
	// AppMenu. Native rather than Auto: Auto follows the host OS's Traits, and only
	// macOS prefers native context menus, so Auto stays Managed on Linux and Windows.
	pApp.post(func() {
		win.SetContextMenuPresentation(gfx.PresentNative)
	})
	waitUntil(t, func() bool {
		return win.Config().ContextMenu.Presentation == gfx.PresentNative
	}, "context menu presentation updated to Native")
	flushMacros(t, win)

	pApp.post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 40, Y: 40}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool { return mw.ctxMenuCalls.Load() == 1 }, "native ContextMenuTarget invoked after switch")
	mw.mu.Lock()
	_, appMenuStillPopulated := mw.appMenu.FindByID("copy")
	mw.mu.Unlock()
	if !appMenuStillPopulated || win.State().AppMenu != gfx.PresentNative {
		t.Fatal("expected AppMenu hosting to remain intact after SetContextMenuPresentation")
	}

	// Switching live back to PresentManaged still keeps AppMenu hosted while bypassing native ContextMenuTarget.
	pApp.post(func() {
		win.SetContextMenuPresentation(gfx.PresentManaged)
	})
	waitUntil(t, func() bool {
		return win.Config().ContextMenu.Presentation == gfx.PresentManaged
	}, "context menu presentation updated back to Managed")
	flushMacros(t, win)
	pApp.post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 40, Y: 40}, gfx.ContextMenuOptions{})
	})
	waitUntil(t, func() bool {
		return inspect(func(e *host.Window) bool {
			_, _, open := host.ContextMenu(e)
			return open
		})
	}, "overlay context menu reopened after switching back to Custom")
	if got := mw.ctxMenuCalls.Load(); got != 1 {
		t.Fatalf("native ContextMenuTarget calls = %d, want 1 after switching back to Custom", got)
	}
	if win.State().AppMenu != gfx.PresentNative {
		t.Fatal("expected the app menu to stay OS-hosted after switching back to PresentManaged")
	}

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
}

func TestInWindowMenuBarDropdownsWorkUnderPresentAuto(t *testing.T) {
	baseApp := newMockPlatformApp()
	pApp := &mockScreenCoordsApp{
		mockPlatformApp: baseApp,
		origin:          geom.Point{X: 100, Y: 80},
	}
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	win := app.TestWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentAuto},
	})

	baseApp.hostOn(testHost(win))

	done := make(chan error, 1)
	go func() {
		done <- app.Run(context.Background())
	}()
	<-baseApp.ready

	barMenu := menu.New(
		menu.Item{ID: "file", Label: "File", Submenu: menu.New(menu.Item{ID: "mb-new", Label: "New"})},
	)
	var mounted atomic.Bool
	pApp.post(func() {
		bar := chrome.NewMenuBar(win, barMenu, chrome.MenuBarOptions{})
		win.Body().AppendChild(element.Box(bar.Element()).WithID("auto-bar"))
		testHost(win).Flush()
		mounted.Store(testHost(win).Document().GetElementByID("kite-menubar-item-file") != nil)
	})
	waitUntil(t, mounted.Load, "MenuBar mounted")

	pApp.post(func() {
		fileBtn := testHost(win).Document().GetElementByID("kite-menubar-item-file")
		r, ok := fileBtn.GetBoundingClientRect()
		if !ok {
			return
		}
		cx, cy := r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2
		testHost(win).SendMouse(cx, cy, event.ButtonLeft, false, false)
	})
	waitUntil(t, func() bool {
		baseApp.mu.Lock()
		defer baseApp.mu.Unlock()
		return len(baseApp.windows) == 2 && baseApp.windows[1].Visible()
	}, "in-window MenuBar floating dropdown to open under PresentAuto")

	baseApp.mu.Lock()
	popupWin := baseApp.windows[1]
	baseApp.mu.Unlock()
	if popupWin.opts.Backdrop != gfx.BackdropPanel {
		t.Fatalf("floating MenuBar dropdown backdrop = %v, want BackdropPanel", popupWin.opts.Backdrop)
	}

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("app.Run error: %v", err)
	}
}

func appMenuWarnings(app *gfx.App) int {
	n := 0
	for _, w := range app.ResolvedConfig().Warnings {
		if w.Field == "AppMenu" {
			n++
		}
	}
	return n
}

func runManagedAppMenuWindow(t *testing.T) (*mockPlatformApp, *gfx.App, *gfx.WindowHandle) {
	t.Helper()
	pApp := newMockPlatformApp()
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	win := app.TestWindow(gfx.WindowConfig{
		Title:   "Managed",
		Width:   400,
		Height:  300,
		AppMenu: gfx.AppMenuBar,
		Menu: menu.New(
			menu.Item{
				ID: "file", Label: "&File", Kind: menu.KindSubmenu,
				Submenu: menu.New(menu.Item{ID: "open", Label: "Open"}),
			},
			menu.Item{
				ID: "edit", Label: "&Edit", Kind: menu.KindSubmenu,
				Submenu: menu.New(menu.Item{ID: "copy", Label: "Copy"}),
			},
		),
	})

	pApp.hostOn(testHost(win))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("app did not stop")
		}
	})
	waitWindow(win)
	return pApp, app, win
}

func TestManagedAppMenuWithoutSlotWarnsOnce(t *testing.T) {
	pApp, app, win := runManagedAppMenuWindow(t)
	waitUntil(t, func() bool { return appMenuWarnings(app) == 1 }, "the missing slot warning")
	onLoop(t, pApp, func() int {
		win.CheckMenuSlot()
		return appMenuWarnings(app)
	})
	if n := appMenuWarnings(app); n != 1 {
		t.Fatalf("recorded %d AppMenu warnings, want exactly 1", n)
	}
	if win.State().AppMenu != gfx.PresentManaged {
		t.Fatalf("State().AppMenu = %v, want Managed", win.State().AppMenu)
	}
}

func TestManagedAppMenuWithSlotDoesNotWarn(t *testing.T) {
	pApp, app, win := runManagedAppMenuWindow(t)
	pApp.post(func() {
		slot := chrome.NewAppMenu(win, chrome.AppMenuOptions{})
		win.Body().AppendChild(slot.Element())
		slot.Attach()
		testHost(win).Flush()
	})
	onLoop(t, pApp, func() int {
		win.CheckMenuSlot()
		return appMenuWarnings(app)
	})
	if n := appMenuWarnings(app); n != 0 {
		t.Fatalf("recorded %d AppMenu warnings with a slot mounted, want 0", n)
	}
}

func TestNativeContextMenuFallsBackToManagedWithWarning(t *testing.T) {
	baseApp := newMockPlatformApp()
	pApp := &mockWaylandApp{mockPlatformApp: baseApp}
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	win := app.TestWindow(gfx.WindowConfig{
		Title:       "Fallback",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentNative},
	})

	baseApp.hostOn(testHost(win))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- app.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("app did not stop")
		}
	})
	<-baseApp.ready

	warned := func() int {
		n := 0
		for _, w := range app.ResolvedConfig().Warnings {
			if w.Field == "ContextMenu" {
				n++
			}
		}
		return n
	}
	waitUntil(t, func() bool { return warned() == 1 }, "ContextMenu fallback warning")
	if got := win.State().ContextMenu; got != gfx.PresentManaged {
		t.Fatalf("State().ContextMenu = %v, want Managed on a backend without native menus", got)
	}

	m := menu.New(menu.Item{ID: "one", Label: "One"})
	pApp.post(func() {
		win.ShowContextMenu(m, geom.Point{X: 20, Y: 20}, gfx.ContextMenuOptions{
			Renderer: &chrome.DefaultMenuRenderer{},
		})
	})
	waitUntil(t, func() bool {
		pApp.mu.Lock()
		mw := pApp.mainWin
		pApp.mu.Unlock()
		if mw == nil {
			return false
		}
		mw.popupMu.Lock()
		defer mw.popupMu.Unlock()
		return len(mw.popups) == 1 && mw.popups[0].Visible()
	}, "managed popup with a renderer")
	if n := warned(); n != 1 {
		t.Fatalf("opening with a renderer recorded %d ContextMenu warnings, want still 1", n)
	}
}
