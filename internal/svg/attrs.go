package svg

// Color is an opaque sRGB paint. The zero value is unset and writes nothing.
type Color struct {
	R, G, B uint8
	// Set marks the color as present; [RGB] sets it.
	Set bool
}

// RGB returns a set color.
func RGB(r, g, b uint8) Color { return Color{R: r, G: g, B: b, Set: true} }

// Anchor is the horizontal text alignment relative to the text x position.
type Anchor uint8

const (
	// AnchorAuto leaves the attribute out.
	AnchorAuto Anchor = iota
	// AnchorStart aligns the text start to x.
	AnchorStart
	// AnchorMiddle centers the text on x.
	AnchorMiddle
	// AnchorEnd aligns the text end to x.
	AnchorEnd
)

// Transform is a translation followed by an optional scale. The zero value is
// the identity and writes nothing.
type Transform struct {
	X, Y           float64
	ScaleX, ScaleY float64
	// Scaled applies ScaleX and ScaleY; without it the scale is 1.
	Scaled bool
}

// Attrs holds the presentation attributes shared by all elements. Zero values
// are omitted, so the zero Attrs writes no attributes.
type Attrs struct {
	ID   string
	Fill Color
	// NoFill writes fill="none"; it takes precedence over Fill.
	NoFill      bool
	FillOpacity float64
	// EvenOdd selects the even-odd fill rule instead of non-zero.
	EvenOdd     bool
	Stroke      Color
	StrokeWidth float64
	StrokeDash  []float64
	Opacity     float64
	// ClipPath and Filter are ids of elements defined earlier in the document.
	ClipPath  string
	Filter    string
	Transform Transform

	FontFamily    string
	FontSize      float64
	Bold          bool
	Italic        bool
	Underline     bool
	Strikethrough bool
	Anchor        Anchor
	// Preserve keeps runs of spaces in text content.
	Preserve bool

	// CrispEdges turns off anti-aliasing so adjacent shapes leave no seams.
	CrispEdges bool

	Role  string
	Label string
	// Title adds a <title> child, shown as a tooltip by viewers. It is written
	// only by shape and text elements, not by containers.
	Title string
}

// Radii holds per-corner radii for [PathData.RoundRect].
type Radii struct {
	TopLeft, TopRight, BottomRight, BottomLeft float64
}

// PathData builds the d attribute of a path. The zero value is empty and ready
// to use; Reset allows reusing its storage.
type PathData []byte

// Reset empties the path, keeping its storage.
func (p *PathData) Reset() { *p = (*p)[:0] }

// MoveTo starts a new subpath at (x, y).
func (p *PathData) MoveTo(x, y float64) { p.cmd('M', x, y) }

// LineTo draws a straight line to (x, y).
func (p *PathData) LineTo(x, y float64) { p.cmd('L', x, y) }

// HLine draws a horizontal line to x.
func (p *PathData) HLine(x float64) { p.cmd('H', x) }

// VLine draws a vertical line to y.
func (p *PathData) VLine(y float64) { p.cmd('V', y) }

// QuadTo draws a quadratic curve to (x, y) with control point (cx, cy).
func (p *PathData) QuadTo(cx, cy, x, y float64) { p.cmd('Q', cx, cy, x, y) }

// Close closes the current subpath.
func (p *PathData) Close() { p.cmd('Z') }

// RoundRect appends a closed rectangle subpath. Radii are clamped to half the
// shorter side and negative radii count as zero.
func (p *PathData) RoundRect(x, y, w, h float64, r Radii) {
	limit := max(0, min(w, h)/2)
	r = Radii{
		TopLeft:     max(0, min(r.TopLeft, limit)),
		TopRight:    max(0, min(r.TopRight, limit)),
		BottomRight: max(0, min(r.BottomRight, limit)),
		BottomLeft:  max(0, min(r.BottomLeft, limit)),
	}
	right, bottom := x+w, y+h
	if r == (Radii{}) {
		p.MoveTo(x, y)
		p.HLine(right)
		p.VLine(bottom)
		p.HLine(x)
		p.Close()
		return
	}
	p.MoveTo(x+r.TopLeft, y)
	p.HLine(right - r.TopRight)
	p.QuadTo(right, y, right, y+r.TopRight)
	p.VLine(bottom - r.BottomRight)
	p.QuadTo(right, bottom, right-r.BottomRight, bottom)
	p.HLine(x + r.BottomLeft)
	p.QuadTo(x, bottom, x, bottom-r.BottomLeft)
	p.VLine(y + r.TopLeft)
	p.QuadTo(x, y, x+r.TopLeft, y)
	p.Close()
}

func (p *PathData) cmd(letter byte, args ...float64) {
	if len(*p) > 0 {
		*p = append(*p, ' ')
	}
	*p = append(*p, letter)
	for i, v := range args {
		if i > 0 {
			*p = append(*p, ' ')
		}
		*p = AppendNumber(*p, v)
	}
}
