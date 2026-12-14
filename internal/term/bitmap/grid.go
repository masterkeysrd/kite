package bitmap

import (
	"image/color"

	"github.com/masterkeysrd/kite/core/geom"
)

// Grid stores cells in row-major order.
type Grid struct {
	// Size is the physical extent in terminal cells.
	Size geom.CellSize
	// Scale gives the number of drawing units per cell.
	Scale geom.CellSize
	// Cells contains the packed bitmap.
	Cells []Cell
}

// Cell stores one glyph and its straight-alpha colors.
type Cell struct {
	// Glyph is empty for untouched cells.
	Glyph string
	// Ink is the foreground color.
	Ink color.NRGBA
	// Paper is the background color.
	Paper color.NRGBA
	// Mask tracks occupied subcells.
	Mask byte
}
