package gfx_test

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
)

func TestManagedContextMenuSkipsNativeContextMenu(t *testing.T) {
	pApp := newRig(t, gfx.AppConfig{}, backend.CapAppMenu|backend.CapContextMenu)
	app := pApp.app

	initialMenu := menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"}))
	win := app.TestWindow(gfx.WindowConfig{
		Title:       "CustomContextMenus",
		Width:       500,
		Height:      360,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
		Menu:        initialMenu,
	})

	pApp.start(t, 1)
	defer pApp.stop(t)
	mw := pApp.window(0)
	openedWithAppMenu := mw.OpenedWithAppMenu()

	// A managed context menu must NEVER suppress AppMenu hosting or WindowOptions.AppMenu.
	if !openedWithAppMenu {
		t.Fatal("expected a managed context menu to still pass WindowOptions.AppMenu to native window")
	}
	inspect := func(check func(*runtime.Window) bool) bool {
		answer := make(chan bool, 1)
		win.Post(func() { answer <- check(testHost(win)) })
		return <-answer
	}
	if win.State().AppMenu != gfx.PresentNative || !inspect(runtime.AppMenuHosted) {
		t.Fatal("expected the app menu to stay OS-hosted under a managed context menu")
	}

	// Updating AppMenu still pushes to the native AppMenuTarget even under a managed context menu.
	win.Post(func() {
		win.SetMenu(menu.New(menu.Submenu("Edit", menu.Item{ID: "copy", Label: "Copy"})))
	})
	pApp.check(t, func() bool {
		_, ok := mw.AppMenu().FindByID("copy")
		return ok
	}, "native AppMenuTarget updated under a managed context menu")
	if !inspect(func(e *runtime.Window) bool {
		_, ok := e.AppMenu().FindByID("copy")
		return ok
	}) {
		t.Fatal("expected engine AppMenu to retain items")
	}

	// Context menu must bypass native ContextMenuTarget and open Kite's overlay instead.
	var clicked atomic.Int32
	ctxMenu := menu.New(menu.Item{ID: "act", Label: "Custom Action", OnClick: func() { clicked.Add(1) }})
	win.Post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 40, Y: 40}, gfx.ContextMenuOptions{})
	})
	pApp.check(t, func() bool {
		return inspect(func(e *runtime.Window) bool {
			_, _, open := runtime.ContextMenu(e)
			return open
		})
	}, "Kite overlay context menu to open")

	if got := mw.ContextMenuCount(); got != 0 {
		t.Fatalf("native ContextMenuTarget calls = %d, want 0 under a managed context menu", got)
	}
	win.Post(func() {
		testHost(win).SendKey(key.Key{Code: key.KeyDown})
		testHost(win).SendKey(key.Key{Code: key.KeyEnter})
	})

	pApp.check(t, func() bool { return clicked.Load() == 1 }, "overlay context menu callback")

	// Switching live to PresentNative restores native ContextMenuTarget without clearing
	// AppMenu. Native rather than Auto: Auto follows the host OS's Traits, and only
	// macOS prefers native context menus, so Auto stays Managed on Linux and Windows.
	win.Post(func() {
		win.SetContextMenuPresentation(gfx.PresentNative)
	})
	pApp.check(t, func() bool {
		return win.Config().ContextMenu.Presentation == gfx.PresentNative
	}, "context menu presentation updated to Native")
	flushMacros(t, win)

	win.Post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 40, Y: 40}, gfx.ContextMenuOptions{})
	})
	pApp.check(
		t,
		func() bool { return mw.ContextMenuCount() == 1 },
		"native ContextMenuTarget invoked after switch",
	)

	_, appMenuStillPopulated := mw.AppMenu().FindByID("copy")

	if !appMenuStillPopulated || win.State().AppMenu != gfx.PresentNative {
		t.Fatal("expected AppMenu hosting to remain intact after SetContextMenuPresentation")
	}

	// Switching live back to PresentManaged still keeps AppMenu hosted while bypassing native ContextMenuTarget.
	win.Post(func() {
		win.SetContextMenuPresentation(gfx.PresentManaged)
	})
	pApp.check(t, func() bool {
		return win.Config().ContextMenu.Presentation == gfx.PresentManaged
	}, "context menu presentation updated back to Managed")
	flushMacros(t, win)
	win.Post(func() {
		win.ShowContextMenu(ctxMenu, gfx.Point{X: 40, Y: 40}, gfx.ContextMenuOptions{})
	})
	pApp.check(t, func() bool {
		return inspect(func(e *runtime.Window) bool {
			_, _, open := runtime.ContextMenu(e)
			return open
		})
	}, "overlay context menu reopened after switching back to Custom")
	if got := mw.ContextMenuCount(); got != 1 {
		t.Fatalf("native ContextMenuTarget calls = %d, want 1 after switching back to Custom", got)
	}
	if win.State().AppMenu != gfx.PresentNative {
		t.Fatal("expected the app menu to stay OS-hosted after switching back to PresentManaged")
	}
}

func TestInWindowMenuBarDropdownsWorkUnderPresentAuto(t *testing.T) {
	pApp := newRig(t, gfx.AppConfig{}, backend.CapScreenCoords)
	app := pApp.app

	win := app.TestWindow(gfx.WindowConfig{
		Title:       "Main",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentAuto},
	})

	pApp.start(t, 1)
	defer pApp.stop(t)
	pApp.window(0).SetPosition(100, 80)

	barMenu := menu.New(
		menu.Item{ID: "file", Label: "File", Submenu: menu.New(menu.Item{ID: "mb-new", Label: "New"})},
	)
	var mounted atomic.Bool
	win.Post(func() {
		bar := chrome.NewMenuBar(win, barMenu, chrome.MenuBarOptions{})
		win.Body().AppendChild(element.Box(bar.Element()).WithID("auto-bar"))
		testHost(win).Flush()
		mounted.Store(testHost(win).Document().GetElementByID("kite-menubar-item-file") != nil)
	})
	pApp.check(t, mounted.Load, "MenuBar mounted")

	win.Post(func() {
		fileBtn := testHost(win).Document().GetElementByID("kite-menubar-item-file")
		r, ok := fileBtn.GetBoundingClientRect()
		if !ok {
			return
		}
		cx, cy := r.Origin.X+r.Size.Width/2, r.Origin.Y+r.Size.Height/2
		testHost(win).SendMouse(cx, cy, mouse.ButtonLeft, mouse.ActionDown)
	})
	pApp.check(t, func() bool {
		return pApp.windowCount() == 2 && pApp.window(1).Visible()
	}, "in-window MenuBar floating dropdown to open under PresentAuto")

	popupWin := pApp.window(1)

	if popupWin.Backdrop() != gfx.BackdropPanel {
		t.Fatalf("floating MenuBar dropdown backdrop = %v, want BackdropPanel", popupWin.Backdrop())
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

func runManagedAppMenuWindow(t *testing.T) (*managedMenuRig, *gfx.App, *gfx.WindowHandle) {
	t.Helper()
	pApp := newRig(t, gfx.AppConfig{}, 0)
	app := pApp.app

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

	pApp.start(t, 1)
	t.Cleanup(func() { pApp.stop(t) })

	return pApp, app, win
}

func TestManagedAppMenuWithoutSlotWarnsOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		pApp, app, win := runManagedAppMenuWindow(t)
		<-time.After(time.Second)
		pApp.check(t, func() bool { return appMenuWarnings(app) == 1 }, "the missing slot warning")
		onLoop(t, win, func() int {
			win.CheckMenuSlot()

			return appMenuWarnings(app)
		})
		if n := appMenuWarnings(app); n != 1 {
			t.Fatalf("recorded %d AppMenu warnings, want exactly 1", n)
		}
		if win.State().AppMenu != gfx.PresentManaged {
			t.Fatalf("State().AppMenu = %v, want Managed", win.State().AppMenu)
		}
	})
}

func TestManagedAppMenuWithSlotDoesNotWarn(t *testing.T) {
	_, app, win := runManagedAppMenuWindow(t)
	win.Post(func() {
		slot := chrome.NewAppMenu(win, chrome.AppMenuOptions{})
		win.Body().AppendChild(slot.Element())
		slot.Attach()
		testHost(win).Flush()
	})
	onLoop(t, win, func() int {
		win.CheckMenuSlot()
		return appMenuWarnings(app)
	})
	if n := appMenuWarnings(app); n != 0 {
		t.Fatalf("recorded %d AppMenu warnings with a slot mounted, want 0", n)
	}
}

func TestNativeContextMenuFallsBackToManagedWithWarning(t *testing.T) {
	pApp := newRig(t, gfx.AppConfig{}, backend.CapChildPopupWindow)
	app := pApp.app

	win := app.TestWindow(gfx.WindowConfig{
		Title:       "Fallback",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentNative},
	})

	pApp.start(t, 1)
	defer pApp.stop(t)

	warned := func() int {
		n := 0
		for _, w := range app.ResolvedConfig().Warnings {
			if w.Field == "ContextMenu" {
				n++
			}
		}
		return n
	}
	pApp.check(t, func() bool { return warned() == 1 }, "ContextMenu fallback warning")
	if got := win.State().ContextMenu; got != gfx.PresentManaged {
		t.Fatalf("State().ContextMenu = %v, want Managed on a backend without native menus", got)
	}

	m := menu.New(menu.Item{ID: "one", Label: "One"})
	win.Post(func() {
		win.ShowContextMenu(m, geom.Point{X: 20, Y: 20}, gfx.ContextMenuOptions{
			Renderer: &chrome.DefaultMenuRenderer{},
		})
	})
	pApp.check(t, func() bool {
		return pApp.windowCount() == 2 && pApp.window(1).Visible()
	}, "managed popup with a renderer")
	if n := warned(); n != 1 {
		t.Fatalf("opening with a renderer recorded %d ContextMenu warnings, want still 1", n)
	}
}
