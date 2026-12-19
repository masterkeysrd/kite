package gfx_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
)

func TestTrayPanelLifecycleOnApp(t *testing.T) {
	pApp := newRig(t, gfx.AppConfig{Accessory: true}, backend.CapWindowSize)
	memTray := tray.NewMemoryTray()
	pApp.driver.BindTray(memTray)
	app := pApp.app

	panel := app.TestPanel(gfx.PanelConfig{Hidden: true,
		Width:      280,
		Height:     180,
		AutoHeight: gfx.HeightRange{Min: 90, Max: 300},
	})
	th := app.CreateTray(gfx.TrayConfig{
		Title:   "Mini",
		Tooltip: "Mini Tooltip",
		Menu:    menu.New(menu.Item{ID: "about", Label: "About"}),
	})
	th.OnClick(th.TogglePanel(panel))

	eng := testHost(panel)

	panel.Body().AppendChild(element.Box(style.S().Height(style.Px(140))))

	pApp.start(t, 1)
	defer pApp.stop(t)

	if memTray.Title() != "Mini" || memTray.Tooltip() != "Mini Tooltip" {
		t.Fatalf("unexpected tray metadata: %q / %q", memTray.Title(), memTray.Tooltip())
	}
	if eng.Visible() {
		t.Fatal("expected panel engine to start hidden")
	}

	// Left click opens the panel and auto-sizes it to 140.
	memTray.Click(tray.ClickEvent{Button: event.ButtonLeft})
	pApp.check(t, eng.Visible, "tray handler to show panel")
	if !eng.Visible() {
		t.Fatal("expected panel engine to become visible on left-click")
	}
	pApp.check(t, func() bool {
		_, h, _ := pApp.window(0).Size()
		return h == 140
	}, "panel auto-height 140")
}

func TestNoPlatformTrayImportsInGFXPackages(t *testing.T) {
	dirs := []string{
		".",
		"gfxtest",
		filepath.Join("..", "internal", "gfx", "runtime"),
	}
	fset := token.NewFileSet()
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("ReadDir(%q): %v", dir, err)
		}
		for _, ent := range entries {
			if ent.IsDir() || !strings.HasSuffix(ent.Name(), ".go") {
				continue
			}
			path := filepath.Join(dir, ent.Name())
			f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("ParseFile(%q): %v", path, err)
			}
			for _, imp := range f.Imports {
				impPath := strings.Trim(imp.Path.Value, `"`)
				if strings.Contains(impPath, "platform/tray") {
					t.Fatalf("forbidden import %q found in %s", impPath, path)
				}
			}
		}
	}
}
