package gfx

import (
	"image"
	"sync"

	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/xdg"
)

// titleBarChromeKind selects the OS-native caption button visual preset drawn
// by [TitleBar] when the platform supplies no native window controls.
type titleBarChromeKind int

const (
	// titleBarChromeGNOME renders Ubuntu Yaru / GNOME Adwaita headerbar
	// buttons: crisp circular 24x24 targets with subtle resting pills.
	titleBarChromeGNOME titleBarChromeKind = iota
	// titleBarChromeKDE renders KDE Plasma Breeze circular buttons with
	// chevron minimize/maximize glyphs and the Breeze red close hover.
	titleBarChromeKDE
	// titleBarChromeWindows renders Windows 11 Fluent full-height caption
	// buttons with sharp 1px square glyphs and the #c42b1c close hover.
	titleBarChromeWindows
	// titleBarChromeMacOS leaves caption drawing to the native traffic
	// lights; the app only draws buttons when ShowControls is forced.
	titleBarChromeMacOS
)

// resolveTitleBarChromeKind maps (goos, desktop) to a caption button preset.
// desktop is the XDG_CURRENT_DESKTOP value and is only consulted on Linux.
func resolveTitleBarChromeKind(goos, desktop string) titleBarChromeKind {
	switch goos {
	case "darwin":
		return titleBarChromeMacOS
	case "windows":
		return titleBarChromeWindows
	case "linux":
		if xdg.IsKDE(desktop) {
			return titleBarChromeKDE
		}
		return titleBarChromeGNOME
	default:
		return titleBarChromeGNOME
	}
}

// titleBarCaptionIcons holds the crisp 2x HiDPI SDF vector glyph templates
// for one OS/DE caption button preset. All templates are alpha masks that
// get tinted per button state via [tintTemplateImage].
type titleBarCaptionIcons struct {
	minimize *image.NRGBA
	maximize *image.NRGBA
	restore  *image.NRGBA
	close    *image.NRGBA
	// iconSize is the logical (1x) render size of the icon in px.
	iconSize int
}

var (
	captionVectorOnce sync.Once
	captionIconsWin   titleBarCaptionIcons
	captionIconsKDE   titleBarCaptionIcons
	captionIconsGnome titleBarCaptionIcons
)

func initTitleBarCaptionTemplates() {
	captionVectorOnce.Do(func() {
		// Windows 11 Fluent: 20x20 2x -> 10x10 logical, crisp 1.0px logical stroke (halfStroke = 1.0 in 2x px).
		captionIconsWin = titleBarCaptionIcons{
			minimize: rasterizeStrokeTemplate(20, 1.0,
				strokeSeg{2, 10, 18, 10},
			),
			maximize: rasterizeStrokeTemplate(20, 1.0,
				strokeSeg{2, 2, 18, 2},
				strokeSeg{18, 2, 18, 18},
				strokeSeg{18, 18, 2, 18},
				strokeSeg{2, 18, 2, 2},
			),
			restore: rasterizeStrokeTemplate(20, 1.0,
				strokeSeg{2, 6, 14, 6},
				strokeSeg{14, 6, 14, 18},
				strokeSeg{14, 18, 2, 18},
				strokeSeg{2, 18, 2, 6},
				strokeSeg{6, 2, 18, 2},
				strokeSeg{18, 2, 18, 14},
			),
			close: rasterizeStrokeTemplate(20, 1.0,
				strokeSeg{2, 2, 18, 18},
				strokeSeg{18, 2, 2, 18},
			),
			iconSize: 10,
		}
		// KDE Plasma Breeze: 32x32 2x -> 16x16 logical, matching Plasma's 16px
		// caption glyphs inside its native titlebar buttons. 1.4px logical
		// stroke (halfStroke = 1.4 in 2x px).
		captionIconsKDE = titleBarCaptionIcons{
			minimize: rasterizeStrokeTemplate(32, 1.4,
				strokeSeg{7, 12, 16, 21},
				strokeSeg{16, 21, 25, 12},
			),
			maximize: rasterizeStrokeTemplate(32, 1.4,
				strokeSeg{7, 20, 16, 11},
				strokeSeg{16, 11, 25, 20},
			),
			restore: rasterizeStrokeTemplate(32, 1.4,
				strokeSeg{16, 7, 25, 16},
				strokeSeg{25, 16, 16, 25},
				strokeSeg{16, 25, 7, 16},
				strokeSeg{7, 16, 16, 7},
			),
			close: rasterizeStrokeTemplate(32, 1.4,
				strokeSeg{8, 8, 24, 24},
				strokeSeg{24, 8, 8, 24},
			),
			iconSize: 16,
		}
		// Ubuntu Yaru / GNOME Adwaita: 32x32 2x -> 16x16 logical, matching
		// Adwaita's 16px window-control glyphs inside its 24px circular
		// headerbar buttons. 1.5px logical stroke (halfStroke = 1.5 in 2x px).
		captionIconsGnome = titleBarCaptionIcons{
			minimize: rasterizeStrokeTemplate(32, 1.5,
				strokeSeg{8, 21, 24, 21},
			),
			maximize: rasterizeStrokeTemplate(32, 1.5,
				strokeSeg{8, 8, 24, 8},
				strokeSeg{24, 8, 24, 24},
				strokeSeg{24, 24, 8, 24},
				strokeSeg{8, 24, 8, 8},
			),
			restore: rasterizeStrokeTemplate(32, 1.5,
				strokeSeg{7, 12, 20, 12},
				strokeSeg{20, 12, 20, 25},
				strokeSeg{20, 25, 7, 25},
				strokeSeg{7, 25, 7, 12},
				strokeSeg{12, 7, 25, 7},
				strokeSeg{25, 7, 25, 20},
			),
			close: rasterizeStrokeTemplate(32, 1.5,
				strokeSeg{9, 9, 23, 23},
				strokeSeg{23, 9, 9, 23},
			),
			iconSize: 16,
		}
	})
}

// titleBarCaptionPreset describes the full caption button visual for one
// OS/DE: button chrome geometry, resting/hover fills, and icon set.
type titleBarCaptionPreset struct {
	icons titleBarCaptionIcons
	// width is the logical button width in px.
	width float32
	// height is the logical button height in px; <= 0 means full titlebar height.
	height float32
	// radius is the circular/rounded corner radius in px.
	radius float32
	// gap is the spacing between adjacent caption buttons in px.
	gap float32
	// restFill is the resting circular pill fill (transparent for Windows).
	restFill style.Color
	// hoverFill is the hover background.
	hoverFill style.Color
	// closeHoverFill is the close button hover background.
	closeHoverFill style.Color
	// flushRight zeroes the titlebar's right padding so Windows caption
	// buttons sit flush against the top-right window corner.
	flushRight bool
}

func titleBarCaptionPresetFor(kind titleBarChromeKind, dark bool, height float32) titleBarCaptionPreset {
	initTitleBarCaptionTemplates()
	switch kind {
	case titleBarChromeWindows:
		return titleBarCaptionPreset{
			icons:          captionIconsWin,
			width:          46,
			height:         height,
			radius:         0,
			gap:            0,
			restFill:       style.Transparent,
			hoverFill:      titleBarHoverFill(dark, 14, 20),
			closeHoverFill: style.Hex("#c42b1c"),
			flushRight:     true,
		}
	case titleBarChromeKDE:
		return titleBarCaptionPreset{
			icons:          captionIconsKDE,
			width:          24,
			height:         24,
			radius:         12,
			gap:            6,
			restFill:       style.Transparent,
			hoverFill:      titleBarHoverFill(dark, 18, 24),
			closeHoverFill: style.Hex("#da4453"),
		}
	default:
		// Ubuntu Yaru / GNOME Adwaita: subtle resting circular pill that
		// brightens on hover.
		return titleBarCaptionPreset{
			icons:          captionIconsGnome,
			width:          24,
			height:         24,
			radius:         12,
			gap:            8,
			restFill:       titleBarRestPillFill(dark),
			hoverFill:      titleBarHoverFill(dark, 26, 32),
			closeHoverFill: style.Hex("#c42b1c"),
		}
	}
}

func titleBarHoverFill(dark bool, lightA, darkA uint8) style.Color {
	if dark {
		return style.RGBA(255, 255, 255, darkA)
	}
	return style.RGBA(0, 0, 0, lightA)
}

func titleBarRestPillFill(dark bool) style.Color {
	if dark {
		return style.RGBA(255, 255, 255, 18)
	}
	return style.RGBA(0, 0, 0, 14)
}

// titleBarInk is the resting caption icon ink for the given scheme.
func titleBarInk(dark bool) style.Color {
	if dark {
		return style.Hex("#f5f5f7")
	}
	return style.Hex("#1d1d1f")
}