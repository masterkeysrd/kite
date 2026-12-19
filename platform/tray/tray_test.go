package tray

import (
	"errors"
	"image"
	"os/exec"
	"runtime"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/mouse"
	coretray "github.com/masterkeysrd/kite/core/tray"
)

func TestApplyConfig(t *testing.T) {
	t.Parallel()

	mt := coretray.NewMemoryTray()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	icon := Icon{Image: img, Template: true}

	menuClicks := 0
	srcMenu := menu.New(
		menu.Item{ID: "open", Label: "Open", OnClick: func() { menuClicks++ }},
	)

	var gotClick ClickEvent
	clickCount := 0

	applyConfig(mt, Config{
		Icon:    icon,
		Title:   "Kite",
		Tooltip: "Kite Status",
		Menu:    srcMenu,
		OnClick: func(ev ClickEvent) {
			clickCount++
			gotClick = ev
		},
	})

	// Mutating caller's menu after applyConfig must not affect the tray menu.
	srcMenu.Items[0].Label = "Mutated"

	if got := mt.Icon(); got.Image != img || !got.Template {
		t.Fatalf("Icon() = %+v, want image with Template=true", got)
	}
	if got := mt.Title(); got != "Kite" {
		t.Fatalf("Title() = %q, want %q", got, "Kite")
	}
	if got := mt.Tooltip(); got != "Kite Status" {
		t.Fatalf("Tooltip() = %q, want %q", got, "Kite Status")
	}
	if got := mt.Menu(); len(got.Items) != 1 || got.Items[0].Label != "Open" {
		t.Fatalf("Menu() = %+v, want single 'Open' item", got)
	}
	if !mt.TriggerMenu("open") || menuClicks != 1 {
		t.Fatalf("TriggerMenu(open): clicks=%d, want 1", menuClicks)
	}

	wantEv := ClickEvent{
		Button:    mouse.ButtonLeft,
		Anchor:    geom.Rect{Origin: geom.Point{X: 10, Y: 20}, Size: geom.Size{Width: 16, Height: 16}},
		HasAnchor: true,
	}
	mt.Click(wantEv)
	if clickCount != 1 || gotClick != wantEv {
		t.Fatalf("Click: count=%d ev=%+v, want count=1 ev=%+v", clickCount, gotClick, wantEv)
	}
}

func TestApplyConfigPreservesUnsetFields(t *testing.T) {
	t.Parallel()

	mt := coretray.NewMemoryTray()
	mt.SetTitle("Initial")
	mt.SetTooltip("Initial Tip")

	applyConfig(mt, Config{Title: "Updated"})

	if got := mt.Title(); got != "Updated" {
		t.Fatalf("Title() = %q, want %q", got, "Updated")
	}
	if got := mt.Tooltip(); got != "Initial Tip" {
		t.Fatalf("Tooltip() = %q, want %q", got, "Initial Tip")
	}
}

func TestNewSuccessAndErrorPropagation(t *testing.T) {
	t.Run("zero args", func(t *testing.T) {
		orig := createNative
		t.Cleanup(func() { createNative = orig })

		mt := coretray.NewMemoryTray()
		createNative = func() (Tray, error) {
			return mt, nil
		}

		tr, err := New()
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		if tr != mt {
			t.Fatalf("New() returned %v, want %v", tr, mt)
		}
	})

	t.Run("success", func(t *testing.T) {
		orig := createNative
		t.Cleanup(func() { createNative = orig })

		mt := coretray.NewMemoryTray()
		createNative = func() (Tray, error) {
			return mt, nil
		}

		tr, err := New(Config{Title: "Daemon", Tooltip: "Running"})
		if err != nil {
			t.Fatalf("New() error = %v, want nil", err)
		}
		if tr != mt {
			t.Fatalf("New() returned %v, want %v", tr, mt)
		}
		if mt.Title() != "Daemon" || mt.Tooltip() != "Running" {
			t.Fatalf("config not applied: title=%q tooltip=%q", mt.Title(), mt.Tooltip())
		}
	})

	t.Run("error", func(t *testing.T) {
		orig := createNative
		t.Cleanup(func() { createNative = orig })

		wantErr := errors.New("native tray unavailable")
		createNative = func() (Tray, error) {
			return nil, wantErr
		}

		tr, err := New(Config{Title: "Daemon"})
		if !errors.Is(err, wantErr) {
			t.Fatalf("New() error = %v, want %v", err, wantErr)
		}
		if tr != nil {
			t.Fatalf("New() tray = %v, want nil", tr)
		}
	})

	t.Run("ErrUnsupportedPlatform", func(t *testing.T) {
		if ErrUnsupportedPlatform == nil {
			t.Fatal("ErrUnsupportedPlatform is nil")
		}
		if !strings.Contains(ErrUnsupportedPlatform.Error(), "platform/tray") {
			t.Fatalf("ErrUnsupportedPlatform = %q, want platform/tray prefix", ErrUnsupportedPlatform.Error())
		}
	})
}

func TestPackageDoesNotImportGFXOrTerm(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("go list subprocess unavailable under js/wasm")
	}

	targets := []struct {
		goos   string
		goarch string
	}{
		{"darwin", "arm64"},
		{"linux", "amd64"},
		{"windows", "amd64"},
		{"js", "wasm"},
	}

	const modPrefix = "github.com/masterkeysrd/kite/"
	forbidden := []string{
		modPrefix + "gfx",
		modPrefix + "term",
		modPrefix + "internal/gfx",
		modPrefix + "internal/term",
	}

	for _, target := range targets {
		t.Run(target.goos+"/"+target.goarch, func(t *testing.T) {
			cmd := exec.Command("go", "list", "-f", "{{range .Deps}}{{println .}}{{end}}", ".")
			cmd.Env = append(cmd.Environ(),
				"CGO_ENABLED=0",
				"GOOS="+target.goos,
				"GOARCH="+target.goarch,
			)
			out, err := cmd.Output()
			if err != nil {
				t.Fatalf("go list failed: %v", err)
			}
			for dep := range strings.SplitSeq(string(out), "\n") {
				dep = strings.TrimSpace(dep)
				if dep == "" {
					continue
				}
				for _, bad := range forbidden {
					if dep == bad || strings.HasPrefix(dep, bad+"/") {
						t.Fatalf("platform/tray transitively imports forbidden package %q for %s/%s", dep, target.goos, target.goarch)
					}
				}
			}
		})
	}
}
