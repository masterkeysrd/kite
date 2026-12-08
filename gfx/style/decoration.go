package style

// Edges holds a value for each side of a box.
type Edges struct {
	// Top, Right, Bottom, and Left are pixel values in clockwise order from the top.
	Top, Right, Bottom, Left float32
}

// EdgesAll sets all four sides to the same pixel value.
func EdgesAll(v float32) Edges {
	return Edges{v, v, v, v}
}

// EdgesXY sets the left and right sides to x and the top and bottom sides to y.
func EdgesXY(x, y float32) Edges {
	return Edges{y, x, y, x}
}

// EdgesTRBL sets the top, right, bottom, and left sides in that order.
func EdgesTRBL(t, r, b, l float32) Edges {
	return Edges{t, r, b, l}
}

func parseEdges(values ...float32) Edges {
	switch len(values) {
	case 0:
		return Edges{}
	case 1:
		v := values[0]
		return Edges{Top: v, Right: v, Bottom: v, Left: v}
	case 2:
		v, h := values[0], values[1]
		return Edges{Top: v, Right: h, Bottom: v, Left: h}
	case 3:
		t, h, b := values[0], values[1], values[2]
		return Edges{Top: t, Right: h, Bottom: b, Left: h}
	default:
		return Edges{Top: values[0], Right: values[1], Bottom: values[2], Left: values[3]}
	}
}

// Gap separates adjacent layout tracks or items.
type Gap struct {
	// Row and Column are the spacings in pixels between adjacent rows and columns, respectively.
	Row, Column float32
}

func parseGap(values ...float32) Gap {
	switch len(values) {
	case 0:
		return Gap{}
	case 1:
		v := values[0]
		return Gap{Row: v, Column: v}
	default:
		return Gap{Row: values[0], Column: values[1]}
	}
}

// CornerRadii describes the rounding of a box's corners.
type CornerRadii struct {
	// TopLeft, TopRight, BottomRight, and BottomLeft are pixel radii in clockwise order.
	TopLeft, TopRight, BottomRight, BottomLeft float32
}

// RadiiAll sets all four corners to the same pixel radius.
func RadiiAll(r float32) CornerRadii {
	return CornerRadii{r, r, r, r}
}

// Border describes the stroke and corner shape of a box.
type Border struct {
	Widths Edges       // Stroke thickness on each side, in pixels.
	Color  Color       // Stroke color shared by all sides.
	Radius CornerRadii // Corner rounding, in pixels.
}

// BorderAll returns a square-cornered border of uniform width and color.
func BorderAll(widthPx float32, c Color) Border {
	return Border{Widths: EdgesAll(widthPx), Color: c}
}

// BorderRounded returns a uniform border with the same radius at each corner.
func BorderRounded(widthPx float32, c Color, radiusPx float32) Border {
	return Border{
		Widths: EdgesAll(widthPx),
		Color:  c,
		Radius: RadiiAll(radiusPx),
	}
}

// BoxShadow describes a shadow cast by a box. Its geometry is in pixels.
type BoxShadow struct {
	// OffsetX and OffsetY shift the shadow right and down, respectively, when positive.
	// Blur softens the edges; Spread expands the shadow when positive or shrinks it when negative.
	OffsetX, OffsetY, Blur, Spread float32
	Color                          Color // Shadow color.
}

// Outline describes a ring drawn outside a box's border edge. It follows the
// box's corner radii and never takes part in layout, so adding or removing one
// (a focus ring, for example) cannot move the box, its content, or its
// neighbors. Prefer an outline over a wider border for any state change.
type Outline struct {
	// Width is the ring's thickness in pixels. Zero or less draws nothing.
	Width float32
	// Offset is the gap in pixels between the border edge and the ring.
	Offset float32
	// Color is the ring's stroke color.
	Color Color
}

// Transform describes a paint-time geometric offset applied without affecting
// layout. Percentage values resolve against the element's own border box width
// (TranslateX) and height (TranslateY), matching CSS transform: translate().
type Transform struct {
	TranslateX Dimension
	TranslateY Dimension
}

// TransformNone is the identity (zero) paint-time transform.
var TransformNone = Transform{}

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

// IsZero reports whether both translation axes are unset or zero.
func (t Transform) IsZero() bool {
	return (t.TranslateX.kind == KindAuto || t.TranslateX.value == 0) &&
		(t.TranslateY.kind == KindAuto || t.TranslateY.value == 0)
}
