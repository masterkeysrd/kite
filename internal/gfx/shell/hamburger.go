package shell

import (
	"image"

	"github.com/masterkeysrd/kite/gfx/style"
)

// StrokeSeg is one line segment of a stroked icon template, in template
// pixels.
type StrokeSeg struct {
	AX, AY, BX, BY float64
}

// RasterizeStroke renders segs as a size by size alpha mask with rounded caps
// and the given half stroke width.
func RasterizeStroke(size int, halfStroke float64, segs ...StrokeSeg) *image.NRGBA {
	conv := make([]strokeSeg, len(segs))
	for i, s := range segs {
		conv[i] = strokeSeg{s.AX, s.AY, s.BX, s.BY}
	}
	return rasterizeStrokeTemplate(size, halfStroke, conv...)
}

// TintHamburger returns the three-line menu template tinted with ink.
func TintHamburger(ink style.Color) image.Image {
	initMenuVectorTemplates()
	return TintTemplate(menuHamburgerTmpl, ink)
}
