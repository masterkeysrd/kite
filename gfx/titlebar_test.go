package gfx

import (
	"image"
	"testing"

	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestWithTitleBarStyleAndWindowConfig(t *testing.T) {
	defaultHost := Window().(*windowHost)
	if defaultHost.cfg.TitleBarStyle != TitleBarNative {
		t.Errorf("default Window() TitleBarStyle = %v, want TitleBarNative", defaultHost.cfg.TitleBarStyle)
	}

	customHost := Window(WithTitleBarStyle(TitleBarCustom)).(*windowHost)
	if customHost.cfg.TitleBarStyle != TitleBarCustom {
		t.Errorf("Window(WithTitleBarStyle(TitleBarCustom)) = %v, want TitleBarCustom", customHost.cfg.TitleBarStyle)
	}
	if customHost.cfg.WindowOptions.TitleBarStyle != platform.TitleBarCustom {
		t.Errorf("WindowOptions.TitleBarStyle = %v, want platform.TitleBarCustom", customHost.cfg.WindowOptions.TitleBarStyle)
	}

	defaultCfg := resolveAppWindowConfig(WindowConfig{})
	if defaultCfg.TitleBarStyle != TitleBarNative {
		t.Errorf("default WindowConfig TitleBarStyle = %v, want TitleBarNative", defaultCfg.TitleBarStyle)
	}

	customCfg := resolveAppWindowConfig(WindowConfig{
		Title:         "Unified",
		TitleBarStyle: TitleBarCustom,
	})
	if customCfg.TitleBarStyle != TitleBarCustom {
		t.Errorf("WindowConfig{TitleBarStyle: TitleBarCustom} resolved %v, want TitleBarCustom", customCfg.TitleBarStyle)
	}
}

func TestWindowControlsSetTitleBarStyleNoEngine(t *testing.T) {
	ctrl := WindowControls{}
	if ctrl.SetTitleBarStyle != nil {
		t.Error("zero WindowControls.SetTitleBarStyle should be nil")
	}
	if engine.SetTitleBarStyle(nil, uint8(TitleBarCustom)) {
		t.Error("engine.SetTitleBarStyle(nil, ...) = true, want false")
	}
}

func TestResolveTitleBarChromeKind(t *testing.T) {
	for _, tc := range []struct {
		name    string
		goos    string
		desktop string
		want    titleBarChromeKind
	}{
		{"macOS", "darwin", "", titleBarChromeMacOS},
		{"macOS ignores desktop", "darwin", "KDE", titleBarChromeMacOS},
		{"Windows", "windows", "", titleBarChromeWindows},
		{"KDE Plasma", "linux", "KDE", titleBarChromeKDE},
		{"KDE Plasma colons", "linux", "KDEPlasma", titleBarChromeKDE},
		{"GNOME", "linux", "ubuntu:GNOME", titleBarChromeGNOME},
		{"GNOME plain", "linux", "GNOME", titleBarChromeGNOME},
		{"linux empty desktop", "linux", "", titleBarChromeGNOME},
		{"js wasm fallback", "js", "", titleBarChromeGNOME},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolveTitleBarChromeKind(tc.goos, tc.desktop); got != tc.want {
				t.Fatalf("resolveTitleBarChromeKind(%q, %q) = %v, want %v", tc.goos, tc.desktop, got, tc.want)
			}
		})
	}
}

func TestTitleBarCaptionTemplatesHavePixelCoverage(t *testing.T) {
	initTitleBarCaptionTemplates()
	sets := []struct {
		name  string
		icons titleBarCaptionIcons
	}{
		{"windows", captionIconsWin},
		{"kde", captionIconsKDE},
		{"gnome", captionIconsGnome},
	}
	for _, set := range sets {
		for _, glyph := range []struct {
			name string
			tmpl *image.NRGBA
		}{
			{"minimize", set.icons.minimize},
			{"maximize", set.icons.maximize},
			{"restore", set.icons.restore},
			{"close", set.icons.close},
		} {
			if glyph.tmpl == nil {
				t.Fatalf("%s %s template is nil", set.name, glyph.name)
			}
			covered := 0
			b := glyph.tmpl.Bounds()
			for y := b.Min.Y; y < b.Max.Y; y++ {
				for x := b.Min.X; x < b.Max.X; x++ {
					if glyph.tmpl.NRGBAAt(x, y).A > 0 {
						covered++
					}
				}
			}
			if covered == 0 {
				t.Fatalf("%s %s template has no opaque pixels", set.name, glyph.name)
			}
		}
		if set.icons.iconSize <= 0 {
			t.Fatalf("%s iconSize = %d, want > 0", set.name, set.icons.iconSize)
		}
	}
}

func TestTitleBarCaptionPresetGeometry(t *testing.T) {
	win := titleBarCaptionPresetFor(titleBarChromeWindows, false, 40)
	if win.width != 46 || win.height != 40 || win.gap != 0 || !win.flushRight {
		t.Fatalf("windows preset = width:%v height:%v gap:%v flush:%v, want 46/40/0/true",
			win.width, win.height, win.gap, win.flushRight)
	}
	if win.closeHoverFill != style.Hex("#c42b1c") {
		t.Fatalf("windows close hover = %v, want #c42b1c", win.closeHoverFill)
	}

	kde := titleBarCaptionPresetFor(titleBarChromeKDE, true, 40)
	if kde.width != 24 || kde.height != 24 || kde.radius != 12 || kde.gap != 6 {
		t.Fatalf("kde preset = width:%v height:%v radius:%v gap:%v, want 24/24/12/6",
			kde.width, kde.height, kde.radius, kde.gap)
	}
	if kde.closeHoverFill != style.Hex("#da4453") {
		t.Fatalf("kde close hover = %v, want #da4453", kde.closeHoverFill)
	}
	if kde.icons.iconSize != 16 {
		t.Fatalf("kde icon size = %d, want 16 (native Plasma caption glyph size)", kde.icons.iconSize)
	}
	if b := kde.icons.close.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Fatalf("kde close template = %v, want 32x32 2x raster", b.Dx())
	}

	gnome := titleBarCaptionPresetFor(titleBarChromeGNOME, false, 40)
	if gnome.width != 24 || gnome.height != 24 || gnome.radius != 12 || gnome.gap != 8 {
		t.Fatalf("gnome preset = width:%v height:%v radius:%v gap:%v, want 24/24/12/8",
			gnome.width, gnome.height, gnome.radius, gnome.gap)
	}
	if gnome.restFill.A == 0 {
		t.Fatal("gnome preset should have a subtle resting pill fill")
	}
	if gnome.icons.iconSize != 16 {
		t.Fatalf("gnome icon size = %d, want 16 (native Adwaita caption glyph size)", gnome.icons.iconSize)
	}
}
