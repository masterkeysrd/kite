package chrome

import (
	"image"
	"sync"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

// captionIcons holds the alpha-mask glyph templates of one caption button
// look. Templates are tinted with the ink of the control that shows them.
type captionIcons struct {
	minimize *image.NRGBA
	maximize *image.NRGBA
	restore  *image.NRGBA
	close    *image.NRGBA
	// size is the logical size of a glyph in points.
	size int
}

func (c captionIcons) of(kind ControlKind) *image.NRGBA {
	switch kind {
	case ControlMinimize:
		return c.minimize
	case ControlRestore:
		return c.restore
	case ControlClose:
		return c.close
	}
	return c.maximize
}

var (
	captionIconsOnce sync.Once
	captionIconsSet  map[platform.TitleBarChrome]captionIcons
)

func seg(ax, ay, bx, by float64) shell.StrokeSeg {
	return shell.StrokeSeg{AX: ax, AY: ay, BX: bx, BY: by}
}

// iconsFor returns the glyphs of a caption look. Looks without glyphs of their
// own use the GNOME ones.
func iconsFor(chrome platform.TitleBarChrome) captionIcons {
	captionIconsOnce.Do(buildCaptionIcons)
	if icons, ok := captionIconsSet[chrome]; ok {
		return icons
	}
	return captionIconsSet[platform.TitleBarChromeGNOME]
}

func buildCaptionIcons() {
	captionIconsSet = map[platform.TitleBarChrome]captionIcons{
		// Windows 11 Fluent: 20x20 at 2x is 10x10 points with a 1pt stroke.
		platform.TitleBarChromeWindows: {
			minimize: shell.RasterizeStroke(20, 1.0,
				seg(2, 10, 18, 10),
			),
			maximize: shell.RasterizeStroke(20, 1.0,
				seg(2, 2, 18, 2), seg(18, 2, 18, 18), seg(18, 18, 2, 18), seg(2, 18, 2, 2),
			),
			restore: shell.RasterizeStroke(20, 1.0,
				seg(2, 6, 14, 6), seg(14, 6, 14, 18), seg(14, 18, 2, 18), seg(2, 18, 2, 6),
				seg(6, 2, 18, 2), seg(18, 2, 18, 14),
			),
			close: shell.RasterizeStroke(20, 1.0,
				seg(2, 2, 18, 18), seg(18, 2, 2, 18),
			),
			size: 10,
		},
		// KDE Breeze: 32x32 at 2x is 16x16 points with chevron glyphs.
		platform.TitleBarChromeKDE: {
			minimize: shell.RasterizeStroke(32, 1.4,
				seg(7, 12, 16, 21), seg(16, 21, 25, 12),
			),
			maximize: shell.RasterizeStroke(32, 1.4,
				seg(7, 20, 16, 11), seg(16, 11, 25, 20),
			),
			restore: shell.RasterizeStroke(32, 1.4,
				seg(16, 7, 25, 16), seg(25, 16, 16, 25), seg(16, 25, 7, 16), seg(7, 16, 16, 7),
			),
			close: shell.RasterizeStroke(32, 1.4,
				seg(8, 8, 24, 24), seg(24, 8, 8, 24),
			),
			size: 16,
		},
		// GNOME Adwaita: 32x32 at 2x is 16x16 points with a 1.5pt stroke.
		platform.TitleBarChromeGNOME: {
			minimize: shell.RasterizeStroke(32, 1.5,
				seg(8, 21, 24, 21),
			),
			maximize: shell.RasterizeStroke(32, 1.5,
				seg(8, 8, 24, 8), seg(24, 8, 24, 24), seg(24, 24, 8, 24), seg(8, 24, 8, 8),
			),
			restore: shell.RasterizeStroke(32, 1.5,
				seg(7, 12, 20, 12), seg(20, 12, 20, 25), seg(20, 25, 7, 25), seg(7, 25, 7, 12),
				seg(12, 7, 25, 7), seg(25, 7, 25, 20),
			),
			close: shell.RasterizeStroke(32, 1.5,
				seg(9, 9, 23, 23), seg(23, 9, 9, 23),
			),
			size: 16,
		},
	}
}
