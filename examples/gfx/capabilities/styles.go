package main

import (
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// Media queries shared by every component. Glass applies under the window and
// panel backdrops only, so the Sidebar backdrop and no backdrop stay solid.
var (
	darkQ        = demoutil.DarkQuery
	glassQ       = style.Q().Backdrop(style.BackdropWindow, style.BackdropPanel)
	darkGlassQ   = style.Q().Dark().Backdrop(style.BackdropWindow, style.BackdropPanel)
	reducedQ     = style.Q().ReducedTransparency()
	darkReducedQ = style.Q().Dark().ReducedTransparency()
)

// bgOpacity selects the root page background alpha for Ghostty/Alacritty-style
// background-only opacity: only the page tint fades while text and controls
// stay crisp. Card glass is derived from the same value.
type bgOpacity string

const (
	// bgOpacityAuto keeps the page transparent under an OS backdrop and
	// opaque otherwise.
	bgOpacityAuto bgOpacity = "auto"
	bgOpacity100  bgOpacity = "100"
	bgOpacity85   bgOpacity = "85"
	bgOpacity65   bgOpacity = "65"
	bgOpacity40   bgOpacity = "40"
	bgOpacity0    bgOpacity = "0"
)

// bgOpacityCtx shares the selected background opacity with every card.
var bgOpacityCtx = kitex.CreateContext(bgOpacityAuto)

// alpha maps each explicit preset to its 8-bit page alpha.
func (o bgOpacity) alpha() uint8 {
	switch o {
	case bgOpacity85:
		return 217
	case bgOpacity65:
		return 166
	case bgOpacity40:
		return 102
	case bgOpacity0:
		return 0
	default:
		return 255
	}
}

// cardAlpha derives the frosted card fill from the page opacity: the more
// transparent the page, the more see-through the cards.
func (o bgOpacity) cardAlpha(dark bool) uint8 {
	light, night := uint8(140), uint8(118)
	switch o {
	case bgOpacity100:
		light, night = 244, 238
	case bgOpacity85:
		light, night = 200, 180
	case bgOpacity40:
		light, night = 88, 64
	case bgOpacity0:
		light, night = 46, 32
	}
	if dark {
		return night
	}

	return light
}

// readoutLabel formats the live readout for the preset.
func (o bgOpacity) readoutLabel() string {
	if o == bgOpacityAuto {
		return "Auto"
	}

	return string(o) + "% (text crisp)"
}

// logLabel formats the event-log label for the preset.
func (o bgOpacity) logLabel() string {
	if o == bgOpacityAuto {
		return "Auto"
	}

	return string(o) + "%"
}

// pageStyleFor derives the root page style for the selected background opacity.
func pageStyleFor(op bgOpacity) style.Style {
	page := appStyle.Page
	if op == bgOpacityAuto {
		return page.Media(style.Q().Backdrop(), style.S().Background(style.Transparent))
	}

	light := tint(demoutil.PageBg, op.alpha())
	dark := tint(demoutil.DarkPageBg, op.alpha())

	return page.
		Background(light).
		Media(darkQ, style.S().Background(dark)).
		Media(style.Q().Light().Backdrop(), style.S().Background(light)).
		Media(style.Q().Dark().Backdrop(), style.S().Background(dark)).
		Media(reducedQ, style.S().Background(demoutil.PageBg)).
		Media(darkReducedQ, style.S().Background(demoutil.DarkPageBg))
}

// cardSurfaceFor derives the card surface for the selected background opacity.
func cardSurfaceFor(op bgOpacity) style.Style {
	glass := style.S().
		Background(style.RGBA(255, 255, 255, op.cardAlpha(false))).
		Border(style.BorderRounded(1, demoutil.LightGlassBorder, 12)).
		BoxShadow(demoutil.LightGlassCardShadow)
	darkGlass := style.S().
		Background(style.RGBA(20, 27, 42, op.cardAlpha(true))).
		Border(style.BorderRounded(1, demoutil.DarkGlassBorder, 12)).
		BoxShadow(demoutil.DarkGlassCardShadow)

	return cardStyle.Surface.
		Media(glassQ, glass).
		Media(darkGlassQ, darkGlass).
		Media(reducedQ, style.S().Background(demoutil.SurfaceBg)).
		Media(darkReducedQ, style.S().Background(demoutil.DarkSurfaceBg))
}

func tint(c style.Color, alpha uint8) style.Color {
	return style.RGBA(c.R, c.G, c.B, alpha)
}

func backdropDisplayLabel(b gfx.Backdrop) string {
	switch b {
	case gfx.BackdropWindow:
		return "Backdrop: Window"
	case gfx.BackdropSidebar:
		return "Backdrop: Sidebar"
	case gfx.BackdropPanel:
		return "Backdrop: Panel"
	default:
		return "Backdrop: Opaque"
	}
}
