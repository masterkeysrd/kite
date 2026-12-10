package gfx

import (
	"image"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

type menuOverlayPalette = shell.Palette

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
