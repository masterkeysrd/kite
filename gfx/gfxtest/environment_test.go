package gfxtest_test

import (
	"testing"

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
