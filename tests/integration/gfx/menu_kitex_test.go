package gfx_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/kitex"
)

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
