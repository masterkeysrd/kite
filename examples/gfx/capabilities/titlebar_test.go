package main

import (
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
)

// TestCustomTitleBarToggleRendersTitleBarAndMenuButton verifies the Appearance
// "TitleBar: Native | Custom (≡)" toggle mounts the Kite-drawn ui.TitleBar
// with a hamburger ui.MenuButton, and that activating an action through the
// hamburger menu works end to end.
func TestCustomTitleBarToggleRendersTitleBarAndMenuButton(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))

	if env.GetNodeByID("kite-titlebar") != nil {
		t.Fatal("expected no TitleBar before toggling Custom (≡)")
	}
	click(t, env, "nav-window")
	if env.GetNodeByID("btn-titlebar-custom") == nil {
		t.Fatal("expected TitleBar toggle row in Appearance section")
	}

	click(t, env, "btn-titlebar-custom")
	if env.GetNodeByID("kite-titlebar") == nil {
		t.Fatal("expected TitleBar to render after toggling Custom (≡)")
	}
	if env.GetNodeByID("kite-menubutton") == nil {
		t.Fatal("expected the AppMenu slot to render a button inside the TitleBar")
	}
	expectContains(t, env, "event-log", "TitleBar: Custom")

	// The hamburger opens the app menu overlay; hovering a top-level entry
	// cascades its submenu open.
	click(t, env, "kite-menubutton")
	if env.GetNodeByID("kite-menu-item-file") == nil {
		t.Fatal("expected hamburger menu dropdown to open with File entry")
	}
	fileRow := env.GetNodeByID("kite-menu-item-file")
	fr, ok := fileRow.GetBoundingClientRect()
	if !ok || fr.Size.Width <= 0 {
		t.Fatalf("File entry has non-clickable bounds: %+v", fr)
	}
	env.MoveTo(fr.Origin.X+fr.Size.Width/2, fr.Origin.Y+fr.Size.Height/2)
	for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
		if env.GetNodeByID("kite-menu-item-file-new") != nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
		env.Flush()
	}
	if env.GetNodeByID("kite-menu-item-file-new") == nil {
		t.Fatal("expected File submenu to cascade open on hover")
	}
}

// TestAppMenuSlotFollowsTitleBar verifies the one AppMenu slot shows a bar at
// the top of the window and a hamburger button once the Kite-drawn Custom (≡)
// titlebar hosts it, and returns to the bar on the native titlebar. The two
// are never stacked.
func TestAppMenuSlotFollowsTitleBar(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))
	if env.GetNodeByID("kite-menubar") == nil {
		t.Fatal("expected the in-window bar before toggling Custom (≡)")
	}

	click(t, env, "nav-window")
	click(t, env, "btn-titlebar-custom")
	if env.GetNodeByID("kite-titlebar") == nil {
		t.Fatal("expected TitleBar to render after toggling Custom (≡)")
	}
	if env.GetNodeByID("kite-menubar") != nil || env.GetNodeByID("kite-menubutton") == nil {
		t.Fatal("expected a button and no bar while Custom (≡) is active")
	}

	click(t, env, "btn-titlebar-native")
	if env.GetNodeByID("kite-menubar") == nil || env.GetNodeByID("kite-menubutton") != nil {
		t.Fatal("expected the bar restored after switching back to Native")
	}
}

// TestManagedAppMenuKeepsButtonInTitleBar verifies picking "App Menu: Managed"
// under the Custom (≡) titlebar keeps the hamburger inside the titlebar:
// exactly one app menu stays active.
func TestManagedAppMenuKeepsButtonInTitleBar(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))

	click(t, env, "nav-window")
	click(t, env, "btn-titlebar-custom")
	click(t, env, "nav-menus")
	click(t, env, "btn-appmenu-managed")
	if env.GetNodeByID("kite-titlebar") == nil {
		t.Fatal("expected TitleBar to stay visible")
	}
	if env.GetNodeByID("kite-menubutton") == nil || env.GetNodeByID("kite-menubar") != nil {
		t.Fatal("expected the hamburger alone inside the titlebar, never stacked with a bar")
	}
}

// TestSingleActiveAppMenuInvariant verifies that across every combination of
// App Menu (Auto | Native | Managed) and TitleBar (Native | Custom (≡)) on a
// backend with an OS global menu bar (macOS-style), strictly ONE app menu is
// ever visible: the OS global bar, the in-window bar, or the titlebar ≡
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
			name:           "native-titlebar-managed-appmenu",
			appMenuBtn:     "btn-appmenu-managed",
			customTitleBar: false,
			wantWindowBar:  true,
		},
		{
			name:           "custom-titlebar-auto-appmenu",
			appMenuBtn:     "btn-appmenu-auto",
			customTitleBar: true,
			wantOSMenu:     true,
			wantTitleBar:   true,
		},
		{
			name:           "custom-titlebar-native-appmenu",
			appMenuBtn:     "btn-appmenu-native",
			customTitleBar: true,
			wantOSMenu:     true,
			wantTitleBar:   true,
		},
		{
			name:           "custom-titlebar-managed-appmenu",
			appMenuBtn:     "btn-appmenu-managed",
			customTitleBar: true,
			wantMenuBtn:    true,
			wantTitleBar:   true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := newCapabilitiesStore()
			env := gfxtest.New(t, gfxtest.Config{
				Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
			})
			uitest.Mount(t, env, App.Props(AppProps{Store: store}))
			env.Window.SetCaps(backend.CapAppMenu)

			click(t, env, "nav-window")
			if tc.customTitleBar {
				click(t, env, "btn-titlebar-custom")
			}
			click(t, env, "nav-menus")
			click(t, env, tc.appMenuBtn)

			// env.AppMenu() is the engine's registered AppMenu, which stays
			// registered in every hosting mode; the OS global bar is active
			// exactly while the engine reports OS hosting.
			osMenuActive := env.AppMenuHosted()
			windowBarActive := env.GetNodeByID("kite-menubar") != nil
			menuBtnActive := env.GetNodeByID("kite-menubutton") != nil
			titleBarActive := env.GetNodeByID("kite-titlebar") != nil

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
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 760, Height: 480},
	})
	uitest.Mount(t, env, SampleWindowView.Props(SampleWindowProps{Store: store}))

	expectContains(t, env, "custom-titlebar-status", "Maximized: false")
	expectContains(t, env, "custom-titlebar-status", "CustomTitleBar: false")
	if env.GetNodeByID("kite-titlebar") != nil {
		t.Fatal("the TitleBar renders nothing while the window keeps the OS titlebar")
	}

	env.SetTitleBar(gfx.TitleBarConfig{Area: gfx.TitleBarAreaOverlay})
	expectContains(t, env, "custom-titlebar-status", "CustomTitleBar: true")
	if env.GetNodeByID("kite-titlebar") == nil {
		t.Fatal("expected companion TitleBar to render")
	}
	if env.GetNodeByID("kite-menubutton") == nil {
		t.Fatal("expected companion hamburger MenuButton to render")
	}

	env.SetMaximized(true)
	expectContains(t, env, "custom-titlebar-status", "Maximized: true")

	// TitleBar caption buttons drive the simulated host controls.
	click(t, env, "kite-titlebar-minimize")
	if !env.Minimized() {
		t.Fatal("expected minimize caption button to request minimize")
	}
}

// TestCustomTitleBarWindowActionIsWired verifies the Appearance card exposes
// the "Open Custom Titlebar Window" action and it routes to host actions.
func TestCustomTitleBarWindowActionIsWired(t *testing.T) {
	store := newCapabilitiesStore()
	shown := false
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{
		Store: store,
		Actions: hostActions{
			ShowCustomTitleBarWindow: func() { shown = true },
		},
	}))

	click(t, env, "nav-window")
	if env.GetNodeByID("btn-open-custom-titlebar") == nil {
		t.Fatal("expected Open Custom Titlebar Window button in Appearance section")
	}
	click(t, env, "btn-open-custom-titlebar")
	if !shown {
		t.Fatal("expected ShowCustomTitleBarWindow action to fire")
	}
	expectContains(t, env, "event-log", "sample custom-titlebar window")
}

// TestTitleBarToggleSwitchesNativeChromeLive verifies the Appearance
// "TitleBar: Native | Custom (≡)" toggle calls through to the host's runtime
// SetTitleBar so the native OS window chrome actually switches instead of
// stacking a Kite headerbar under a visible native titlebar.
func TestTitleBarToggleSwitchesNativeChromeLive(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))

	if env.TitleBar().Area != gfx.TitleBarAreaNative {
		t.Fatal("expected simulated window to start with native chrome")
	}

	click(t, env, "nav-window")
	click(t, env, "btn-titlebar-custom")
	if env.TitleBar().Area != gfx.TitleBarAreaOverlay {
		t.Fatal("expected an overlaid titlebar after clicking Custom (≡)")
	}

	click(t, env, "btn-titlebar-native")
	if env.TitleBar().Area != gfx.TitleBarAreaNative {
		t.Fatal("expected the native titlebar after clicking Native")
	}
}

// TestCustomTitleBarWindowBackdropToggle verifies the companion window's
// in-window Backdrop toggle switches between raw clear (None) and OS blur
// (Window) via the engine backdrop host.
func TestCustomTitleBarWindowBackdropToggle(t *testing.T) {
	store := newCapabilitiesStore()
	store.update(func(st *capabilitiesSnapshot) { st.CustomTitleBar = true })
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 760, Height: 480},
	})
	uitest.Mount(t, env, SampleWindowView.Props(SampleWindowProps{Store: store}))

	if env.GetNodeByID("custom-btn-backdrop-none") == nil ||
		env.GetNodeByID("custom-btn-backdrop-window") == nil {
		t.Fatal("expected companion window Backdrop toggle buttons to render")
	}

	click(t, env, "custom-btn-backdrop-window")
	if env.Backdrop() != gfx.BackdropWindow {
		t.Fatalf("Backdrop() = %v after clicking Window, want Window", env.Backdrop())
	}

	click(t, env, "custom-btn-backdrop-none")
	if env.Backdrop() != gfx.BackdropOpaque {
		t.Fatalf("Backdrop() = %v after clicking None, want None", env.Backdrop())
	}
}

// TestTitleBarCustomKeepsAppMenuPresentation verifies the "TitleBar: Custom
// (≡)" toggle no longer resets the app menu presentation: the slot adapts to
// the titlebar by itself, so a Managed choice survives the toggle.
func TestTitleBarCustomKeepsAppMenuPresentation(t *testing.T) {
	store := newCapabilitiesStore()
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: mainWindowWidth, Height: mainWindowHeight},
	})
	uitest.Mount(t, env, App.Props(AppProps{Store: store}))

	click(t, env, "nav-menus")
	click(t, env, "btn-appmenu-managed")
	click(t, env, "nav-window")
	click(t, env, "btn-titlebar-custom")
	if env.GetNodeByID("kite-menubutton") == nil {
		t.Fatal("expected the ≡ hamburger in the TitleBar leading slot after Custom (≡)")
	}
	if pref := store.snapshot().AppMenuPref; pref != gfx.PresentManaged {
		t.Fatalf("AppMenuPref = %v after Custom (≡), want Managed", pref)
	}
}
