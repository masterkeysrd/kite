package gfx_test

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/kitex"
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
		gfx.CreateRoot(win.Body()).Render(gfx.AppMenu.Props(gfx.AppMenuProps{}))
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
	var root *kitex.Root
	slotTree := func(inTitleBar, topLevel bool) kitex.Node {
		var leading = kitex.Empty()
		if inTitleBar {
			leading = gfx.AppMenu.Props(gfx.AppMenuProps{})
		}
		var top = kitex.Empty()
		if topLevel {
			top = gfx.AppMenu.Props(gfx.AppMenuProps{})
		}
		return gfx.View(gfx.ViewProps{
			Style: style.S().Width(style.Px(400)).Height(style.Px(300)),
		},
			gfx.TitleBar.Props(gfx.TitleBarProps{Title: "Coord", Leading: leading}),
			top,
		)
	}
	pApp.post(func() {
		if root == nil {
			root = gfx.CreateRoot(win.Body())
		}
		root.Render(slotTree(true, true))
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
		root.Render(slotTree(false, true))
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

func warningsOf(app *gfx.App, field string) []string {
	var out []string
	for _, w := range app.ResolvedConfig().Warnings {
		if w.Field == field {
			out = append(out, w.Message)
		}
	}
	return out
}

func TestLiveSettersUseTheSurfacesOwnCaps(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	fp.NativeOpacityIn("native")
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	native := app.TestWindow(gfx.WindowConfig{Title: "native"})
	plain := app.TestWindow(gfx.WindowConfig{Title: "plain"})
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	t.Cleanup(func() {
		app.Quit()
		if err := <-done; err != nil {
			t.Errorf("Run: %v", err)
		}
	})
	<-fp.Running()
	waitUntil(t, func() bool {
		return len(fp.Windows()) == 2 && testHost(native).Caps() != 0 && testHost(plain).Caps() != 0
	}, "both windows to report their capabilities")

	native.SetOpacity(0.5)
	waitUntil(t, func() bool { return native.State().Opacity == 0.5 }, "native opacity")
	if got := warningsOf(app, "Opacity"); len(got) != 0 {
		t.Fatalf("a window with native opacity warned: %q", got)
	}

	plain.SetOpacity(0.5)
	waitUntil(t, func() bool { return plain.State().Opacity == 0.5 }, "client-side opacity")
	if got := warningsOf(app, "Opacity"); len(got) != 1 {
		t.Errorf("Opacity warnings = %q, want one for the window without native opacity", got)
	}
}

func openFakeSurfaces(
	t *testing.T,
	fp *gfxtest.FakePlatform,
	cfg gfx.WindowConfig,
) (*gfx.App, *gfx.WindowHandle, *gfx.PanelHandle) {
	t.Helper()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	win := app.TestWindow(cfg)
	panel := app.AddPanel(gfx.PanelConfig{})
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	t.Cleanup(func() {
		app.Quit()
		if err := <-done; err != nil {
			t.Errorf("Run: %v", err)
		}
	})
	<-fp.Running()
	waitUntil(t, func() bool {
		return len(fp.Windows()) == 2 && testHost(win).Caps() != 0 && testHost(panel).Caps() != 0
	}, "both surfaces to report their capabilities")
	return app, win, panel
}

func TestToggleMaximizeRoundTrips(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	_, win, panel := openFakeSurfaces(t, fp, gfx.WindowConfig{})
	windows := fp.Windows()
	tests := []struct {
		name   string
		toggle func()
		state  func() gfx.WindowState
		native *gfxtest.FakeWindow
	}{
		{"window", win.ToggleMaximize, win.State, windows[0]},
		{"panel", panel.ToggleMaximize, panel.State, windows[1]},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.toggle()
			waitUntil(t, func() bool {
				return tc.state().Display == gfx.DisplayStateMaximized && tc.native.Maximized()
			}, "the surface to maximize")
			tc.toggle()
			waitUntil(t, func() bool {
				return tc.state().Display == gfx.DisplayStateNormal && !tc.native.Maximized()
			}, "the surface to restore")
		})
	}
}

func TestToggleMaximizeWithoutWindowManagementWarns(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	fp.NoWindowManagement()
	app, win, _ := openFakeSurfaces(t, fp, gfx.WindowConfig{})

	win.ToggleMaximize()
	waitUntil(t, func() bool { return len(warningsOf(app, "Maximized")) == 1 },
		"a warning for the unsupported toggle")
	if st := win.State(); st.Display != gfx.DisplayStateUnknown {
		t.Errorf("Display = %v, want unknown", st.Display)
	}
	if fp.Windows()[0].Maximized() {
		t.Error("the native window maximized although the backend has no window management")
	}
}

func pressBarControl(t *testing.T, win *gfx.WindowHandle, id string) {
	t.Helper()
	eng := testHost(win)
	run := func(fn func()) {
		t.Helper()
		done := make(chan struct{})
		eng.PostMacro(func() {
			defer close(done)
			fn()
		})
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for the platform loop")
		}
	}
	run(func() {
		bar := chrome.NewTitleBar(win, chrome.TitleBarOptions{Title: "T"})
		win.Body().AppendChild(bar.Element())
	})
	var rect geom.Rect
	waitUntil(t, func() bool {
		found := false
		run(func() {
			if el := eng.Document().GetElementByID(id); el != nil {
				rect, found = el.GetBoundingClientRect()
				found = found && rect.Size.Width > 0
			}
		})
		return found
	}, "the titlebar control to lay out")
	x, y := rect.Origin.X+rect.Size.Width/2, rect.Origin.Y+rect.Size.Height/2
	run(func() {
		eng.SendMouse(x, y, event.ButtonLeft, false, false)
		eng.SendMouse(x, y, event.ButtonLeft, true, false)
	})
}

func TestTitleBarButtonsGoThroughTheWindowHandle(t *testing.T) {
	managed := gfx.WindowConfig{TitleBar: gfx.TitleBarConfig{
		Area:     gfx.TitleBarAreaOverlay,
		Controls: gfx.PresentManaged,
	}}
	t.Run("maximize toggles the window", func(t *testing.T) {
		fp := gfxtest.NewFakePlatform()
		_, win, _ := openFakeSurfaces(t, fp, managed)
		pressBarControl(t, win, "kite-titlebar-maximize")
		waitUntil(t, func() bool {
			return win.State().Display == gfx.DisplayStateMaximized && fp.Windows()[0].Maximized()
		},
			"the titlebar button to maximize the window")
	})
	t.Run("backend without window management warns and keeps state", func(t *testing.T) {
		fp := gfxtest.NewFakePlatform()
		fp.NoWindowManagement()
		app, win, _ := openFakeSurfaces(t, fp, managed)
		pressBarControl(t, win, "kite-titlebar-maximize")
		waitUntil(t, func() bool { return len(warningsOf(app, "Maximized")) == 1 },
			"a warning for the titlebar maximize button")
		if win.State().Display == gfx.DisplayStateMaximized || fp.Windows()[0].Maximized() {
			t.Error("the window maximized although the backend has no window management")
		}
	})
	t.Run("minimize warns on a backend without window management", func(t *testing.T) {
		fp := gfxtest.NewFakePlatform()
		fp.NoWindowManagement()
		app, win, _ := openFakeSurfaces(t, fp, managed)
		pressBarControl(t, win, "kite-titlebar-minimize")
		waitUntil(t, func() bool { return len(warningsOf(app, "Minimized")) == 1 },
			"a warning for the titlebar minimize button")
		if fp.Windows()[0].Minimized() {
			t.Error("the native window minimized although the backend has no window management")
		}
	})
}

func TestAppMenuHostAppearingAndDisappearingRefreshesTheWindow(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	fp.AppMenuHostAbsent()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	win := app.TestWindow(gfx.WindowConfig{
		AppMenu: menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"})),
	})

	var (
		mu      sync.Mutex
		changes []gfx.Changed
	)
	win.OnStateChange(func(_ gfx.WindowState, c gfx.Changed) {
		mu.Lock()
		changes = append(changes, c)
		mu.Unlock()
	})
	appMenuChanges := func() int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, c := range changes {
			if c&gfx.ChangedAppMenu != 0 {
				n++
			}
		}
		return n
	}
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	t.Cleanup(func() {
		app.Quit()
		if err := <-done; err != nil {
			t.Errorf("Run: %v", err)
		}
	})
	<-fp.Running()
	waitUntil(t, func() bool { return len(fp.Windows()) == 1 && testHost(win).Caps() != 0 },
		"the window to report its capabilities")
	waitUntil(t, func() bool { return win.State().Visible }, "initial menu state applied")
	native := fp.Windows()[0]

	if got := win.State().AppMenu; got != gfx.PresentManaged {
		t.Fatalf("AppMenu without a host = %v, want Managed", got)
	}
	if testHost(win).Caps().Has(backend.CapAppMenu) {
		t.Fatal("CapAppMenu set although no host is present")
	}
	before := appMenuChanges()

	native.SetAppMenuHost(true)
	waitUntil(t, func() bool { return win.State().AppMenu == gfx.PresentNative },
		"the app menu to move to the OS once a host appears")
	if !testHost(win).Caps().Has(backend.CapAppMenu) {
		t.Error("CapAppMenu not set after the host appeared")
	}
	waitUntil(t, func() bool { return !native.AppMenu().IsEmpty() },
		"the menu to be handed to the new host")
	waitUntil(t, func() bool { return appMenuChanges() > before },
		"the AppMenu state change after the host appeared")
	if got := appMenuChanges() - before; got != 1 {
		t.Errorf("AppMenu state changes after the host appeared = %d, want 1", got)
	}

	before = appMenuChanges()
	native.SetAppMenuHost(false)
	waitUntil(t, func() bool { return win.State().AppMenu == gfx.PresentManaged },
		"the app menu to return to the window once the host disappears")
	if testHost(win).Caps().Has(backend.CapAppMenu) {
		t.Error("CapAppMenu still set after the host disappeared")
	}
	waitUntil(t, func() bool { return native.AppMenu().IsEmpty() },
		"the OS menu bar to be cleared")
	waitUntil(t, func() bool { return appMenuChanges() > before },
		"the AppMenu state change after the host disappeared")
	if got := appMenuChanges() - before; got != 1 {
		t.Errorf("AppMenu state changes after the host disappeared = %d, want 1", got)
	}
}
