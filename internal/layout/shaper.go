package layout

// ShapedRun keeps baseline metrics shared by all clusters in the run.
type ShapedRun struct {
	TextShape                   any
	Clusters                    []ShapedCluster
	Ascent, Descent, LineHeight Unit
}

// BreakClass describes the line-break opportunity BEFORE a grapheme cluster.
// Values mirror the simplified UAX.
type BreakClass uint8

const (
	// BreakNone means there is no line-break opportunity before this cluster.
	BreakNone BreakClass = iota

	// BreakSoft is a discretionary break: at word boundaries (between a
	// whitespace cluster and the following non-whitespace cluster) and at
	// U+00AD (SOFT HYPHEN). When a soft-hyphen break is taken, a "-" is
	// rendered at the end of the line.
	BreakSoft

	// BreakMandatory is an unconditional break: LF, CR, CRLF, FF, U+0085
	// (NEL), U+2028 (LINE SEPARATOR), U+2029 (PARAGRAPH SEPARATOR).
	BreakMandatory

	// BreakAnywhere marks every cluster boundary as a break opportunity.
	// Assigned to CJK Unified Ideographs, Hangul, Hiragana, Katakana, and
	// emoji clusters.
	BreakAnywhere
)

// ShapedCluster is an immutable source span with its measured advance.
type ShapedCluster struct {
	Bytes      []byte // Original bytes, retained even when whitespace collapses.
	Advance    Unit
	BreakClass BreakClass // line-break opportunity before this cluster
}

// TextShaper returns immutable clusters in source order, measured in host quanta.
// Each port's shaper inspects node directly for any port-specific typography
// (so layout never knows about font families, weights, or OpenType features).
// Implementations must be comparable (typically a pointer) because the active
// shaper participates in layout cache keys.
type TextShaper interface {
	ShapeRun(text string, node Node) ShapedRun
}

type FragmentTextShaper interface {
	ShapeFragment(clusters []ShapedCluster, node Node) any
}

func (c *Context) shapeFragment(clusters []ShapedCluster, node Node, retained any) any {
	if retained != nil {
		return retained
	}
	if c != nil && node != nil && len(clusters) != 0 {
		if shaper, ok := c.Shaper.(FragmentTextShaper); ok {
			return shaper.ShapeFragment(clusters, node)
		}
	}
	return nil
}

func (c *Context) shaper() TextShaper {
	if c == nil {
		return nil
	}
	return c.Shaper
}

func shapeNode(shaper TextShaper, source string, node Node) ShapedRun {
	if shaper == nil || source == "" {
		return ShapedRun{}
	}
	return shaper.ShapeRun(source, node)
}

func runWidth(clusters []ShapedCluster) Unit {
	var width Unit
	for _, c := range clusters {
		width += c.Advance
	}
	return width
}

// runMetrics distributes extra leading on both sides of the glyph box.
func runMetrics(run ShapedRun) (ascent, height Unit) {
	height = max(run.Ascent+run.Descent, run.LineHeight)
	return run.Ascent + (height-run.Ascent-run.Descent)/2, height
}

type TextHitTester interface {
	PositionForOffset(root *Fragment, byteOffset int) (x, y Unit, ok bool)
	OffsetAtPoint(root *Fragment, point Point) int
}
