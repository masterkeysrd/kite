package layout

import (
	"math"

	"github.com/masterkeysrd/kite/geom"
	"github.com/masterkeysrd/kite/style"
)

// Unit measures layout quanta, distinct from public terminal-cell coordinates.
type Unit int32

// Point, Size, Rect, and Edges specialize geom's shared geometry for Unit.
// Aliasing RectOf[Unit] makes mixing quanta and cells a compile-time error
// while reusing Contains, Intersect, Overlaps, Inset, and Translate. DOM and
// event callers use geom's plain aliases without specifying a type argument.
type (
	Point = geom.PointOf[Unit]
	Size  = geom.SizeOf[Unit]
	Rect  = geom.RectOf[Unit]
	Edges = geom.EdgesOf[Unit]
)

// Pt constructs a position in layout quanta.
func Pt(x, y Unit) Point { return Point{X: x, Y: y} }

// Sz constructs an extent in layout quanta.
func Sz(w, h Unit) Size { return Size{Width: w, Height: h} }

// gapExtent caps the combined gap at the largest representable layout extent.
func gapExtent(gap Unit, count int) Unit {
	return Unit(min(int64(math.MaxInt32), int64(gap)*int64(count)))
}

// edges converts resolved style insets to layout quanta.
func edges(e style.EdgeValues[int]) Edges {
	return Edges{
		Top:    Unit(e.Top),
		Right:  Unit(e.Right),
		Bottom: Unit(e.Bottom),
		Left:   Unit(e.Left),
	}
}

// Constraints defines the minimum and maximum dimensions allowed for a box.
type Constraints struct {
	Min, Max Size
}

// MeasureResult is the output of a node's Measure method.
type MeasureResult struct {
	Size Size
}

// InfiniteRect spans from -InfiniteBlockSize to InfiniteBlockSize on each axis.
func InfiniteRect() Rect {
	const inf = InfiniteBlockSize
	return Rect{
		Origin: Pt(-inf, -inf),
		Size:   Sz(2*inf, 2*inf),
	}
}

// percent truncates a percentage of u to whole quanta.
func (u Unit) percent(value float32) Unit {
	return Unit(float64(u) * float64(value) / 100)
}

// roundedPercent rounds a nonnegative percentage extent to the nearest quantum.
func (u Unit) roundedPercent(value float32) Unit {
	return Unit(float64(u)*float64(value)/100 + 0.5)
}
