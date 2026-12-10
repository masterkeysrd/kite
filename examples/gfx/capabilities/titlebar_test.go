package main

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
)

// TestCustomTitleBarToggleRendersTitleBarAndMenuButton verifies the Appearance
// "TitleBar: Native | Custom (≡)" toggle mounts the Kite-drawn gfx.TitleBar
// with a hamburger gfx.MenuButton, and that activating an action through the
// hamburger menu works end to end.
func TestCustomTitleBarToggleRendersTitleBarAndMenuButton(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, mainWindowWidth, mainWindowHeight)
	env.Render(App.Props(AppProps{Store: store}))

	if env.GetNodeByID("cap-titlebar") != nil {
		t.Fatal("expected no TitleBar before toggling Custom (≡)")
	}
	click(t, env, "nav-appearance")
	if env.GetNodeByID("btn-titlebar-custom") == nil {
		t.Fatal("expected TitleBar toggle row in Appearance section")
	}

	click(t, env, "btn-titlebar-custom")
	if env.GetNodeByID("cap-titlebar") == nil {
		t.Fatal("expected TitleBar to render after toggling Custom (≡)")
	}
	if env.GetNodeByID("cap-menu-btn") == nil {
		t.Fatal("expected hamburger MenuButton inside TitleBar leading slot")
	}
	expectContains(t, env, "event-log", "TitleBar: Custom")

	// The hamburger opens the app menu overlay; clicking a top-level entry
	// cascades its submenu open.
	click(t, env, "cap-menu-btn")
	if env.GetNodeByID("kite-menubar-item-file") == nil {
		t.Fatal("expected hamburger menu dropdown to open with File entry")
	}
	fileRow := env.GetNodeByID("kite-menubar-item-file")
	fr, ok := fileRow.GetBoundingClientRect()
	if !ok || fr.Size.Width <= 0 {
		t.Fatalf("File entry has non-clickable bounds: %+v", fr)
	}
	env.MoveTo(fr.Origin.X+fr.Size.Width/2, fr.Origin.Y+fr.Size.Height/2)
	if env.GetNodeByID("kite-menubar-item-file-new") == nil {
		t.Fatal("expected File submenu to cascade open on hover")
	}
}

// TestCustomTitleBarAutoModeHidesDuplicateMenuBar verifies the default Auto
// App Menu preference suppresses the in-window MenuBar while the Kite-drawn
// Custom (≡) titlebar is active (no duplicate bars), and restores it when the
// native titlebar is switched back on.
func TestCustomTitleBarAutoModeHidesDuplicateMenuBar(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, mainWindowWidth, mainWindowHeight)
	env.Render(App.Props(AppProps{Store: store}))
	if env.GetNodeByID("window-menubar") == nil {
		t.Fatal("expected in-window MenuBar visible before toggling Custom (≡)")
	}

	click(t, env, "nav-appearance")
	click(t, env, "btn-titlebar-custom")
	if env.GetNodeByID("cap-titlebar") == nil {
		t.Fatal("expected TitleBar to render after toggling Custom (≡)")
	}
	if env.GetNodeByID("window-menubar") != nil {
		t.Fatal("expected in-window MenuBar hidden while Custom (≡) is active in Auto mode")
	}

	// The MenuButton's hosting-release effect re-renders the App on frames
	// after the toggle click, so flush until the in-window MenuBar is
	// restored.
	click(t, env, "btn-titlebar-native")
	env.Flush()
	waitForMenuBar(t, env)
	if env.GetNodeByID("window-menubar") == nil {
		nudgeStore(store)
		env.Flush()
		env.Flush()
	}
	if env.GetNodeByID("window-menubar") == nil {
		t.Fatal("expected in-window MenuBar restored after switching back to Native")
	}
}

// TestCustomTitleBarExplicitCustomAppMenuShowsMenuBar verifies clicking
// "App Menu: Custom" while the Custom (≡) titlebar is active replaces the ≡
// hamburger with the in-window gfx.MenuBar inline inside the Kite-drawn
// titlebar — exactly one app menu stays active.
func TestCustomTitleBarExplicitCustomAppMenuShowsMenuBar(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, mainWindowWidth, mainWindowHeight)
	env.Render(App.Props(AppProps{Store: store}))

	click(t, env, "nav-appearance")
	click(t, env, "btn-titlebar-custom")
	if env.GetNodeByID("cap-titlebar") == nil {
		t.Fatal("expected TitleBar to render after toggling Custom (≡)")
	}
	if env.GetNodeByID("window-menubar") != nil {
		t.Fatal("expected in-window MenuBar hidden in Auto mode under Custom (≡)")
	}
	if env.GetNodeByID("cap-menu-btn") == nil {
		t.Fatal("expected ≡ hamburger MenuButton in Auto mode under Custom (≡)")
	}

	click(t, env, "nav-menus")
	click(t, env, "btn-appmenu-custom")
	if env.GetNodeByID("window-menubar") == nil {
		t.Fatal("expected in-window MenuBar visible after App Menu: Custom under Custom (≡)")
	}
	if env.GetNodeByID("cap-titlebar") == nil {
		t.Fatal("expected TitleBar still visible alongside the in-window MenuBar")
	}
	if env.GetNodeByID("cap-menu-btn") != nil {
		t.Fatal("expected ≡ hamburger replaced by the inline MenuBar, never stacked")
	}
}

// TestSingleActiveAppMenuInvariant verifies that across every combination of
// App Menu (Auto | Native | Custom) and TitleBar (Native | Custom (≡)) with an
// OS-hosted global menu bar (macOS-style), strictly ONE app menu is ever
// visible: the OS global bar, the in-window MenuBar, or the titlebar ≡
// hamburger — never two or three at the same time.
func TestSingleActiveAppMenuInvariant(t *testing.T) {
	for _, tc := range []struct {
		name           string
		appMenuBtn     string
		customTitleBar bool
		wantOSMenu     bool
		wantWindowBar  bool
		wantMenuBtn    bool
		wantTitleBar   bool
	}{
		{
			name:           "native-titlebar-auto-appmenu",
			appMenuBtn:     "btn-appmenu-auto",
			customTitleBar: false,
			wantOSMenu:     true,
		},
		{
			name:           "native-titlebar-native-appmenu",
			appMenuBtn:     "btn-appmenu-native",
			customTitleBar: false,
			wantOSMenu:     true,
		},
		{
			name:           "native-titlebar-custom-appmenu",
			appMenuBtn:     "btn-appmenu-custom",
			customTitleBar: false,
			wantWindowBar:  true,
		},
		{
			name:           "custom-titlebar-auto-appmenu",
			appMenuBtn:     "btn-appmenu-auto",
			customTitleBar: true,
			wantMenuBtn:    true,
			wantTitleBar:   true,
		},
		{
			name:           "custom-titlebar-native-appmenu",
			appMenuBtn:     "btn-appmenu-native",
			customTitleBar: true,
			wantMenuBtn:    true,
			wantTitleBar:   true,
		},
		{
			name:           "custom-titlebar-custom-appmenu",
			appMenuBtn:     "btn-appmenu-custom",
			customTitleBar: true,
			wantWindowBar:  true,
			wantTitleBar:   true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newCapabilitiesStore()
			env := gfxtest.New(t, mainWindowWidth, mainWindowHeight)
			env.Render(App.Props(AppProps{Store: store}))
			env.SetAppMenuHosted(true)

			click(t, env, "nav-appearance")
			if tc.customTitleBar {
				click(t, env, "btn-titlebar-custom")
			}
			click(t, env, "nav-menus")
			click(t, env, tc.appMenuBtn)

			// env.AppMenu() is the engine's registered AppMenu, which stays
			// registered in every hosting mode; the OS global bar is active
			// exactly while the engine reports OS hosting.
			osMenuActive := engine.AppMenuHosted(env.Engine)
			windowBarActive := env.GetNodeByID("window-menubar") != nil
			menuBtnActive := env.GetNodeByID("cap-menu-btn") != nil
			titleBarActive := env.GetNodeByID("cap-titlebar") != nil

			if osMenuActive != tc.wantOSMenu {
				t.Fatalf("OS global menu active = %v, want %v", osMenuActive, tc.wantOSMenu)
			}
			if windowBarActive != tc.wantWindowBar {
				t.Fatalf("window-menubar active = %v, want %v", windowBarActive, tc.wantWindowBar)
			}
			if menuBtnActive != tc.wantMenuBtn {
				t.Fatalf("cap-menu-btn active = %v, want %v", menuBtnActive, tc.wantMenuBtn)
			}
			if titleBarActive != tc.wantTitleBar {
				t.Fatalf("cap-titlebar active = %v, want %v", titleBarActive, tc.wantTitleBar)
			}
			active := 0
			for _, on := range []bool{osMenuActive, windowBarActive, menuBtnActive} {
				if on {
					active++
				}
			}
			if active != 1 {
				t.Fatalf("%d app menus active simultaneously "+
					"(OS=%v menubar=%v hamburger=%v), want exactly 1",
					active, osMenuActive, windowBarActive, menuBtnActive)
			}
		})
	}
}

// TestCustomTitleBarCompanionWindow verifies the hidden companion window view
// renders the TitleBar, hamburger menu, and a live window-control status card.
func TestCustomTitleBarCompanionWindow(t *testing.T) {
	store := newCapabilitiesStore()
	store.update(func(st *capabilitiesSnapshot) { st.CustomTitleBar = true })
	env := gfxtest.New(t, 760, 480)
	env.Render(CustomTitleBarWindowView.Props(SectionProps{Store: store}))

	if env.GetNodeByID("custom-titlebar-bar") == nil {
		t.Fatal("expected companion TitleBar to render")
	}
	if env.GetNodeByID("custom-titlebar-menu-btn") == nil {
		t.Fatal("expected companion hamburger MenuButton to render")
	}
	expectContains(t, env, "custom-titlebar-status", "Maximized: false")
	expectContains(t, env, "custom-titlebar-status", "CustomTitleBar: false")

	env.SetMaximized(true)
	expectContains(t, env, "custom-titlebar-status", "Maximized: true")

	env.SetCustomTitleBar(true)
	expectContains(t, env, "custom-titlebar-status", "CustomTitleBar: true")

	// TitleBar caption buttons drive the simulated host controls.
	if env.GetNodeByID("custom-titlebar-bar-minimize") != nil {
		click(t, env, "custom-titlebar-bar-minimize")
		if !env.Minimized() {
			t.Fatal("expected minimize caption button to request minimize")
		}
	}
}

// TestCustomTitleBarWindowActionIsWired verifies the Appearance card exposes
// the "Open Custom Titlebar Window" action and it routes to host actions.
func TestCustomTitleBarWindowActionIsWired(t *testing.T) {
	store := newCapabilitiesStore()
	shown := false
	env := gfxtest.New(t, mainWindowWidth, mainWindowHeight)
	env.Render(App.Props(AppProps{
		Store: store,
		Actions: hostActions{
			ShowCustomTitleBarWindow: func() { shown = true },
		},
	}))

	click(t, env, "nav-appearance")
	if env.GetNodeByID("btn-open-custom-titlebar") == nil {
		t.Fatal("expected Open Custom Titlebar Window button in Appearance section")
	}
	click(t, env, "btn-open-custom-titlebar")
	if !shown {
		t.Fatal("expected ShowCustomTitleBarWindow action to fire")
	}
	expectContains(t, env, "event-log", "companion window")
}

// TestTitleBarToggleSwitchesNativeChromeLive verifies the Appearance
// "TitleBar: Native | Custom (≡)" toggle calls through to the host's runtime
// SetTitleBarStyle so the native OS window chrome actually switches instead
// of stacking a Kite headerbar under a visible native titlebar.
func TestTitleBarToggleSwitchesNativeChromeLive(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, mainWindowWidth, mainWindowHeight)
	env.Render(App.Props(AppProps{Store: store}))

	if env.CustomTitleBar() {
		t.Fatal("expected simulated window to start with native chrome")
	}

	click(t, env, "nav-appearance")
	click(t, env, "btn-titlebar-custom")
	if !env.CustomTitleBar() {
		t.Fatal("expected CustomTitleBar() = true after clicking Custom (≡)")
	}

	click(t, env, "btn-titlebar-native")
	if env.CustomTitleBar() {
		t.Fatal("expected CustomTitleBar() = false after clicking Native")
	}
}

// TestCustomTitleBarWindowBackdropToggle verifies the companion window's
// in-window Backdrop toggle switches between raw clear (None) and OS blur
// (Window) via the engine backdrop host.
func TestCustomTitleBarWindowBackdropToggle(t *testing.T) {
	store := newCapabilitiesStore()
	store.update(func(st *capabilitiesSnapshot) { st.CustomTitleBar = true })
	env := gfxtest.New(t, 760, 480)
	env.Render(CustomTitleBarWindowView.Props(SectionProps{Store: store}))

	if env.GetNodeByID("custom-btn-backdrop-none") == nil ||
		env.GetNodeByID("custom-btn-backdrop-window") == nil {
		t.Fatal("expected companion window Backdrop toggle buttons to render")
	}

	click(t, env, "custom-btn-backdrop-window")
	if env.Backdrop() != gfx.BackdropWindow {
		t.Fatalf("Backdrop() = %v after clicking Window, want Window", env.Backdrop())
	}

	click(t, env, "custom-btn-backdrop-none")
	if env.Backdrop() != gfx.BackdropNone {
		t.Fatalf("Backdrop() = %v after clicking None, want None", env.Backdrop())
	}
}

// TestTitleBarCustomResetsCustomAppMenuPref verifies the "TitleBar: Custom
// (≡)" toggle always delivers the ≡ hamburger it promises: after a previous
// "App Menu: Custom" selection left the store in AppMenuCustom mode, clicking
// the Custom (≡) titlebar toggle resets the App Menu preference back to Auto
// so the TitleBar leading slot shows cap-menu-btn (≡) instead of the
// horizontal MenuBar.
func TestTitleBarCustomResetsCustomAppMenuPref(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, mainWindowWidth, mainWindowHeight)
	env.Render(App.Props(AppProps{Store: store}))

	click(t, env, "nav-menus")
	click(t, env, "btn-appmenu-custom")
	if store.snapshot().AppMenuPref != gfx.AppMenuCustom {
		t.Fatalf(
			"AppMenuPref = %v after App Menu: Custom, want AppMenuCustom",
			store.snapshot().AppMenuPref,
		)
	}

	click(t, env, "nav-appearance")
	click(t, env, "btn-titlebar-custom")
	if env.GetNodeByID("cap-titlebar") == nil {
		t.Fatal("expected TitleBar to render after toggling Custom (≡)")
	}
	if env.GetNodeByID("window-menubar") != nil {
		t.Fatal("expected horizontal MenuBar hidden after Custom (≡) reset the App Menu preference")
	}
	if env.GetNodeByID("cap-menu-btn") == nil {
		t.Fatal("expected ≡ hamburger MenuButton in TitleBar leading slot after Custom (≡)")
	}
	if pref := store.snapshot().AppMenuPref; pref != gfx.AppMenuAuto {
		t.Fatalf("AppMenuPref = %v after Custom (≡), want AppMenuAuto", pref)
	}
}
