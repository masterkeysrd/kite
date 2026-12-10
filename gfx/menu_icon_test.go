package gfx

import (
	"image"
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestResolveMenuIconImageTemplateTinting(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 255}) // solid black silhouette
	src.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 0})   // transparent pixel

	darkPal := menuOverlayTheme(platform.Traits{ShortcutOS: "darwin", MenuOverlay: platform.MenuOverlayMacOS}, event.ColorSchemeDark)
	lightPal := menuOverlayTheme(platform.Traits{ShortcutOS: "darwin", MenuOverlay: platform.MenuOverlayMacOS}, event.ColorSchemeLight)

	// Non-template image must be returned untouched.
	rawIcon := menu.ImageIcon(src)
	if got := resolveMenuIconImage(rawIcon, false, darkPal); got != src {
		t.Fatal("expected non-template icon image to be returned unchanged")
	}

	// Template icon in dark mode adopts darkPal.text RGB while preserving alpha.
	tmplIcon := menu.TemplateIcon(src)
	darkImg := resolveMenuIconImage(tmplIcon, false, darkPal)
	darkNRGBA, ok := darkImg.(*image.NRGBA)
	if !ok {
		t.Fatalf("expected *image.NRGBA, got %T", darkImg)
	}
	if px := darkNRGBA.NRGBAAt(0, 0); px.R != darkPal.text.R || px.G != darkPal.text.G || px.B != darkPal.text.B || px.A != 255 {
		t.Fatalf("dark template pixel = %+v, want rgb=(%d,%d,%d) a=255", px, darkPal.text.R, darkPal.text.G, darkPal.text.B)
	}
	if px := darkNRGBA.NRGBAAt(1, 0); px.A != 0 {
		t.Fatalf("transparent template pixel alpha = %d, want 0", px.A)
	}

	// Repeated lookups hit the cache and keep stable pointer identity.
	if again := resolveMenuIconImage(tmplIcon, false, darkPal); again != darkImg {
		t.Fatal("expected cached template icon pointer to stay stable")
	}

	// Disabled template icon adopts disabledInk.
	disabledImg := resolveMenuIconImage(tmplIcon, true, darkPal).(*image.NRGBA)
	if px := disabledImg.NRGBAAt(0, 0); px.R != darkPal.disabledInk.R || px.G != darkPal.disabledInk.G || px.B != darkPal.disabledInk.B {
		t.Fatalf("disabled template pixel = %+v, want rgb=(%d,%d,%d)", px, darkPal.disabledInk.R, darkPal.disabledInk.G, darkPal.disabledInk.B)
	}

	// Light mode template icon adopts lightPal.text.
	lightImg := resolveMenuIconImage(tmplIcon, false, lightPal).(*image.NRGBA)
	if px := lightImg.NRGBAAt(0, 0); px.R != lightPal.text.R || px.G != lightPal.text.G || px.B != lightPal.text.B {
		t.Fatalf("light template pixel = %+v, want rgb=(%d,%d,%d)", px, lightPal.text.R, lightPal.text.G, lightPal.text.B)
	}
}

func TestMenuVectorChevronAndCheckTemplates(t *testing.T) {
	darkPal := menuOverlayTheme(platform.Traits{ShortcutOS: "darwin", MenuOverlay: platform.MenuOverlayMacOS}, event.ColorSchemeDark)
	lightPal := menuOverlayTheme(platform.Traits{ShortcutOS: "darwin", MenuOverlay: platform.MenuOverlayMacOS}, event.ColorSchemeLight)

	chev := menuChevronIcon(false, darkPal).(*image.NRGBA)
	if chev.Bounds().Dx() != 24 || chev.Bounds().Dy() != 24 {
		t.Fatalf("chevron bounds = %v, want 24x24", chev.Bounds())
	}
	// Apex at (16, 12) should be opaque in darkPal.text; top-left corner transparent.
	if px := chev.NRGBAAt(15, 11); px.A < 200 || px.R != darkPal.text.R || px.G != darkPal.text.G || px.B != darkPal.text.B {
		t.Fatalf("chevron apex pixel = %+v, want opaque darkPal.text", px)
	}
	if px := chev.NRGBAAt(0, 0); px.A != 0 {
		t.Fatalf("chevron corner alpha = %d, want 0", px.A)
	}

	chk := menuCheckIcon(false, lightPal).(*image.NRGBA)
	// Vertex at (9.5, 18) should be opaque in lightPal.text; top-left corner transparent.
	if px := chk.NRGBAAt(9, 17); px.A < 200 || px.R != lightPal.text.R || px.G != lightPal.text.G || px.B != lightPal.text.B {
		t.Fatalf("checkmark vertex pixel = %+v, want opaque lightPal.text", px)
	}
	if px := chk.NRGBAAt(0, 0); px.A != 0 {
		t.Fatalf("checkmark corner alpha = %d, want 0", px.A)
	}
	if again := menuChevronIcon(false, darkPal); again != chev {
		t.Fatal("expected chevron icon to be cached across calls")
	}
}

func TestMenuOverlayThemeForOS(t *testing.T) {
	dark := Theme{SystemScheme: ColorSchemeDark, Scheme: ColorSchemeDark}.Normalized()

	// Windows 11 (backdropActive == true): transparent client surface over DWM Acrylic,
	// no duplicate inner border, WinUI 3 14px typography, 16px icons, full-width separators.
	win11 := menuOverlayThemeForLook(platform.MenuOverlayWindows, dark, true)
	if win11.popupBg.A != 0 {
		t.Fatalf("win11 popupBg = %+v, want transparent over DWM Acrylic", win11.popupBg)
	}
	if win11.popupBorder.Widths.Top != 0 {
		t.Fatalf("win11 popupBorder width = %v, want 0 (DWM draws rounded rim)", win11.popupBorder.Widths.Top)
	}
	if win11.fontSize != 14 || win11.iconSize != 16 || win11.sepMarginH != 0 || win11.rowRadius != 4 {
		t.Fatalf("unexpected WinUI 3 metrics: font=%.0f icon=%.0f sepH=%.0f rowR=%.0f",
			win11.fontSize, win11.iconSize, win11.sepMarginH, win11.rowRadius)
	}

	// Older Windows / opaque fallback (backdropActive == false): opaque surface + 1px border.
	win10 := menuOverlayThemeForLook(platform.MenuOverlayWindows, dark, false)
	if win10.popupBg.A != 255 || win10.popupBorder.Widths.Top != 1 {
		t.Fatalf("win10 fallback = bgA:%d borderW:%v, want opaque + 1px border", win10.popupBg.A, win10.popupBorder.Widths.Top)
	}

	// macOS (backdropActive == true): subtle translucent tint over Liquid Glass, 13px radius, inset separators.
	mac := menuOverlayThemeForLook(platform.MenuOverlayMacOS, dark, true)
	if mac.popupBg.A == 0 || mac.popupBg.A >= 64 || mac.popupBorder.Widths.Top != 0 || mac.sepMarginH != 10 {
		t.Fatalf("mac metrics = bgA:%d borderW:%v sepH:%v", mac.popupBg.A, mac.popupBorder.Widths.Top, mac.sepMarginH)
	}

	// KDE Plasma 6 Breeze: 6px corners, opaque surface (no blur bleed), inset separators, accent-bordered hover & checkbox.
	kde := menuOverlayThemeForLook(platform.MenuOverlayKDE, dark, true)
	if kde.popupBorder.Radius.TopLeft != 6 || kde.sepMarginH != 4 || kde.rowRadius != 4 {
		t.Fatalf("kde metrics = radius:%v sepH:%v rowR:%v, want 6/4/4",
			kde.popupBorder.Radius.TopLeft, kde.sepMarginH, kde.rowRadius)
	}
	if kde.popupBg.A != 255 {
		t.Fatalf("kde popupBg.A = %d, want 255 (opaque Breeze menu)", kde.popupBg.A)
	}
	if !kde.checkBox || !kde.separateChevronCol {
		t.Fatal("expected KDE Breeze palette to enable rounded checkbox and separate chevron column")
	}
	if _, ok := menuCheckSlotStyle(true, false, false, kde).BorderOpt().Get(); !ok {
		t.Fatal("expected KDE Breeze unchecked checkable item to keep persistent checkbox border")
	}
	if _, ok := menuCheckSlotStyle(false, false, false, kde).BorderOpt().Get(); ok {
		t.Fatal("expected KDE Breeze non-checkable action item not to draw a checkbox border")
	}
	if _, ok := kde.hoverStyle.BorderOpt().Get(); !ok {
		t.Fatal("expected KDE Breeze hover style to include 1px accent border")
	}

	// GNOME Adwaita: 12px corners, 260px minWidth, thin chevron, full-width separators, neutral hover pill without border.
	gnome := menuOverlayThemeForLook(platform.MenuOverlayGNOME, dark, false)
	if gnome.popupBorder.Radius.TopLeft != 12 || gnome.sepMarginH != 0 || gnome.rowRadius != 6 || gnome.minWidth != 260 || !gnome.thinChevron {
		t.Fatalf("gnome metrics = radius:%v sepH:%v rowR:%v minW:%v thin:%v, want 12/0/6/260/true",
			gnome.popupBorder.Radius.TopLeft, gnome.sepMarginH, gnome.rowRadius, gnome.minWidth, gnome.thinChevron)
	}
	if _, ok := gnome.hoverStyle.BorderOpt().Get(); ok {
		t.Fatal("expected GNOME Adwaita hover style not to set a border")
	}
}
