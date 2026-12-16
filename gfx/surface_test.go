package gfx_test

import (
	"context"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/host"
)

func TestAppMenuHostedRespectsHasAppMenuHost(t *testing.T) {
	// Case 1: Platform has no external AppMenu host (e.g. Windows 11, GNOME Wayland, non-KDE X11).
	// Even with PresentNative, AppMenuHosted remains false and SetAppMenu is not called.
	pAppNoHost := newMockPlatformApp()
	pAppNoHost.hasAppMenuHost = false
	appNoHost := newMockApp(t, gfx.AppConfig{}, pAppNoHost)

	winNoHost := appNoHost.TestWindow(gfx.WindowConfig{
		Title:       "Win11NoHost",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentNative},
		AppMenu:     menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"})),
	})

	done1 := make(chan error, 1)
	go func() { done1 <- appNoHost.Run(context.Background()) }()
	waitWindow(winNoHost)

	if winNoHost.State().AppMenu == gfx.PresentNative || host.AppMenuHosted(testHost(winNoHost)) {
		t.Fatal("expected AppMenuHosted() == false when HasAppMenuHost() == false")
	}
	mw1 := pAppNoHost.windows[0]
	mw1.mu.Lock()
	nativeEmpty := mw1.appMenu.IsEmpty()
	mw1.mu.Unlock()
	if !nativeEmpty {
		t.Fatal("expected native AppMenuTarget not to be populated when HasAppMenuHost() == false")
	}
	appNoHost.Quit()
	if err := <-done1; err != nil {
		t.Fatalf("appNoHost.Run error: %v", err)
	}

	// Case 2: Platform provides an external AppMenu host (e.g. macOS or KDE Global Menu).
	// AppMenuHosted is true and SetAppMenu is populated even if the context menu is managed.
	pAppHost := newMockPlatformApp()
	pAppHost.hasAppMenuHost = true
	appHost := newMockApp(t, gfx.AppConfig{}, pAppHost)

	winHost := appHost.TestWindow(gfx.WindowConfig{
		Title:       "MacHost",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentManaged},
		AppMenu:     menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"})),
	})

	done2 := make(chan error, 1)
	go func() { done2 <- appHost.Run(context.Background()) }()
	waitWindow(winHost)
	waitUntil(t, func() bool { return winHost.State().Visible }, "host window visible")

	if winHost.State().AppMenu != gfx.PresentNative || !host.AppMenuHosted(testHost(winHost)) {
		t.Fatal("expected AppMenuHosted() == true when HasAppMenuHost() == true")
	}
	mw2 := pAppHost.windows[0]
	waitUntil(t, func() bool {
		mw2.mu.Lock()
		defer mw2.mu.Unlock()
		_, ok := mw2.appMenu.FindByID("new")
		return ok
	}, "AppMenuTarget populated when HasAppMenuHost() == true")
	appHost.Quit()
	if err := <-done2; err != nil {
		t.Fatalf("appHost.Run error: %v", err)
	}
}

func TestAppMenuPresentationSwitching(t *testing.T) {
	var barHits atomic.Int32
	pApp, _, win, mw, cleanup := osHostedWindow(t, func() { barHits.Add(1) })
	defer cleanup()

	pApp.post(func() {
		slot := chrome.NewAppMenu(win, chrome.AppMenuOptions{})
		win.Body().AppendChild(slot.Element())
		slot.Attach()
		testHost(win).Flush()
	})

	primaryMod := key.ModCtrl
	if runtime.GOOS == "darwin" {
		primaryMod = key.ModSuper
	}

	// Initial Auto on an OS-hosted window: the OS target receives the AppMenu,
	// the presentation is Native, and the AppMenu slot renders nothing.
	waitUntil(t, func() bool {
		mw.mu.Lock()
		defer mw.mu.Unlock()
		_, ok := mw.appMenu.FindByID("reload")
		return ok
	}, "OS AppMenu target populated under Auto")
	if win.State().AppMenu != gfx.PresentNative {
		t.Fatal("expected State().AppMenu == Native under Auto on an OS-hosted window")
	}
	if hasElement(t, pApp, win, "kite-menubar") {
		t.Fatal("expected the AppMenu slot to render nothing while the OS hosts the AppMenu")
	}

	// Switching to Managed clears the OS bar, renders the slot in-window and
	// keeps compiled shortcuts alive.
	pApp.post(func() {
		win.SetAppMenuPresentation(gfx.PresentManaged)
	})
	waitUntil(t, func() bool {
		return hasElement(t, pApp, win, "kite-menubar")
	}, "AppMenu slot to render a bar under Managed")
	waitUntil(t, func() bool {
		mw.mu.Lock()
		defer mw.mu.Unlock()
		return mw.appMenu.IsEmpty()
	}, "OS AppMenu target cleared under Managed")
	if onLoop(t, pApp, func() bool { return host.AppMenuHosted(testHost(win)) }) {
		t.Fatal("expected engine AppMenuHosted() == false under Managed")
	}
	pApp.post(func() {
		testHost(win).SendKey(key.Key{Code: 'r', Mod: primaryMod})
	})
	waitUntil(t, func() bool { return barHits.Load() == 1 }, "menu shortcut to fire under Managed")
	if barHits.Load() != 1 {
		t.Fatalf("barHits = %d, want 1: menu shortcut must stay active under Managed", barHits.Load())
	}

	// Switching back to Auto re-populates the OS bar and hides the slot again.
	pApp.post(func() {
		win.SetAppMenuPresentation(gfx.PresentAuto)
	})
	waitUntil(t, func() bool {
		mw.mu.Lock()
		defer mw.mu.Unlock()
		_, ok := mw.appMenu.FindByID("reload")
		return ok
	}, "OS AppMenu target restored under Auto")
	if win.State().AppMenu != gfx.PresentNative {
		t.Fatal("expected State().AppMenu == Native after switching back to Auto")
	}
	waitUntil(t, func() bool {
		return !hasElement(t, pApp, win, "kite-menubar")
	}, "AppMenu slot to hide again under Auto")
}

func TestAppMenuSlotMountingChangesNoOSState(t *testing.T) {
	var btnHits atomic.Int32
	pApp, _, win, mw, cleanup := osHostedWindow(t, func() { btnHits.Add(1) })
	defer cleanup()

	var mounted atomic.Bool
	var leading *chrome.AppMenu
	var bar *chrome.TitleBar
	pApp.post(func() {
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
	waitUntil(t, mounted.Load, "slots to mount")

	primaryMod := key.ModCtrl
	if runtime.GOOS == "darwin" {
		primaryMod = key.ModSuper
	}

	// Mounting slots changes nothing globally: the OS bar keeps the menu and
	// the slots render nothing while the presentation is Native.
	flushMacros(t, win)
	mw.mu.Lock()
	_, osHasMenu := mw.appMenu.FindByID("reload")
	mw.mu.Unlock()
	if !osHasMenu || !onLoop(t, pApp, func() bool { return host.AppMenuHosted(testHost(win)) }) {
		t.Fatal("mounting AppMenu slots changed OS menu hosting")
	}
	if hasElement(t, pApp, win, "kite-menubutton") || hasElement(t, pApp, win, "kite-menubar") {
		t.Fatal("expected AppMenu slots to render nothing while the OS hosts the AppMenu")
	}

	// Under Managed the slot picks a button inside the titlebar and a bar at
	// the top level.
	pApp.post(func() { win.SetAppMenuPresentation(gfx.PresentManaged) })
	waitUntil(t, func() bool {
		return hasElement(t, pApp, win, "kite-menubutton") && hasElement(t, pApp, win, "kite-menubar")
	}, "titlebar slot to render a button and the top-level slot a bar")
	waitUntil(t, func() bool {
		mw.mu.Lock()
		defer mw.mu.Unlock()
		return mw.appMenu.IsEmpty()
	}, "OS AppMenu target cleared under Managed")
	pApp.post(func() {
		testHost(win).SendKey(key.Key{Code: 'r', Mod: primaryMod})
	})
	waitUntil(t, func() bool { return btnHits.Load() == 1 }, "menu shortcut to fire under Managed")

	// Unmounting the titlebar slot removes only its button: the presentation
	// and the OS bar stay as resolution left them.
	pApp.post(func() {
		leading.Detach()
		bar.SetOptions(chrome.TitleBarOptions{Title: "Coord"})
		testHost(win).Flush()
	})
	waitUntil(t, func() bool {
		return !hasElement(t, pApp, win, "kite-menubutton")
	}, "titlebar slot button to unmount")
	if !hasElement(t, pApp, win, "kite-menubar") {
		t.Fatal("expected the top-level slot to keep its bar")
	}
	if win.State().AppMenu != gfx.PresentManaged {
		t.Fatal("unmounting a slot changed the app menu presentation")
	}
	mw.mu.Lock()
	osEmpty := mw.appMenu.IsEmpty()
	mw.mu.Unlock()
	if !osEmpty {
		t.Fatal("unmounting a slot repopulated the OS menu bar")
	}
}
