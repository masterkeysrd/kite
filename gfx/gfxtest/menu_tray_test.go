package gfxtest_test

import (
	"runtime"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/kitex"
)

func TestEnvironmentMenuTrayAndVisibilityHelpers(t *testing.T) {
	var hits int
	m := menu.New(
		menu.Submenu("File",
			menu.Item{ID: "open", Label: "Open", OnClick: func() { hits++ }},
		),
	)
	env := gfxtest.New(t, 320, 240, gfxtest.WithAppMenu(m))

	if env.Tray() == nil {
		t.Fatal("expected auto-wired MemoryTray")
	}
	if _, ok := env.AppMenu().FindByID("open"); !ok {
		t.Fatal("expected initial AppMenu item 'open'")
	}
	if !env.TriggerMenu("open") {
		t.Fatal("expected TriggerMenu('open') to return true")
	}
	if hits != 1 {
		t.Fatalf("hits = %d, want 1", hits)
	}

	// Custom tray override.
	customTray := tray.NewMemoryTray()
	customTray.SetTitle("Custom")
	envCustom := gfxtest.New(t, 200, 100, gfxtest.WithTray(customTray))
	if envCustom.Tray() != customTray || envCustom.Tray().Title() != "Custom" {
		t.Fatal("expected WithTray to override auto-wired MemoryTray")
	}

	// Context menu helper + TriggerMenu precedence.
	var ctxHits int
	env.ShowContextMenu(menu.New(
		menu.Item{ID: "open", Label: "Context Open", OnClick: func() { ctxHits++ }},
	), 25, 35)
	gotMenu, pos, open := env.ContextMenu()
	if !open || pos != (geom.Point{X: 25, Y: 35}) || len(gotMenu.Items) != 1 {
		t.Fatalf("unexpected ContextMenu(): %+v, %v, %v", gotMenu, pos, open)
	}
	if !env.TriggerMenu("open") {
		t.Fatal("expected TriggerMenu to match context menu")
	}
	if ctxHits != 1 {
		t.Fatalf("ctxHits = %d, want 1", ctxHits)
	}
	if _, _, open := env.ContextMenu(); open {
		t.Fatal("expected context menu closed after TriggerMenu")
	}

	// Visibility helpers.
	if !env.Visible() {
		t.Fatal("expected Visible() = true by default")
	}
	env.SetVisible(false)
	if env.Visible() {
		t.Fatal("expected Visible() = false after SetVisible(false)")
	}
}

func TestNewTrayPanelHarness(t *testing.T) {
	env := gfxtest.NewTrayPanel(t, 280, 200)
	if env.Visible() {
		t.Fatal("expected NewTrayPanel to start hidden")
	}

	env.Render(gfx.View(gfx.ViewProps{ID: "panel-root"}, kitex.Text("Hello")))
	if env.FrameCount() != 0 {
		t.Fatalf("expected 0 rendered frames while hidden, got %d", env.FrameCount())
	}

	// Left-clicking tray toggles visibility and triggers a render.
	env.ClickTray(tray.ClickEvent{Button: tray.ButtonLeft})
	if !env.Visible() {
		t.Fatal("expected panel to become visible on left-click")
	}
	if env.FrameCount() == 0 {
		t.Fatal("expected panel to render once visible")
	}

	// Second left-click hides again.
	before := env.FrameCount()
	env.ClickTray(tray.ClickEvent{Button: tray.ButtonLeft})
	if env.Visible() {
		t.Fatal("expected panel to hide on second left-click")
	}
	if env.FrameCount() != before {
		t.Fatalf("expected no additional render when hiding, got %d vs %d", env.FrameCount(), before)
	}
}

func TestEnvironmentAppMenuPresentationHelpers(t *testing.T) {
	env := gfxtest.New(t, 320, 240, gfxtest.WithAppMenu(menu.New(
		menu.Submenu("File", menu.Item{ID: "reload", Label: "Reload", Shortcut: "primary+r"}),
	)))

	if env.AppMenuHosted() {
		t.Fatal("expected the app menu not to be OS-hosted by default")
	}

	env.SetAppMenuHosted(true)

	env.Render(gfx.AppMenu.Props(gfx.AppMenuProps{}))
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
	env.Engine.SendKey(key.Key{Code: 'r', Mod: primaryMod})
	env.Flush()
	if _, ok := env.AppMenu().FindByID("reload"); !ok {
		t.Fatal("expected engine AppMenu to stay registered while the slot shows it")
	}

	env.SetAppMenuHosted(true)
	if env.GetNodeByID("kite-menubar") != nil {
		t.Fatal("expected the slot to hide again when the OS hosts the menu")
	}
}

// TestPlainMenuWidgetsLeaveOSMenuAlone verifies that mounting a general
// [gfx.MenuBar] or [gfx.MenuButton] changes no OS menu state: only resolution
// decides who shows the application menu.
func TestPlainMenuWidgetsLeaveOSMenuAlone(t *testing.T) {
	appMenu := menu.New(
		menu.Submenu("File", menu.Item{ID: "reload", Label: "Reload", Shortcut: "primary+r"}),
	)
	other := menu.New(menu.Submenu("Edit", menu.Item{ID: "copy", Label: "Copy"}))
	env := gfxtest.New(t, 320, 240, gfxtest.WithAppMenu(appMenu))
	env.SetAppMenuHosted(true)

	var show bool
	Root := kitex.FC("PlainRoot", func(kitex.NoProps) kitex.Node {
		var widgets kitex.Node
		if show {
			widgets = gfx.View(gfx.ViewProps{ID: "plain-widgets"},
				gfx.MenuBar.Props(gfx.MenuBarProps{ID: "plain-bar", Menu: other}),
				gfx.MenuButton.Props(gfx.MenuButtonProps{ID: "plain-btn", Menu: other}),
			)
		}
		return gfx.View(gfx.ViewProps{ID: "plain-root"}, widgets)
	})
	env.Render(Root())
	show = true
	env.Render(Root())
	if env.GetNodeByID("plain-widgets") == nil {
		t.Fatal("expected the plain widgets to mount")
	}
	if !env.AppMenuHosted() {
		t.Fatal("mounting a MenuBar or MenuButton changed OS menu hosting")
	}
	if got := env.AppMenu(); !got.EqualStructure(appMenu) {
		t.Fatal("mounting a MenuBar or MenuButton changed the registered app menu")
	}
	show = false
	env.Render(Root())
	if !env.AppMenuHosted() {
		t.Fatal("unmounting a MenuBar or MenuButton changed OS menu hosting")
	}
}

// TestMenuBarHoverNoLayoutShift is a regression test for the Linux/KDE Breeze
// hover bug: resting MenuBar buttons now carry a 1px transparent border, so
// hovering (which swaps in Breeze's 1px accent border + fill via hoverStyle)
// must not change the button's height and push window content downward.
func TestMenuBarHoverNoLayoutShift(t *testing.T) {
	m := menu.New(
		menu.Item{ID: "file", Label: "File"},
	)
	env := gfxtest.New(t, 320, 240)
	env.Render(gfx.MenuBar.Props(gfx.MenuBarProps{Menu: m, ID: "hover-menubar"}))
	env.Flush()

	item := env.GetNodeByID("kite-menubar-item-file")
	if item == nil {
		t.Fatal("expected MenuBar item 'file' to render")
	}
	before, ok := item.GetBoundingClientRect()
	if !ok || before.Size.Height <= 0 {
		t.Fatalf("expected File item to have layout bounds, got %+v (ok=%v)", before, ok)
	}
	barBefore, ok := env.GetNodeByID("hover-menubar").GetBoundingClientRect()
	if !ok {
		t.Fatal("expected MenuBar to have layout bounds")
	}

	env.MoveTo(before.Origin.X+before.Size.Width/2, before.Origin.Y+before.Size.Height/2)
	env.Flush()

	after, ok := item.GetBoundingClientRect()
	if !ok {
		t.Fatal("expected File item bounds after hover")
	}
	if after.Size.Height != before.Size.Height {
		t.Fatalf("MenuBar item height changed on hover: before=%v after=%v (want 0px shift)",
			before.Size.Height, after.Size.Height)
	}
	barAfter, ok := env.GetNodeByID("hover-menubar").GetBoundingClientRect()
	if !ok {
		t.Fatal("expected MenuBar bounds after hover")
	}
	if barAfter.Size.Height != barBefore.Size.Height {
		t.Fatalf("MenuBar height changed on hover: before=%v after=%v (want 0px shift)",
			barBefore.Size.Height, barAfter.Size.Height)
	}
}
