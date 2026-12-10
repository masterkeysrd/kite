package gfx_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

var zoneStyle = style.S().Width(style.Px(200)).Height(style.Px(80))

func contextTestMenu(subHits *int) menu.Menu {
	return menu.New(
		menu.Item{ID: "copy", Label: "Copy"},
		menu.Separator(),
		menu.Item{ID: "off", Label: "Off", Disabled: true},
		menu.Submenu("More",
			menu.Item{ID: "sub1", Label: "Sub", OnClick: func() { *subHits++ }},
		),
	)
}

func menuOpen(env *gfxtest.Environment) bool {
	_, _, open := env.ContextMenu()
	return open
}

func TestContextMenuKeyboardOpenNavigateAndDismiss(t *testing.T) {
	keys := []struct {
		name string
		k    key.Key
	}{
		{"shift+f10", key.Key{Code: key.KeyF10, Mod: key.ModShift}},
		{"menu key", key.Key{Code: key.KeyMenu}},
	}
	for _, tc := range keys {
		t.Run(tc.name, func(t *testing.T) {
			env := gfxtest.New(t, 500, 400)
			var subHits int
			env.Render(gfx.ContextMenu.Props(gfx.ContextMenuProps{
				ID:    "zone",
				Menu:  contextTestMenu(&subHits),
				Style: zoneStyle,
			}))
			env.GetNodeByID("zone").Focus()
			env.Flush()

			env.Engine.SendKey(tc.k)
			env.Flush()
			if !menuOpen(env) {
				t.Fatalf("%s did not open the context menu", tc.name)
			}

			env.Play("<Down>", "<Right>")
			if env.GetNodeByID("kite-menu-1") == nil {
				t.Fatal("Right on the submenu row did not open the submenu level")
			}
			env.Play("<Esc>")
			if env.GetNodeByID("kite-menu-1") != nil {
				t.Fatal("Esc must close only the submenu level first")
			}
			if !menuOpen(env) {
				t.Fatal("root menu must stay open after closing the submenu")
			}

			env.Play("<Right>", "<Enter>")
			if subHits != 1 {
				t.Fatalf("submenu action hits = %d, want 1", subHits)
			}
			if menuOpen(env) {
				t.Fatal("activating an item must close the menu")
			}

			env.Engine.SendKey(tc.k)
			env.Flush()
			env.Play("<Esc>")
			if menuOpen(env) {
				t.Fatal("Esc on the root level must close the menu")
			}

			env.Engine.SendKey(tc.k)
			env.Flush()
			env.Click(450, 350)
			if menuOpen(env) {
				t.Fatal("a click outside must dismiss the menu")
			}
		})
	}
}

func TestContextMenuTypeAheadHighlightsMatchingRow(t *testing.T) {
	env := gfxtest.New(t, 500, 400)
	var hits int
	m := menu.New(
		menu.Item{ID: "alpha", Label: "Alpha"},
		menu.Item{ID: "beta", Label: "Beta", OnClick: func() { hits++ }},
	)
	env.Render(gfx.ContextMenu.Props(gfx.ContextMenuProps{
		ID: "zone", Menu: m, Style: zoneStyle,
	}))
	env.GetNodeByID("zone").Focus()
	env.Flush()
	env.Engine.SendKey(key.Key{Code: key.KeyF10, Mod: key.ModShift})
	env.Flush()
	env.Play("b", "<Enter>")
	if hits != 1 {
		t.Fatalf("type-ahead + Enter hits = %d, want 1 for Beta", hits)
	}
}

type brandMenu struct{ chrome.DefaultMenuRenderer }

func (*brandMenu) CreateItem(p chrome.MenuItemProps) dom.Element {
	row := element.NewView(p.Env.Document)
	row.SetID("brand-" + p.Item.ID)
	row.AppendChild(element.NewText(p.Env.Document, p.Item.Label))
	return row
}

func TestOverridingOnlyCreateItemChangesRowsOfDefaultFace(t *testing.T) {
	env := gfxtest.New(t, 500, 400)
	var subHits int
	m := contextTestMenu(&subHits)
	zone := element.NewView(env.Engine.Document())
	zone.SetID("zone")
	zone.SetStyle(zoneStyle)
	env.Mount(zone)
	detach := chrome.AttachContextMenu(zone, m, chrome.ContextMenuOptions{Renderer: &brandMenu{}})
	zone.Focus()
	env.Flush()

	env.Engine.SendKey(key.Key{Code: key.KeyF10, Mod: key.ModShift})
	env.Flush()
	if !menuOpen(env) {
		t.Fatal("menu did not open")
	}
	if env.GetNodeByID("kite-menu") == nil {
		t.Fatal("the default face must still draw the level")
	}
	if env.GetNodeByID("brand-copy") == nil {
		t.Fatal("rows of the default face must come from the overridden CreateItem")
	}
	if env.GetNodeByID("kite-menu-item-copy") != nil {
		t.Fatal("the default row must not be drawn when CreateItem is overridden")
	}

	env.Play("<Down>", "<Right>")
	if env.GetNodeByID("brand-sub1") == nil {
		t.Fatal("submenu rows must use the overridden CreateItem as well")
	}
	env.Play("<Enter>")
	if subHits != 1 {
		t.Fatalf("custom rows must stay bound to activation, hits = %d", subHits)
	}

	detach()
	env.Engine.SendKey(key.Key{Code: key.KeyF10, Mod: key.ModShift})
	env.Flush()
	if menuOpen(env) {
		t.Fatal("a detached trigger must not open the menu")
	}
}

type hookRowProps struct {
	ID    string
	Label string
	Hot   bool
}

var hookRow = kitex.FC("HookRow", func(p hookRowProps) kitex.Node {
	n, _ := kitex.UseState(7)
	return gfx.View(gfx.ViewProps{ID: "hook-" + p.ID},
		gfx.Text(gfx.TextProps{},
			kitex.Text(fmt.Sprintf("%s:%d:%t", p.Label, n(), p.Hot)),
		),
	)
})

type kitexBrand struct{ gfx.DefaultKitexMenuRenderer }

func (*kitexBrand) Item(p chrome.MenuItemProps) kitex.Node {
	return hookRow.Props(hookRowProps{
		ID:    p.Item.ID,
		Label: p.Item.Label,
		Hot:   p.State.Has(chrome.MenuItemHighlighted),
	})
}

func TestKitexRendererOverridingItemUsesHooksAndUpdates(t *testing.T) {
	env := gfxtest.New(t, 500, 400)
	var subHits int
	env.Render(gfx.ContextMenu.Props(gfx.ContextMenuProps{
		ID:       "zone",
		Menu:     contextTestMenu(&subHits),
		Renderer: gfx.KitexMenu(&kitexBrand{}),
		Style:    zoneStyle,
	}))
	env.GetNodeByID("zone").Focus()
	env.Flush()
	env.Engine.SendKey(key.Key{Code: key.KeyF10, Mod: key.ModShift})
	env.Flush()

	row := env.GetNodeByID("hook-copy")
	if row == nil {
		t.Fatal("rows of the default Kitex face must come from the overridden Item")
	}
	if got := row.TextContent(); !strings.Contains(got, "Copy:7:true") {
		t.Fatalf("first row = %q, want hook state 7 and highlighted", got)
	}
	if env.GetNodeByID("kite-menu-item-copy") != nil {
		t.Fatal("the default row must not be drawn")
	}

	env.Play("<Down>")
	if got := env.GetNodeByID("hook-copy").TextContent(); !strings.Contains(got, "Copy:7:false") {
		t.Fatalf("first row after moving highlight = %q, want state kept, not highlighted", got)
	}
	if got := env.GetNodeByID("hook-sub1"); got != nil {
		t.Fatal("submenu rows must not exist before the submenu opens")
	}
	env.Play("<Right>")
	if env.GetNodeByID("hook-sub1") == nil {
		t.Fatal("submenu rows must be drawn by the same Kitex renderer")
	}
}

func TestNativeContextMenuFallsBackToManagedWithWarning(t *testing.T) {
	baseApp := newMockPlatformApp()
	pApp := &mockWaylandApp{mockPlatformApp: baseApp}
	app := newMockApp(t, gfx.AppConfig{}, pApp)
	win := app.AddWindow(gfx.WindowConfig{
		Title:       "Fallback",
		Width:       400,
		Height:      300,
		ContextMenu: gfx.ContextMenuConfig{Presentation: gfx.PresentNative},
	})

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
