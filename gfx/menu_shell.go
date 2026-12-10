package gfx

import (
	"image"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

type menuOverlayPalette = shell.Palette

func withinNode(root dom.Element, n dom.Node) bool {
	return root != nil && n != nil && (dom.Node(root) == n || root.Contains(n))
}

type strokeSeg struct {
	ax, ay, bx, by float64
}

func rasterizeStrokeTemplate(size int, halfStroke float64, segs ...strokeSeg) *image.NRGBA {
	conv := make([]shell.StrokeSeg, len(segs))
	for i, s := range segs {
		conv[i] = shell.StrokeSeg{AX: s.ax, AY: s.ay, BX: s.bx, BY: s.by}
	}
	return shell.RasterizeStroke(size, halfStroke, conv...)
}

func menuOverlayThemeFor(tr platform.Traits, th Theme, backdropActive bool) menuOverlayPalette {
	return shell.PaletteFor(tr, th, backdropActive)
}

func menuOverlayThemeForLook(
	look platform.MenuOverlayLook,
	th Theme,
	backdropActive bool,
) menuOverlayPalette {
	return shell.PaletteForLook(look, th, backdropActive)
}

func menuChevronIcon(disabled bool, pal menuOverlayPalette) image.Image {
	return shell.ChevronIcon(disabled, pal)
}

func menuCheckIcon(disabled bool, pal menuOverlayPalette) image.Image {
	return shell.CheckIcon(disabled, pal)
}

func menuCheckSlotStyle(checkable, checked, disabled bool, pal menuOverlayPalette) style.Style {
	return shell.CheckSlotStyle(checkable, checked, disabled, pal)
}

func resolveMenuIconImage(icon menu.Icon, disabled bool, pal menuOverlayPalette) image.Image {
	return shell.MenuIconImage(icon, disabled, pal)
}

func tintTemplateImage(src image.Image, tint style.Color) image.Image {
	return shell.TintTemplate(src, tint)
}

func menuHasIcons(m menu.Menu) bool { return shell.HasIcons(m) }

func menuHasChecks(m menu.Menu) bool { return shell.HasChecks(m) }

func menuHasSubmenus(m menu.Menu) bool { return shell.HasSubmenus(m) }

func menuShortcutColumnWidth(m menu.Menu, shortcutOS string) float32 {
	return shell.ShortcutColumnWidth(m, shortcutOS)
}

func menuRightColumnWidth(m menu.Menu, shortcutOS string) float32 {
	return shell.RightColumnWidth(m, shortcutOS)
}

// menuHamburgerIcon returns the line.3.horizontal SF Symbols-style hamburger
// template tinted with the theme's toolbar icon ink for the given scheme. On
// platforms with translucent toolbar ink (macOS), the ink carries its
// translucency (alpha 210) and the tint multiplies it into the mask.
func menuHamburgerIcon(tr platform.Traits, dark bool) image.Image {
	ink := menuToolbarInk(dark)
	if tr.TranslucentToolbarInk {
		ink.A = 210
	}
	return shell.TintHamburger(ink)
}
