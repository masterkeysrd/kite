package geom

// Scalar is a coordinate type supported by the shared geometry operations.
type Scalar interface{ ~int | ~int32 | ~float32 }

// PointOf is a 2D point in units of T.
type PointOf[T Scalar] struct{ X, Y T }

// SizeOf is a width and height in the same units.
type SizeOf[T Scalar] struct{ Width, Height T }

// RectOf is an axis-aligned rectangle in units of T.
type RectOf[T Scalar] struct {
	Origin PointOf[T]
	Size   SizeOf[T]
}

// EdgesOf holds the inset on each side of a rectangle.
type EdgesOf[T Scalar] struct{ Top, Right, Bottom, Left T }

// Point, Size, Rect, and Edges express logical geometry.
type (
	Point     = PointOf[float32]
	Size      = SizeOf[float32]
	Rect      = RectOf[float32]
	Edges     = EdgesOf[float32]
	CellPoint = PointOf[int]
	CellRect  = RectOf[int]
	CellSize  = SizeOf[int]
	CellEdges = EdgesOf[int]
)

// Contains includes the left and top edges but excludes the right and bottom.
func (r RectOf[T]) Contains(p PointOf[T]) bool {
	return p.X >= r.Origin.X && p.X < r.Origin.X+r.Size.Width &&
		p.Y >= r.Origin.Y && p.Y < r.Origin.Y+r.Size.Height
}

// Inset shrinks r by e, clamping exhausted dimensions to zero.
func (r RectOf[T]) Inset(e EdgesOf[T]) RectOf[T] {
	r.Origin.X += e.Left
	r.Origin.Y += e.Top
	r.Size.Width = max(0, r.Size.Width-e.Left-e.Right)
	r.Size.Height = max(0, r.Size.Height-e.Top-e.Bottom)
	return r
}

// Intersect returns the area shared by both rectangles, or the zero rectangle.
func (r RectOf[T]) Intersect(other RectOf[T]) RectOf[T] {
	x1 := max(r.Origin.X, other.Origin.X)
	y1 := max(r.Origin.Y, other.Origin.Y)
	x2 := min(r.Origin.X+r.Size.Width, other.Origin.X+other.Size.Width)
	y2 := min(r.Origin.Y+r.Size.Height, other.Origin.Y+other.Size.Height)
	if x2 <= x1 || y2 <= y1 {
		return RectOf[T]{}
	}
	return RectOf[T]{
		Origin: PointOf[T]{x1, y1},
		Size:   SizeOf[T]{x2 - x1, y2 - y1},
	}
}

// Overlaps reports whether the rectangles share a non-empty area.
func (r RectOf[T]) Overlaps(other RectOf[T]) bool {
	return r.Intersect(other).Size.Width > 0
}

// Translate shifts r by offset without changing its size.
func (r RectOf[T]) Translate(offset PointOf[T]) RectOf[T] {
	r.Origin.X += offset.X
	r.Origin.Y += offset.Y
	return r
}

type Placement int

const (
	PlacementTop Placement = iota
	PlacementBottom
	PlacementLeft
	PlacementRight
)

func PointAs[T, U Scalar](p PointOf[U]) PointOf[T] {
	return PointOf[T]{T(p.X), T(p.Y)}
}

func SizeAs[T, U Scalar](s SizeOf[U]) SizeOf[T] {
	return SizeOf[T]{T(s.Width), T(s.Height)}
}

func RectAs[T, U Scalar](r RectOf[U]) RectOf[T] {
	return RectOf[T]{PointAs[T](r.Origin), SizeAs[T](r.Size)}
}
