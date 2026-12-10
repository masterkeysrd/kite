package shell_test

import (
	"image"
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

func macPalette(scheme event.ColorScheme) shell.Palette {
	tr := platform.Traits{ShortcutOS: "darwin", MenuOverlay: platform.MenuOverlayMacOS}
	th := theme.Theme{SystemScheme: scheme, Scheme: scheme}.Normalized()
	return shell.PaletteFor(tr, th, false)
}

func TestResolveMenuIconImageTemplateTinting(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 255}) // solid black silhouette
	src.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 0})   // transparent pixel

	darkPal := macPalette(event.ColorSchemeDark)
	lightPal := macPalette(event.ColorSchemeLight)

	// Non-template image must be returned untouched.
	rawIcon := menu.ImageIcon(src)
	if got := shell.MenuIconImage(rawIcon, false, darkPal); got != src {
		t.Fatal("expected non-template icon image to be returned unchanged")
	}

	// Template icon in dark mode adopts darkPal.Text RGB while preserving alpha.
	tmplIcon := menu.TemplateIcon(src)
	darkImg := shell.MenuIconImage(tmplIcon, false, darkPal)
	darkNRGBA, ok := darkImg.(*image.NRGBA)
	if !ok {
		t.Fatalf("expected *image.NRGBA, got %T", darkImg)
	}
	if px := darkNRGBA.NRGBAAt(0, 0); px.R != darkPal.Text.R || px.G != darkPal.Text.G || px.B != darkPal.Text.B || px.A != 255 {
		t.Fatalf("dark template pixel = %+v, want rgb=(%d,%d,%d) a=255", px, darkPal.Text.R, darkPal.Text.G, darkPal.Text.B)
	}
	if px := darkNRGBA.NRGBAAt(1, 0); px.A != 0 {
		t.Fatalf("transparent template pixel alpha = %d, want 0", px.A)
	}

	// Repeated lookups hit the cache and keep stable pointer identity.
	if again := shell.MenuIconImage(tmplIcon, false, darkPal); again != darkImg {
		t.Fatal("expected cached template icon pointer to stay stable")
	}

	// Disabled template icon adopts disabledInk.
	disabledImg := shell.MenuIconImage(tmplIcon, true, darkPal).(*image.NRGBA)
	if px := disabledImg.NRGBAAt(0, 0); px.R != darkPal.DisabledInk.R || px.G != darkPal.DisabledInk.G || px.B != darkPal.DisabledInk.B {
		t.Fatalf("disabled template pixel = %+v, want rgb=(%d,%d,%d)", px, darkPal.DisabledInk.R, darkPal.DisabledInk.G, darkPal.DisabledInk.B)
	}

	// Light mode template icon adopts lightPal.Text.
	lightImg := shell.MenuIconImage(tmplIcon, false, lightPal).(*image.NRGBA)
	if px := lightImg.NRGBAAt(0, 0); px.R != lightPal.Text.R || px.G != lightPal.Text.G || px.B != lightPal.Text.B {
		t.Fatalf("light template pixel = %+v, want rgb=(%d,%d,%d)", px, lightPal.Text.R, lightPal.Text.G, lightPal.Text.B)
	}
}

func TestMenuVectorChevronAndCheckTemplates(t *testing.T) {
	darkPal := macPalette(event.ColorSchemeDark)
	lightPal := macPalette(event.ColorSchemeLight)

	chev := shell.ChevronIcon(false, darkPal).(*image.NRGBA)
	if chev.Bounds().Dx() != 24 || chev.Bounds().Dy() != 24 {
		t.Fatalf("chevron bounds = %v, want 24x24", chev.Bounds())
	}
	// Apex at (16, 12) should be opaque in darkPal.Text; top-left corner transparent.
	if px := chev.NRGBAAt(15, 11); px.A < 200 || px.R != darkPal.Text.R || px.G != darkPal.Text.G || px.B != darkPal.Text.B {
		t.Fatalf("chevron apex pixel = %+v, want opaque darkPal.Text", px)
	}
	if px := chev.NRGBAAt(0, 0); px.A != 0 {
		t.Fatalf("chevron corner alpha = %d, want 0", px.A)
	}

	chk := shell.CheckIcon(false, lightPal).(*image.NRGBA)
	// Vertex at (9.5, 18) should be opaque in lightPal.Text; top-left corner transparent.
	if px := chk.NRGBAAt(9, 17); px.A < 200 || px.R != lightPal.Text.R || px.G != lightPal.Text.G || px.B != lightPal.Text.B {
		t.Fatalf("checkmark vertex pixel = %+v, want opaque lightPal.Text", px)
	}
	if px := chk.NRGBAAt(0, 0); px.A != 0 {
		t.Fatalf("checkmark corner alpha = %d, want 0", px.A)
	}
	if again := shell.ChevronIcon(false, darkPal); again != chev {
		t.Fatal("expected chevron icon to be cached across calls")
	}
}

func TestMenuOverlayThemeForOS(t *testing.T) {
	dark := theme.Theme{
		SystemScheme: event.ColorSchemeDark,
		Scheme:       event.ColorSchemeDark,
	}.Normalized()

	// Windows 11 (backdropActive == true): transparent client surface over DWM Acrylic,
	// no duplicate inner border, WinUI 3 14px typography, 16px icons, full-width separators.
	win11 := shell.PaletteForLook(platform.MenuOverlayWindows, dark, true)
	if win11.PopupBg.A != 0 {
		t.Fatalf("win11 popupBg = %+v, want transparent over DWM Acrylic", win11.PopupBg)
	}
	if win11.PopupBorder.Widths.Top != 0 {
		t.Fatalf("win11 popupBorder width = %v, want 0 (DWM draws rounded rim)", win11.PopupBorder.Widths.Top)
	}
	if win11.FontSize != 14 || win11.IconSize != 16 || win11.SepMarginH != 0 || win11.RowRadius != 4 {
		t.Fatalf("unexpected WinUI 3 metrics: font=%.0f icon=%.0f sepH=%.0f rowR=%.0f",
			win11.FontSize, win11.IconSize, win11.SepMarginH, win11.RowRadius)
	}

	// Older Windows / opaque fallback (backdropActive == false): opaque surface + 1px border.
	win10 := shell.PaletteForLook(platform.MenuOverlayWindows, dark, false)
	if win10.PopupBg.A != 255 || win10.PopupBorder.Widths.Top != 1 {
		t.Fatalf("win10 fallback = bgA:%d borderW:%v, want opaque + 1px border", win10.PopupBg.A, win10.PopupBorder.Widths.Top)
	}

	// macOS (backdropActive == true): subtle translucent tint over Liquid Glass, 13px radius, inset separators.
	mac := shell.PaletteForLook(platform.MenuOverlayMacOS, dark, true)
	if mac.PopupBg.A == 0 || mac.PopupBg.A >= 64 || mac.PopupBorder.Widths.Top != 0 || mac.SepMarginH != 10 {
		t.Fatalf("mac metrics = bgA:%d borderW:%v sepH:%v", mac.PopupBg.A, mac.PopupBorder.Widths.Top, mac.SepMarginH)
	}

	// KDE Plasma 6 Breeze: 6px corners, opaque surface (no blur bleed), inset separators, accent-bordered hover & checkbox.
	kde := shell.PaletteForLook(platform.MenuOverlayKDE, dark, true)
	if kde.PopupBorder.Radius.TopLeft != 6 || kde.SepMarginH != 4 || kde.RowRadius != 4 {
		t.Fatalf("kde metrics = radius:%v sepH:%v rowR:%v, want 6/4/4",
			kde.PopupBorder.Radius.TopLeft, kde.SepMarginH, kde.RowRadius)
	}
	if kde.PopupBg.A != 255 {
		t.Fatalf("kde popupBg.A = %d, want 255 (opaque Breeze menu)", kde.PopupBg.A)
	}
	if !kde.CheckBox || !kde.SeparateChevronCol {
		t.Fatal("expected KDE Breeze palette to enable rounded checkbox and separate chevron column")
	}
	if _, ok := shell.CheckSlotStyle(true, false, false, kde).BorderOpt().Get(); !ok {
		t.Fatal("expected KDE Breeze unchecked checkable item to keep persistent checkbox border")
	}
	if _, ok := shell.CheckSlotStyle(false, false, false, kde).BorderOpt().Get(); ok {
		t.Fatal("expected KDE Breeze non-checkable action item not to draw a checkbox border")
	}
	if _, ok := kde.HoverStyle.BorderOpt().Get(); !ok {
		t.Fatal("expected KDE Breeze hover style to include 1px accent border")
	}

	// GNOME Adwaita: 12px corners, 260px minWidth, thin chevron, full-width separators, neutral hover pill without border.
	gnome := shell.PaletteForLook(platform.MenuOverlayGNOME, dark, false)
	if gnome.PopupBorder.Radius.TopLeft != 12 || gnome.SepMarginH != 0 || gnome.RowRadius != 6 || gnome.MinWidth != 260 || !gnome.ThinChevron {
		t.Fatalf("gnome metrics = radius:%v sepH:%v rowR:%v minW:%v thin:%v, want 12/0/6/260/true",
			gnome.PopupBorder.Radius.TopLeft, gnome.SepMarginH, gnome.RowRadius, gnome.MinWidth, gnome.ThinChevron)
	}
	if _, ok := gnome.HoverStyle.BorderOpt().Get(); ok {
		t.Fatal("expected GNOME Adwaita hover style not to set a border")
	}
}
