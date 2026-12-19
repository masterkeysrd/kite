package gfx_test

import (
	goruntime "runtime"
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
)

func TestAppMenuHostedRespectsHasAppMenuHost(t *testing.T) {
	// Case 1: Platform has no external AppMenu host (e.g. Windows 11, GNOME Wayland, non-KDE X11).
	// Even with PresentNative, AppMenuHosted remains false and SetAppMenu is not called.
	pAppNoHost := newRig(t, gfx.AppConfig{}, 0)
	appNoHost := pAppNoHost.app

	winNoHost := appNoHost.TestWindow(gfx.WindowConfig{
		Title:       "Win11NoHost",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentNative},
		Menu:        menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"})),
	})

	pAppNoHost.start(t, 1)

	hosted := runtime.AppMenuHosted(testHost(winNoHost))
	if winNoHost.State().AppMenu == gfx.PresentNative || hosted {
		t.Fatal("expected AppMenuHosted() == false when HasAppMenuHost() == false")
	}
	mw1 := pAppNoHost.window(0)

	nativeEmpty := mw1.AppMenu().IsEmpty()

	if !nativeEmpty {
		t.Fatal("expected native AppMenuTarget not to be populated when HasAppMenuHost() == false")
	}
	pAppNoHost.stop(t)

	// Case 2: Platform provides an external AppMenu host (e.g. macOS or KDE Global Menu).
	// AppMenuHosted is true and SetAppMenu is populated even if the context menu is managed.
	pAppHost := newRig(t, gfx.AppConfig{}, backend.CapAppMenu)
	appHost := pAppHost.app

	winHost := appHost.TestWindow(gfx.WindowConfig{
		Title:       "MacHost",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
		Menu:        menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"})),
	})

	pAppHost.start(t, 1)

	pAppHost.check(t, func() bool { return winHost.State().Visible }, "host window visible")

	if winHost.State().AppMenu != gfx.PresentNative ||
		!runtime.AppMenuHosted(testHost(winHost)) {
		t.Fatal("expected AppMenuHosted() == true when HasAppMenuHost() == true")
	}
	mw2 := pAppHost.window(0)
	pAppHost.check(t, func() bool {
		_, ok := mw2.AppMenu().FindByID("new")
		return ok
	}, "AppMenuTarget populated when HasAppMenuHost() == true")
	pAppHost.stop(t)
}

func TestAppMenuPresentationSwitching(t *testing.T) {
	var barHits atomic.Int32
	pApp, _, win, mw, cleanup := osHostedWindow(t, func() { barHits.Add(1) })
	defer cleanup()

	win.Post(func() {
		slot := chrome.NewAppMenu(win, chrome.AppMenuOptions{})
		win.Body().AppendChild(slot.Element())
		slot.Attach()
		testHost(win).Flush()
	})

	primaryMod := key.ModCtrl
	if goruntime.GOOS == "darwin" {
		primaryMod = key.ModSuper
	}

	// Initial Auto on an OS-hosted window: the OS target receives the AppMenu,
	// the presentation is Native, and the AppMenu slot renders nothing.
	pApp.check(t, func() bool {
		_, ok := mw.AppMenu().FindByID("reload")
		return ok
	}, "OS AppMenu target populated under Auto")
	if win.State().AppMenu != gfx.PresentNative {
		t.Fatal("expected State().AppMenu == Native under Auto on an OS-hosted window")
	}
	if hasElement(t, win, "kite-menubar") {
		t.Fatal("expected the AppMenu slot to render nothing while the OS hosts the AppMenu")
	}

	win.Post(func() {
		win.SetAppMenuForm(gfx.AppMenuBar)
	})
	pApp.check(t, func() bool {
		return hasElement(t, win, "kite-menubar")
	}, "AppMenu slot to render a bar under Managed")
	pApp.check(t, func() bool {
		_, ok := mw.AppMenu().FindByID("reload")
		return ok
	}, "OS menu retained with explicit form")
	if !onLoop(t, win, func() bool { return runtime.AppMenuHosted(testHost(win)) }) {
		t.Fatal("expected engine AppMenuHosted() == true with an explicit form")
	}
	win.Post(func() {
		testHost(win).SendKey(key.Key{Code: 'r', Mod: primaryMod})
	})
	pApp.check(t, func() bool { return barHits.Load() == 1 }, "menu shortcut to fire under Managed")
	if barHits.Load() != 1 {
		t.Fatalf("barHits = %d, want 1: menu shortcut must stay active under Managed", barHits.Load())
	}

	// Switching back to Auto re-populates the OS bar and hides the slot again.
	win.Post(func() {
		win.SetAppMenuForm(gfx.AppMenuAuto)
	})
	pApp.check(t, func() bool {
		_, ok := mw.AppMenu().FindByID("reload")
		return ok
	}, "OS AppMenu target restored under Auto")
	if win.State().AppMenu != gfx.PresentNative {
		t.Fatal("expected State().AppMenu == Native after switching back to Auto")
	}
	pApp.check(t, func() bool {
		return !hasElement(t, win, "kite-menubar")
	}, "AppMenu slot to hide again under Auto")
}

func TestAppMenuSlotMountingChangesNoOSState(t *testing.T) {
	var btnHits atomic.Int32
	pApp, _, win, mw, cleanup := osHostedWindow(t, func() { btnHits.Add(1) })
	defer cleanup()

	var mounted atomic.Bool
	var leading *chrome.AppMenu
	var bar *chrome.TitleBar
	win.Post(func() {
		leading = chrome.NewAppMenu(win, chrome.AppMenuOptions{})
		top := chrome.NewAppMenu(win, chrome.AppMenuOptions{})
		bar = chrome.NewTitleBar(win, chrome.TitleBarOptions{Title: "Coord", Leading: leading.Element()})
		win.Body().AppendChild(element.Box(style.S().Width(style.Px(400)).Height(style.Px(300)),
			bar.Element(), top.Element(),
		))
		bar.Attach()
		leading.Attach()
		top.Attach()
		testHost(win).Flush()
		mounted.Store(testHost(win).Document().GetElementByID("kite-titlebar") != nil)
	})
	pApp.check(t, mounted.Load, "slots to mount")

	primaryMod := key.ModCtrl
	if goruntime.GOOS == "darwin" {
		primaryMod = key.ModSuper
	}

	// Mounting slots changes nothing globally: the OS bar keeps the menu and
	// the slots render nothing while the presentation is Native.
	flushMacros(t, win)

	_, osHasMenu := mw.AppMenu().FindByID("reload")

	hostedByOS := onLoop(t, win, func() bool { return runtime.AppMenuHosted(testHost(win)) })
	if !osHasMenu || !hostedByOS {
		t.Fatal("mounting AppMenu slots changed OS menu hosting")
	}
	if hasElement(t, win, "kite-menubutton") || hasElement(t, win, "kite-menubar") {
		t.Fatal("expected AppMenu slots to render nothing while the OS hosts the AppMenu")
	}

	win.Post(func() { win.SetAppMenuForm(gfx.AppMenuTitleBar) })
	pApp.check(t, func() bool {
		return hasElement(t, win, "kite-menubutton") && !hasElement(t, win, "kite-menubar")
	}, "only the titlebar slot to draw")
	pApp.check(t, func() bool {
		_, ok := mw.AppMenu().FindByID("reload")
		return ok
	}, "OS menu retained with explicit form")
	win.Post(func() {
		testHost(win).SendKey(key.Key{Code: 'r', Mod: primaryMod})
	})
	pApp.check(t, func() bool { return btnHits.Load() == 1 }, "menu shortcut to fire under Managed")

	win.Post(func() {
		leading.Detach()
		bar.SetOptions(chrome.TitleBarOptions{Title: "Coord"})
		testHost(win).Flush()
	})
	pApp.check(t, func() bool {
		return !hasElement(t, win, "kite-menubutton")
	}, "titlebar slot button to unmount")
	if hasElement(t, win, "kite-menubar") {
		t.Fatal("titlebar form must not move into the body")
	}
	if win.State().AppMenuForm != gfx.AppMenuTitleBar || win.State().AppMenu != gfx.PresentNative {
		t.Fatal("unmounting a slot changed the app menu presentation")
	}

	osEmpty := mw.AppMenu().IsEmpty()

	if osEmpty {
		t.Fatal("unmounting a slot cleared the OS menu bar")
	}
}
