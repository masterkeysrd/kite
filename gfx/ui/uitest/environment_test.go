package uitest_test

import (
	"runtime"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/gfxtest"

	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
	"github.com/masterkeysrd/kite/kitex"
)

func TestNewTrayPanelHarness(t *testing.T) {
	env := gfxtest.NewTrayPanel(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Width: 280, Height: 200},
	})
	if env.Visible() {
		t.Fatal("expected NewTrayPanel to start hidden")
	}

	uitest.Mount(t, env, ui.Box(ui.BoxProps{ID: "panel-root"}, kitex.Text("Hello")))
	if env.FrameCount() != 0 {
		t.Fatalf("expected 0 rendered frames while hidden, got %d", env.FrameCount())
	}

	// Left-clicking tray toggles visibility and triggers a render.
	env.ClickTray(tray.ClickEvent{Button: event.ButtonLeft})
	if !env.Visible() {
		t.Fatal("expected panel to become visible on left-click")
	}
	if env.FrameCount() == 0 {
		t.Fatal("expected panel to render once visible")
	}

	// Second left-click hides again.
	before := env.FrameCount()
	env.ClickTray(tray.ClickEvent{Button: event.ButtonLeft})
	if env.Visible() {
		t.Fatal("expected panel to hide on second left-click")
	}
	if env.FrameCount() != before {
		t.Fatalf("expected no additional render when hiding, got %d vs %d",
			env.FrameCount(), before)
	}
}

func TestEnvironmentAppMenuPresentationHelpers(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{
			Width:  320,
			Height: 240,
			AppMenu: menu.New(
				menu.Submenu("File", menu.Item{
					ID:       "reload",
					Label:    "Reload",
					Shortcut: "primary+r",
				}),
			),
		},
	})

	if env.AppMenuHosted() {
		t.Fatal("expected the app menu not to be OS-hosted by default")
	}

	env.SetAppMenuHosted(true)

	uitest.Mount(t, env, ui.AppMenu.Props(ui.AppMenuProps{}))
	if env.GetNodeByID("kite-menubar") != nil {
		t.Fatal("expected the AppMenu slot to render nothing while the OS hosts the menu")
	}

	env.SetAppMenuHosted(false)
	if env.GetNodeByID("kite-menubar") == nil {
		t.Fatal("expected the AppMenu slot to render a bar once Kite handles the menu")
	}

	// The registered menu and its compiled shortcuts stay active while the OS
	// bar is suppressed.
	primaryMod := key.ModCtrl
	if runtime.GOOS == "darwin" {
		primaryMod = key.ModSuper
	}
	env.Window.SendKey(key.Key{Code: 'r', Mod: primaryMod})
	env.Flush()
	if _, ok := env.RegisteredAppMenu().FindByID("reload"); !ok {
		t.Fatal("expected engine AppMenu to stay registered while the slot shows it")
	}

	env.SetAppMenuHosted(true)
	if env.GetNodeByID("kite-menubar") != nil {
		t.Fatal("expected the slot to hide again when the OS hosts the menu")
	}
}
