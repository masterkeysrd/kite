package gfxtest_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
)

func TestEnvironmentMenuTrayAndVisibilityHelpers(t *testing.T) {
	var hits int
	m := menu.New(
		menu.Submenu("File",
			menu.Item{ID: "open", Label: "Open", OnClick: func() { hits++ }},
		),
	)
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{
			Width:   320,
			Height:  240,
			AppMenu: m,
		},
	})

	if env.Tray() == nil {
		t.Fatal("expected auto-wired MemoryTray")
	}
	env.SetAppMenuHosted(true)
	env.User().Click(env.AppMenu().GetByID("open"))
	if hits != 1 {
		t.Fatalf("hits = %d, want 1", hits)
	}

	// Custom tray override.
	customTray := tray.NewMemoryTray()
	customTray.SetTitle("Custom")
	envCustom := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{
			Width:  200,
			Height: 100,
			Tray:   customTray,
		},
	})
	if envCustom.Tray() != customTray || envCustom.Tray().Title() != "Custom" {
		t.Fatal("expected WithTray to override auto-wired MemoryTray")
	}

	var ctxHits int
	env.ShowContextMenu(menu.New(
		menu.Item{ID: "open", Label: "Context Open", OnClick: func() { ctxHits++ }},
	), 25, 35)
	got := env.ContextMenu()
	items := got.GetAllByRole(dom.RoleMenuItem, "")
	if got.Origin != (geom.Point{X: 25, Y: 35}) || len(items) != 1 {
		t.Fatalf("origin=%v items=%d", got.Origin, len(items))
	}
	env.User().Click(got.GetByRole(dom.RoleMenuItem, "Context Open"))
	if ctxHits != 1 || hits != 1 {
		t.Fatalf("context=%d app=%d", ctxHits, hits)
	}
	if env.QueryContextMenu() != nil {
		t.Fatal("expected menu to close")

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
