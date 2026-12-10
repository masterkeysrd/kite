package cocoa

import (
	"sync"
	"sync/atomic"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestCoordinateSpaces(t *testing.T) {
	for _, tc := range []struct {
		name             string
		y, height, scale float64
		logical          float32
		pixels           float64
	}{
		{"top edge", 100, 100, 1, 0, 0},
		{"bottom edge on Retina", 0, 100, 2, 100, 200},
		{"fractional point", 75.5, 100, 2, 24.5, 49},
		{"outside view", 105, 100, 2, -5, -10},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logical := FlipY(tc.y, tc.height)
			if logical != tc.logical {
				t.Errorf("logical y = %v, want %v", logical, tc.logical)
			}
			if px := backingPixels(float64(logical), tc.scale); px != tc.pixels {
				t.Errorf("backing y = %v, want %v", px, tc.pixels)
			}
		})
	}
}

func TestIMERectToAppKitView(t *testing.T) {
	for _, tc := range []struct {
		name         string
		rect         geom.Rect
		viewHeight   float64
		wantX, wantY float64
		wantW, wantH float64
	}{
		{
			name:       "top of view",
			rect:       geom.Rect{Origin: geom.Point{X: 12, Y: 0}, Size: geom.Size{Width: 2, Height: 18}},
			viewHeight: 600,
			wantX:      12, wantY: 582, wantW: 2, wantH: 18,
		},
		{
			name:       "mid view",
			rect:       geom.Rect{Origin: geom.Point{X: 120.5, Y: 40}, Size: geom.Size{Width: 1.5, Height: 20}},
			viewHeight: 400,
			wantX:      120.5, wantY: 340, wantW: 1.5, wantH: 20,
		},
		{
			name:       "zero size clamped to 1x1",
			rect:       geom.Rect{Origin: geom.Point{X: 5, Y: 10}, Size: geom.Size{Width: 0, Height: 0}},
			viewHeight: 100,
			wantX:      5, wantY: 89, wantW: 1, wantH: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x, y, w, h := imeRectToAppKitView(tc.rect, tc.viewHeight)
			if x != tc.wantX || y != tc.wantY || w != tc.wantW || h != tc.wantH {
				t.Errorf("imeRectToAppKitView(%+v, %v) = (%v, %v, %v, %v), want (%v, %v, %v, %v)",
					tc.rect, tc.viewHeight, x, y, w, h, tc.wantX, tc.wantY, tc.wantW, tc.wantH)
			}
		})
	}
}

func TestContextMenuPointToAppKitView(t *testing.T) {
	tests := []struct {
		name       string
		x, y       float32
		viewHeight float64
		wantX      float64
		wantY      float64
	}{
		{"top-left", 10, 0, 600, 10, 600},
		{"middle", 125.5, 200, 600, 125.5, 400},
		{"bottom", 40, 600, 600, 40, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gx, gy := contextMenuPointToAppKitView(tc.x, tc.y, tc.viewHeight)
			if gx != tc.wantX || gy != tc.wantY {
				t.Errorf("contextMenuPointToAppKitView(%v, %v, %v) = (%v, %v), want (%v, %v)",
					tc.x, tc.y, tc.viewHeight, gx, gy, tc.wantX, tc.wantY)
			}
		})
	}
}

func TestAnchorPanelTopLeft(t *testing.T) {
	visible := geom.Rect{
		Origin: geom.Point{X: 0, Y: 24},
		Size:   geom.Size{Width: 1440, Height: 816},
	}

	tests := []struct {
		name      string
		anchor    geom.Rect
		hasAnchor bool
		visible   geom.Rect
		panelW    float32
		panelH    float32
		gap       float32
		want      geom.Point
	}{
		{
			name:      "left-aligned below menu bar icon",
			anchor:    geom.Rect{Origin: geom.Point{X: 800, Y: 0}, Size: geom.Size{Width: 28, Height: 24}},
			hasAnchor: true,
			visible:   visible,
			panelW:    320,
			panelH:    400,
			gap:       4,
			want:      geom.Point{X: 796, Y: 28},
		},
		{
			name:      "clamped to right edge of visible frame with gap",
			anchor:    geom.Rect{Origin: geom.Point{X: 1380, Y: 0}, Size: geom.Size{Width: 28, Height: 24}},
			hasAnchor: true,
			visible:   visible,
			panelW:    320,
			panelH:    400,
			gap:       4,
			want:      geom.Point{X: 1116, Y: 28},
		},
		{
			name:      "clamped to left edge of visible frame with gap",
			anchor:    geom.Rect{Origin: geom.Point{X: 2, Y: 0}, Size: geom.Size{Width: 24, Height: 24}},
			hasAnchor: true,
			visible:   visible,
			panelW:    320,
			panelH:    400,
			gap:       4,
			want:      geom.Point{X: 4, Y: 28},
		},
		{
			name:      "preserves gap below notched menu bar",
			anchor:    geom.Rect{Origin: geom.Point{X: 900, Y: 6}, Size: geom.Size{Width: 40, Height: 24}},
			hasAnchor: true,
			visible: geom.Rect{
				Origin: geom.Point{X: 0, Y: 37},
				Size:   geom.Size{Width: 1512, Height: 945},
			},
			panelW: 360,
			panelH: 300,
			gap:    6,
			want:   geom.Point{X: 896, Y: 43},
		},
		{
			name:      "flips above anchor near bottom of screen",
			anchor:    geom.Rect{Origin: geom.Point{X: 500, Y: 800}, Size: geom.Size{Width: 40, Height: 24}},
			hasAnchor: true,
			visible:   visible,
			panelW:    300,
			panelH:    200,
			gap:       4,
			want:      geom.Point{X: 496, Y: 596},
		},
		{
			name:      "unanchored defaults to top-right",
			hasAnchor: false,
			visible:   visible,
			panelW:    320,
			panelH:    400,
			gap:       8,
			want:      geom.Point{X: 1112, Y: 32},
		},
		{
			name:      "panel larger than visible frame clamps to visible origin",
			anchor:    geom.Rect{Origin: geom.Point{X: 100, Y: 0}, Size: geom.Size{Width: 24, Height: 24}},
			hasAnchor: true,
			visible:   geom.Rect{Origin: geom.Point{X: 10, Y: 24}, Size: geom.Size{Width: 200, Height: 200}},
			panelW:    320,
			panelH:    400,
			gap:       -5,
			want:      geom.Point{X: 10, Y: 24},
		},
		{
			name:      "secondary display with negative Y",
			anchor:    geom.Rect{Origin: geom.Point{X: 200, Y: -1080}, Size: geom.Size{Width: 24, Height: 24}},
			hasAnchor: true,
			visible:   geom.Rect{Origin: geom.Point{X: 0, Y: -1056}, Size: geom.Size{Width: 1920, Height: 1056}},
			panelW:    300,
			panelH:    360,
			gap:       4,
			want:      geom.Point{X: 196, Y: -1052},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := anchorPanelTopLeft(tc.anchor, tc.hasAnchor, tc.visible, tc.panelW, tc.panelH, tc.gap)
			if got != tc.want {
				t.Errorf("anchorPanelTopLeft = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestTopLeftToAppKitScreenPoint(t *testing.T) {
	x, y := topLeftToAppKitScreenPoint(geom.Point{X: 1120, Y: 28}, 900)
	if x != 1120 || y != 872 {
		t.Fatalf("topLeftToAppKitScreenPoint = (%v, %v), want (1120, 872)", x, y)
	}
}

func TestClampPopupTopLeft(t *testing.T) {
	visible := geom.Rect{
		Origin: geom.Point{X: 0, Y: 24},
		Size:   geom.Size{Width: 1440, Height: 876},
	}
	tests := []struct {
		name string
		pos  geom.Point
		w, h float32
		want geom.Point
	}{
		{"fits inside", geom.Point{X: 300, Y: 200}, 220, 180, geom.Point{X: 300, Y: 200}},
		{"flips left near right edge", geom.Point{X: 1350, Y: 200}, 220, 180, geom.Point{X: 1130, Y: 200}},
		{"flips up near bottom edge", geom.Point{X: 300, Y: 820}, 220, 180, geom.Point{X: 300, Y: 640}},
		{"clamps top below menu bar", geom.Point{X: 100, Y: 10}, 220, 180, geom.Point{X: 100, Y: 24}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := clampPopupTopLeft(tc.pos, visible, tc.w, tc.h); got != tc.want {
				t.Fatalf("clampPopupTopLeft(%+v) = %+v, want %+v", tc.pos, got, tc.want)
			}
		})
	}
}

func TestScrollDelta(t *testing.T) {
	for _, tc := range []struct {
		name    string
		delta   float64
		precise bool
		want    float32
	}{
		{"trackpad", -0.5, true, -0.5},
		{"wheel", 2, false, 32},
		{"reverse wheel", -1, false, -16},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := scrollDelta(tc.delta, tc.precise); got != tc.want {
				t.Errorf("delta = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAppearance(t *testing.T) {
	for _, tc := range []struct {
		name string
		want event.ColorScheme
	}{
		{"NSAppearanceNameDarkAqua", event.ColorSchemeDark},
		{"NSAppearanceNameAqua", event.ColorSchemeLight},
		{"NSAppearanceNameAccessibilityHighContrastDarkAqua", event.ColorSchemeDark},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := appearance(tc.name); got != tc.want {
				t.Errorf("scheme = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestBackdropMaterial(t *testing.T) {
	for _, tc := range []struct {
		name     string
		backdrop theme.Backdrop
		wantMat  int
		wantOK   bool
	}{
		{"none", theme.BackdropNone, 0, false},
		{"panel", theme.BackdropPanel, 6, true},
		{"window", theme.BackdropWindow, 21, true},
		{"sidebar", theme.BackdropSidebar, 7, true},
		{"unknown", theme.Backdrop(99), 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mat, ok := backdropMaterial(tc.backdrop)
			if mat != tc.wantMat || ok != tc.wantOK {
				t.Errorf("backdropMaterial(%v) = (%d, %v), want (%d, %v)", tc.backdrop, mat, ok, tc.wantMat, tc.wantOK)
			}
		})
	}
}

func TestAppearanceNameForPreference(t *testing.T) {
	for _, tc := range []struct {
		name string
		pref theme.Preference
		want string
	}{
		{"system", theme.PreferenceSystem, ""},
		{"light", theme.PreferenceLight, "NSAppearanceNameAqua"},
		{"dark", theme.PreferenceDark, "NSAppearanceNameDarkAqua"},
		{"unknown", theme.Preference(99), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := appearanceNameForPreference(tc.pref); got != tc.want {
				t.Errorf("appearanceNameForPreference(%v) = %q, want %q", tc.pref, got, tc.want)
			}
		})
	}
}

func TestWakeCoalescesConcurrentRequests(t *testing.T) {
	var batch wakeBatch
	for range 3 {
		if !batch.beginSleep() {
			t.Fatal("expected idle batch to enter sleep")
		}
		var workers sync.WaitGroup
		var posts atomic.Int32
		for range 100 {
			workers.Go(func() {
				if batch.request() {
					posts.Add(1)
				}
			})
		}
		workers.Wait()
		batch.endSleep()
		if n := posts.Load(); n != 1 {
			t.Fatalf("posted %d events for one batch, want 1", n)
		}
		batch.consume()
	}
}

func TestWakeSkipsPostWhileAwake(t *testing.T) {
	var batch wakeBatch
	if batch.request() {
		t.Fatal("expected no synthetic post while main loop is awake")
	}
	if batch.beginSleep() {
		t.Fatal("expected beginSleep to decline sleeping while wake is pending")
	}
	batch.consume()
	if !batch.beginSleep() {
		t.Fatal("expected beginSleep to sleep once pending wake is consumed")
	}
	if !batch.request() {
		t.Fatal("expected synthetic post while sleeping")
	}
	batch.endSleep()
}

func TestWantsMacOSTransparentSurface(t *testing.T) {
	tests := []struct {
		name string
		opts platform.WindowOptions
		want bool
	}{
		{"transparent unset stays opaque", platform.WindowOptions{}, false},
		{"transparent on standard titled window", platform.WindowOptions{Transparent: true}, true},
		{"transparent frameless", platform.WindowOptions{Transparent: true, Frameless: true}, true},
		{"transparent panel", platform.WindowOptions{Transparent: true, Role: platform.WindowRolePanel}, true},
		{"transparent custom titlebar", platform.WindowOptions{Transparent: true, TitleBarStyle: platform.TitleBarCustom}, true},
		{"custom titlebar without transparent stays opaque", platform.WindowOptions{TitleBarStyle: platform.TitleBarCustom}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := wantsMacOSTransparentSurface(tc.opts); got != tc.want {
				t.Errorf("wantsMacOSTransparentSurface(%+v) = %v, want %v", tc.opts, got, tc.want)
			}
		})
	}
}

func TestResolveMacOSBackdropMaterial(t *testing.T) {
	tests := []struct {
		name      string
		pref      platform.MacOSBackdropMaterial
		backdrop  theme.Backdrop
		isPanel   bool
		glass     bool
		wantGlass bool
		wantMat   int
		wantStyle int
		wantOK    bool
	}{
		{
			name:     "auto maps semantic backdrop",
			pref:     platform.MacOSBackdropAuto,
			backdrop: theme.BackdropWindow,
			wantMat:  nsVisualEffectMaterialUnderWindowBackground,
			wantOK:   true,
		},
		{
			name:     "auto with none backdrop is unsupported",
			pref:     platform.MacOSBackdropAuto,
			backdrop: theme.BackdropNone,
			wantOK:   false,
		},
		{
			name:      "auto panel defaults to liquid glass on macOS 26",
			pref:      platform.MacOSBackdropAuto,
			backdrop:  theme.BackdropPanel,
			isPanel:   true,
			glass:     true,
			wantGlass: true,
			wantStyle: nsGlassEffectStyleRegular,
			wantOK:    true,
		},
		{
			name:     "auto panel falls back to vibrancy below macOS 26",
			pref:     platform.MacOSBackdropAuto,
			backdrop: theme.BackdropPanel,
			isPanel:  true,
			glass:    false,
			wantMat:  nsVisualEffectMaterialPopover,
			wantOK:   true,
		},
		{
			name:      "liquid glass on macOS 26",
			pref:      platform.MacOSBackdropLiquidGlass,
			backdrop:  theme.BackdropWindow,
			glass:     true,
			wantGlass: true,
			wantStyle: nsGlassEffectStyleRegular,
			wantOK:    true,
		},
		{
			name:      "liquid glass clear on macOS 26",
			pref:      platform.MacOSBackdropLiquidGlassClear,
			backdrop:  theme.BackdropPanel,
			glass:     true,
			wantGlass: true,
			wantStyle: nsGlassEffectStyleClear,
			wantOK:    true,
		},
		{
			name:     "liquid glass falls back to vibrancy below macOS 26",
			pref:     platform.MacOSBackdropLiquidGlass,
			backdrop: theme.BackdropPanel,
			glass:    false,
			wantMat:  nsVisualEffectMaterialPopover,
			wantOK:   true,
		},
		{
			name:     "under window background override",
			pref:     platform.MacOSBackdropUnderWindowBackground,
			backdrop: theme.BackdropWindow,
			wantMat:  nsVisualEffectMaterialUnderWindowBackground,
			wantOK:   true,
		},
		{
			name:     "sidebar override",
			pref:     platform.MacOSBackdropSidebar,
			backdrop: theme.BackdropWindow,
			wantMat:  nsVisualEffectMaterialSidebar,
			wantOK:   true,
		},
		{
			name:     "popover override",
			pref:     platform.MacOSBackdropPopover,
			backdrop: theme.BackdropWindow,
			wantMat:  nsVisualEffectMaterialPopover,
			wantOK:   true,
		},
		{
			name:     "hud window override",
			pref:     platform.MacOSBackdropHUDWindow,
			backdrop: theme.BackdropWindow,
			wantMat:  nsVisualEffectMaterialHUDWindow,
			wantOK:   true,
		},
		{
			name:     "unknown override is unsupported",
			pref:     platform.MacOSBackdropMaterial(99),
			backdrop: theme.BackdropWindow,
			wantOK:   false,
		},
		{
			name:     "none backdrop clears even with glass override",
			pref:     platform.MacOSBackdropLiquidGlass,
			backdrop: theme.BackdropNone,
			glass:    true,
			wantOK:   false,
		},
		{
			name:     "none backdrop clears even with material override",
			pref:     platform.MacOSBackdropSidebar,
			backdrop: theme.BackdropNone,
			wantOK:   false,
		},
		{
			name:     "none backdrop clears even for glass panel",
			pref:     platform.MacOSBackdropAuto,
			backdrop: theme.BackdropNone,
			isPanel:  true,
			glass:    true,
			wantOK:   false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := resolveMacOSBackdropMaterial(tc.pref, tc.backdrop, tc.isPanel, tc.glass)
			if ok != tc.wantOK {
				t.Fatalf("resolveMacOSBackdropMaterial ok = %v, want %v", ok, tc.wantOK)
			}
			if !ok {
				return
			}
			if got.glass != tc.wantGlass {
				t.Errorf("glass = %v, want %v", got.glass, tc.wantGlass)
			}
			if !tc.wantGlass && got.material != tc.wantMat {
				t.Errorf("material = %d, want %d", got.material, tc.wantMat)
			}
			if tc.wantGlass && got.style != tc.wantStyle {
				t.Errorf("style = %d, want %d", got.style, tc.wantStyle)
			}
		})
	}
}

func TestMenuNormalizationForDarwin(t *testing.T) {
	raw := menu.New(
		menu.Submenu("File",
			menu.Item{ID: "new", Label: "New", Shortcut: "primary+n"},
			menu.Separator(),
			menu.RoleItem(menu.RoleQuit),
		),
		menu.Submenu("Edit",
			menu.RoleItem(menu.RoleCopy),
			menu.RoleItem(menu.RolePaste),
		),
		menu.Submenu("Help",
			menu.RoleItem(menu.RoleAbout),
		),
	)

	norm := normalizeForDarwin("Kite", raw)
	if len(norm.Items) != 4 {
		t.Fatalf("normalized top-level count = %d, want 4", len(norm.Items))
	}
	appMenu := norm.Items[0]
	if appMenu.Kind != menu.KindSubmenu || appMenu.Label != "Kite" {
		t.Fatalf("item 0 = %+v, want Application submenu titled Kite", appMenu)
	}
	if _, ok := appMenu.Submenu.FindByID("about"); !ok {
		t.Error("expected RoleAbout extracted into Application submenu")
	}
	if _, ok := appMenu.Submenu.FindByID("quit"); !ok {
		t.Error("expected RoleQuit extracted into Application submenu")
	}
	// Original File menu must remain unmodified and normalized File menu must no longer contain RoleQuit.
	if _, ok := raw.Items[0].Submenu.FindByID("quit"); !ok {
		t.Error("normalizeForDarwin mutated input menu")
	}
	if _, ok := norm.Items[1].Submenu.FindByID("quit"); ok {
		t.Error("expected RoleQuit removed from File submenu")
	}

	// Already-normalized menu should remain intact without creating a second App menu.
	norm2 := normalizeForDarwin("Kite", norm)
	if len(norm2.Items) != 4 || norm2.Items[0].Label != "Kite" {
		t.Errorf("already-normalized menu was altered: %+v", norm2)
	}

	// Top-level RoleAbout/RoleQuit items should also be extracted into App menu.
	topLevel := menu.New(
		menu.RoleItem(menu.RoleAbout),
		menu.Submenu("File", menu.Item{ID: "new", Label: "New"}),
		menu.RoleItem(menu.RoleQuit),
	)
	normTop := normalizeForDarwin("Kite", topLevel)
	if len(normTop.Items) != 2 || normTop.Items[0].Label != "Kite" || normTop.Items[1].Label != "File" {
		t.Fatalf("top-level normalization unexpected: %+v", normTop)
	}
	if len(normTop.Items[0].Submenu.Items) != 3 {
		t.Fatalf("expected About, Separator, Quit in App menu, got %+v", normTop.Items[0].Submenu.Items)
	}
}
