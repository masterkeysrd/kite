package style

import (
	"fmt"
	"math"
)

// Transform describes a paint-time geometric offset applied without affecting
// layout. TranslateX and TranslateY accept [Cells] or [Percent] dimensions;
// percentages resolve against the element's own border-box width and height,
// matching CSS transform: translate().
type Transform struct {
	TranslateX Dimension `json:"translateX"`
	TranslateY Dimension `json:"translateY"`
}

// TransformNone is the identity (zero) paint-time transform.
var TransformNone = Transform{}

var _ fmt.Stringer = Transform{}

// Translate returns a Transform that shifts an element by (x, y) at paint time.
func Translate(x, y Dimension) Transform {
	return Transform{TranslateX: x, TranslateY: y}
}

// TranslateX returns a Transform that shifts an element horizontally at paint time.
func TranslateX(x Dimension) Transform {
	return Transform{TranslateX: x}
}

// TranslateY returns a Transform that shifts an element vertically at paint time.
func TranslateY(y Dimension) Transform {
	return Transform{TranslateY: y}
}

// IsZero reports whether the transform produces no displacement.
func (t Transform) IsZero() bool {
	return isZeroTranslateDim(t.TranslateX) && isZeroTranslateDim(t.TranslateY)
}

func isZeroTranslateDim(d Dimension) bool {
	switch d.kind {
	case KindCells:
		return d.CellsValue() == 0
	case KindPercent:
		return d.PercentValue() == 0
	default:
		return true
	}
}

// ResolveTransformAxis resolves a paint-time translation dimension against an element's
// border-box extent along that axis, rounding percentage offsets to the nearest
// integer cell.
func ResolveTransformAxis(d Dimension, extent int) int {
	switch d.kind {
	case KindCells:
		return d.CellsValue()
	case KindPercent:
		return int(math.Round(float64(extent) * float64(d.PercentValue()) / 100))
	default:
		return 0
	}
}

// Resolve resolves both translation axes against an element's border-box size
// in terminal cells.
func (t Transform) Resolve(width, height int) (dx, dy int) {
	if t.IsZero() {
		return 0, 0
	}
	return ResolveTransformAxis(t.TranslateX, width), ResolveTransformAxis(t.TranslateY, height)
}

// String returns a CSS-like summary of the transform.
func (t Transform) String() string {
	if t.IsZero() {
		return "none"
	}
	return fmt.Sprintf("translate(%s, %s)", formatTranslateDim(t.TranslateX), formatTranslateDim(t.TranslateY))
}

func formatTranslateDim(d Dimension) string {
	switch d.kind {
	case KindCells:
		return fmt.Sprintf("%d", d.CellsValue())
	case KindPercent:
		return fmt.Sprintf("%g%%", d.PercentValue())
	default:
		return "0"
	}
}
