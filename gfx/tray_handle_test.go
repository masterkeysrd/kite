package gfx_test

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
)

func TestTrayPanelLifecycleOnApp(t *testing.T) {
	pApp := newMockPlatformApp()
	memTray := tray.NewMemoryTray()
	pApp.trayFactory = func() tray.Tray { return memTray }

	app := newMockApp(t, gfx.AppConfig{Accessory: true}, pApp)
	panel := app.AddPanel(gfx.PanelConfig{
		Width:      280,
		Height:     180,
		AutoHeight: gfx.HeightRange{Min: 90, Max: 300},
	})
	th := app.AddTray(gfx.TrayConfig{
		Title:   "Mini",
		Tooltip: "Mini Tooltip",
		Menu:    menu.New(menu.Item{ID: "about", Label: "About"}),
	})
	th.BindPanel(panel)

	eng := testHost(panel)
	pApp.hostOn(eng)
	root := gfx.CreateRoot(eng.Document().Body())
	root.Render(gfx.View(gfx.ViewProps{
		Style: style.S().Height(style.Px(140)),
	}))

	done := make(chan error, 1)
	go func() { done <- app.Run(t.Context()) }()

	<-pApp.ready

	if memTray.Title() != "Mini" || memTray.Tooltip() != "Mini Tooltip" {
		t.Fatalf("unexpected tray metadata: %q / %q", memTray.Title(), memTray.Tooltip())
	}
	if eng.Visible() {
		t.Fatal("expected panel engine to start hidden")
	}

	// Left click opens the panel and auto-sizes it to 140.
	showDone := make(chan struct{})
	pApp.post(func() {
		memTray.Click(tray.ClickEvent{Button: tray.ButtonLeft})
		eng.PostMacro(func() { close(showDone) })
	})
	<-showDone
	if !eng.Visible() {
		t.Fatal("expected panel engine to become visible on left-click")
	}
	waitUntil(t, func() bool {
		_, h, _ := pApp.windows[0].Size()
		return h == 140
	}, "panel auto-height 140")

	app.Quit()
	if err := <-done; err != nil {
		t.Fatalf("App.Run error: %v", err)
	}
}

func TestNoPlatformTrayImportsInGFXPackages(t *testing.T) {
	dirs := []string{
		".",
		"gfxtest",
		filepath.Join("..", "internal", "gfx", "host"),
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
