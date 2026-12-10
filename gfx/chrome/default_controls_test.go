package chrome

import (
	"image"
	"testing"

	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestCaptionIconsHavePixelCoverage(t *testing.T) {
	for _, set := range []struct {
		name   string
		chrome platform.TitleBarChrome
	}{
		{"windows", platform.TitleBarChromeWindows},
		{"kde", platform.TitleBarChromeKDE},
		{"gnome", platform.TitleBarChromeGNOME},
	} {
		icons := iconsFor(set.chrome)
		for _, glyph := range []struct {
			name string
			tmpl *image.NRGBA
		}{
			{"minimize", icons.minimize},
			{"maximize", icons.maximize},
			{"restore", icons.restore},
			{"close", icons.close},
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
		if icons.size <= 0 {
			t.Fatalf("%s size = %d, want > 0", set.name, icons.size)
		}
	}
}

func TestCaptionIconsFallBackToGNOME(t *testing.T) {
	got := iconsFor(platform.TitleBarChromeMacOS)
	want := iconsFor(platform.TitleBarChromeGNOME)
	if got.close != want.close || got.size != want.size {
		t.Error("looks without glyphs must use the GNOME ones")
	}
}

func TestControlLookGeometry(t *testing.T) {
	win := controlLookFor(platform.TitleBarChromeWindows, false)
	if win.width != 46 || win.height != 0 || win.gap != 0 {
		t.Fatalf("windows look = width:%v height:%v gap:%v, want 46/0/0",
			win.width, win.height, win.gap)
	}
	if win.closeHover != style.Hex("#c42b1c") {
		t.Fatalf("windows close hover = %v, want #c42b1c", win.closeHover)
	}

	kde := controlLookFor(platform.TitleBarChromeKDE, true)
	if kde.width != 24 || kde.height != 24 || kde.radius != 12 || kde.gap != 6 {
		t.Fatalf("kde look = width:%v height:%v radius:%v gap:%v, want 24/24/12/6",
			kde.width, kde.height, kde.radius, kde.gap)
	}
	if kde.closeHover != style.Hex("#da4453") {
		t.Fatalf("kde close hover = %v, want #da4453", kde.closeHover)
	}
	if icons := iconsFor(platform.TitleBarChromeKDE); icons.size != 16 {
		t.Fatalf("kde icon size = %d, want 16", icons.size)
	}
	if b := iconsFor(platform.TitleBarChromeKDE).close.Bounds(); b.Dx() != 32 || b.Dy() != 32 {
		t.Fatalf("kde close template = %v, want 32x32 2x raster", b.Dx())
	}

	gnome := controlLookFor(platform.TitleBarChromeGNOME, false)
	if gnome.width != 24 || gnome.height != 24 || gnome.radius != 12 || gnome.gap != 8 {
		t.Fatalf("gnome look = width:%v height:%v radius:%v gap:%v, want 24/24/12/8",
			gnome.width, gnome.height, gnome.radius, gnome.gap)
	}
	if gnome.rest.A == 0 {
		t.Fatal("gnome look should have a subtle resting pill fill")
	}
	if icons := iconsFor(platform.TitleBarChromeGNOME); icons.size != 16 {
		t.Fatalf("gnome icon size = %d, want 16", icons.size)
	}

	mac := controlLookFor(platform.TitleBarChromeMacOS, false)
	if !mac.circles || mac.width != 12 {
		t.Fatalf("macos look = %+v, want traffic light circles", mac)
	}
}

func TestControlKindString(t *testing.T) {
	for kind, want := range map[ControlKind]string{
		ControlNone:     "none",
		ControlMinimize: "minimize",
		ControlMaximize: "maximize",
		ControlRestore:  "restore",
		ControlClose:    "close",
	} {
		if got := kind.String(); got != want {
			t.Errorf("ControlKind(%d) = %q, want %q", kind, got, want)
		}
	}
}
