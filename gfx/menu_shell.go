package gfx

import (
	"image"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

type menuOverlayPalette = shell.Palette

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
