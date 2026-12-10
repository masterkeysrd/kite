package termtest

import (
	"strings"

	"github.com/masterkeysrd/kite/internal/svg"
)

const (
	boxFirst   = 0x2500
	blockFirst = 0x2580
	blockLast  = 0x259F

	boxDiagonalUp   = 0x2571
	boxDiagonalDown = 0x2572
	boxDiagonalBoth = 0x2573
	boxArcDownRight = 0x256D
	boxArcDownLeft  = 0x256E
	boxArcUpLeft    = 0x256F
	boxArcUpRight   = 0x2570
	boxArcRadius    = 4

	blockUpperHalf   = 0x2580
	blockLowerFirst  = 0x2581
	blockFull        = 0x2588
	blockLeftFirst   = 0x2589
	blockLeftLast    = 0x258F
	blockRightHalf   = 0x2590
	blockShadeLight  = 0x2591
	blockShadeMedium = 0x2592
	blockShadeDark   = 0x2593
	blockUpperEighth = 0x2594
	blockRightEighth = 0x2595
	blockQuadFirst   = 0x2596

	shadeLight  = 0.25
	shadeMedium = 0.5
	shadeDark   = 0.75
	eighths     = 8
	lineWidth   = 1
)

// Arm weights in boxTable.
const (
	armNone = iota
	armLight
	armHeavy
	armDouble
)

// boxTable lists the left, right, up and down arm weight of every character
// from U+2500 to U+257F, four digits each, 16 per row. Dashed lines are drawn solid,
// rounded corners and diagonals are handled separately.
const boxTable = `
	1100 2200 0011 0022 1100 2200 0011 0022 1100 2200 0011 0022 0101 0201 0102 0202
	1001 2001 1002 2002 0110 0210 0120 0220 1010 2010 1020 2020 0111 0211 0121 0112
	0122 0221 0212 0222 1011 2011 1021 1012 1022 2021 2012 2022 1101 2101 1201 2201
	1102 2102 1202 2202 1110 2110 1210 2210 1120 2120 1220 2220 1111 2111 1211 2211
	1121 1112 1122 2121 1221 2112 1212 2221 2212 2122 1222 2222 1100 2200 0011 0022
	3300 0033 0301 0103 0303 3001 1003 3003 0310 0130 0330 3010 1030 3030 0311 0133
	0333 3011 1033 3033 3301 1103 3303 3310 1130 3330 3311 1133 3333 0101 1001 1010
	0110 0000 0000 0000 1000 0010 0100 0001 2000 0020 0200 0002 1200 0012 2100 0021
`

var boxArms = parseBoxTable(boxTable)

func parseBoxTable(table string) [][4]int {
	fields := strings.Fields(table)
	arms := make([][4]int, len(fields))
	for i, f := range fields {
		for k := range arms[i] {
			arms[i][k] = int(f[k] - '0')
		}
	}
	return arms
}

// quadrant bit masks used by U+2596 to U+259F.
const (
	quadUL = 1 << iota
	quadUR
	quadLL
	quadLR
)

var quadrants = [...]int{
	quadLL, quadLR, quadUL,
	quadUL | quadLL | quadLR,
	quadUL | quadLR,
	quadUL | quadUR | quadLL,
	quadUL | quadUR | quadLR,
	quadUR,
	quadUR | quadLL,
	quadUR | quadLL | quadLR,
}

type band struct{ off, size int }

var vertBands = [...][]band{
	armNone:   nil,
	armLight:  {{4, 1}},
	armHeavy:  {{3, 3}},
	armDouble: {{3, 1}, {5, 1}},
}

var horzBands = [...][]band{
	armNone:   nil,
	armLight:  {{9, 1}},
	armHeavy:  {{8, 3}},
	armDouble: {{8, 1}, {10, 1}},
}

func span(bands []band) (lo, hi int) {
	last := bands[len(bands)-1]
	return bands[0].off, last.off + last.size
}

// glyphLayer collects the vector shapes drawn in one foreground color.
type glyphLayer struct {
	fg     svg.Color
	fill   svg.PathData
	stroke svg.PathData

	last    [4]int
	lastAt  int
	hasLast bool
}

// rect adds a filled rectangle, growing the previous one when the new one
// starts exactly where it ends on the same rows.
func (l *glyphLayer) rect(x0, y0, x1, y1 int) {
	if x1 <= x0 || y1 <= y0 {
		return
	}
	if l.hasLast && l.last[1] == y0 && l.last[3] == y1 && l.last[2] == x0 {
		l.fill = l.fill[:l.lastAt]
		x0 = l.last[0]
	}
	l.last = [4]int{x0, y0, x1, y1}
	l.lastAt = len(l.fill)
	l.hasLast = true
	l.fill.MoveTo(float64(x0), float64(y0))
	l.fill.HLine(float64(x1))
	l.fill.VLine(float64(y1))
	l.fill.HLine(float64(x0))
	l.fill.Close()
}

type glyphLayers []*glyphLayer

func (g *glyphLayers) layer(fg svg.Color) *glyphLayer {
	for _, l := range *g {
		if l.fg == fg {
			return l
		}
	}
	l := &glyphLayer{fg: fg}
	*g = append(*g, l)
	return l
}

func (g glyphLayers) write(w *svg.Writer) {
	for _, l := range g {
		if len(l.fill) > 0 {
			w.Path(l.fill, svg.Attrs{Fill: l.fg, CrispEdges: true})
		}
		if len(l.stroke) > 0 {
			w.Path(l.stroke, svg.Attrs{NoFill: true, Stroke: l.fg, StrokeWidth: lineWidth})
		}
	}
}

// isVectorGlyph reports whether r is drawn as vector shapes instead of a font
// glyph.
func isVectorGlyph(r rune) bool {
	return r >= boxFirst && r <= blockLast
}

// drawVectorGlyph draws r in the cell whose top-left corner is (x, y), in
// pixels. Shades are written straight to w; everything else goes to layer.
func drawVectorGlyph(w *svg.Writer, layer *glyphLayer, r rune, x, y int) {
	if r >= blockFirst {
		drawBlock(w, layer, r, x, y)
		return
	}
	switch r {
	case boxDiagonalUp, boxDiagonalDown, boxDiagonalBoth:
		drawDiagonals(layer, r, x, y)
	case boxArcDownRight:
		drawArc(layer, x, y, 1, 1)
	case boxArcDownLeft:
		drawArc(layer, x, y, -1, 1)
	case boxArcUpLeft:
		drawArc(layer, x, y, -1, -1)
	case boxArcUpRight:
		drawArc(layer, x, y, 1, -1)
	default:
		a := boxArms[r-boxFirst]
		drawLines(layer, x, y, a[0], a[1], a[2], a[3])
	}
}

func drawLines(layer *glyphLayer, x, y, l, r, u, d int) {
	vlo, vhi := span(vertBands[max(u, d, armLight)])
	hlo, hhi := span(horzBands[max(l, r, armLight)])
	vertical := vertBands[armDouble]
	horizontal := horzBands[armDouble]

	hl, hr := horzBands[l], horzBands[r]
	if l == r && cornerInner(u, d) < 0 {
		for _, b := range hl {
			layer.rect(x, y+b.off, x+cellWidthPx, y+b.off+b.size)
		}
		hl, hr = nil, nil
	}
	vu, vd := vertBands[u], vertBands[d]
	if u == d && cornerInner(l, r) < 0 {
		for _, b := range vu {
			layer.rect(x+b.off, y, x+b.off+b.size, y+cellHeightPx)
		}
		vu, vd = nil, nil
	}

	for i, b := range hl {
		end := vhi
		if l == armDouble && i == cornerInner(u, d) {
			end = vertical[0].off + vertical[0].size
		}
		layer.rect(x, y+b.off, x+end, y+b.off+b.size)
	}
	for i, b := range hr {
		start := vlo
		if r == armDouble && i == cornerInner(u, d) {
			start = vertical[1].off
		}
		layer.rect(x+start, y+b.off, x+cellWidthPx, y+b.off+b.size)
	}
	for i, b := range vu {
		end := hhi
		if u == armDouble && i == cornerInner(l, r) {
			end = horizontal[0].off + horizontal[0].size
		}
		layer.rect(x+b.off, y, x+b.off+b.size, y+end)
	}
	for i, b := range vd {
		start := hlo
		if d == armDouble && i == cornerInner(l, r) {
			start = horizontal[1].off
		}
		layer.rect(x+b.off, y+start, x+b.off+b.size, y+cellHeightPx)
	}
}

// cornerInner returns which band of a double arm lies inside the corner it
// forms with exactly one perpendicular double arm, or -1 when it is not such a
// corner. before and after are the perpendicular arms on the up or left side
// and on the down or right side.
func cornerInner(before, after int) int {
	switch {
	case before == armDouble && after == armNone:
		return 0
	case after == armDouble && before == armNone:
		return 1
	}
	return -1
}

func drawArc(layer *glyphLayer, x, y, sx, sy int) {
	mx := float64(x) + float64(cellWidthPx)/2
	my := float64(y) + float64(horzBands[armLight][0].off) + lineWidth/2.0
	edgeY := float64(y)
	if sy > 0 {
		edgeY = float64(y + cellHeightPx)
	}
	edgeX := float64(x)
	if sx > 0 {
		edgeX = float64(x + cellWidthPx)
	}
	r := float64(boxArcRadius)
	p := &layer.stroke
	p.MoveTo(mx, edgeY)
	p.VLine(my + float64(sy)*r)
	p.QuadTo(mx, my, mx+float64(sx)*r, my)
	p.HLine(edgeX)
}

func drawDiagonals(layer *glyphLayer, r rune, x, y int) {
	x0, y0 := float64(x), float64(y)
	x1, y1 := float64(x+cellWidthPx), float64(y+cellHeightPx)
	p := &layer.stroke
	if r != boxDiagonalDown {
		p.MoveTo(x0, y1)
		p.LineTo(x1, y0)
	}
	if r != boxDiagonalUp {
		p.MoveTo(x0, y0)
		p.LineTo(x1, y1)
	}
}

func drawBlock(w *svg.Writer, layer *glyphLayer, r rune, x, y int) {
	w2, h := cellWidthPx, cellHeightPx
	switch {
	case r == blockUpperHalf:
		layer.rect(x, y, x+w2, y+h/2)
	case r >= blockLowerFirst && r <= blockFull:
		n := int(r-blockLowerFirst) + 1
		layer.rect(x, y+h-scaled(h, n), x+w2, y+h)
	case r >= blockLeftFirst && r <= blockLeftLast:
		n := eighths - int(r-blockLeftFirst) - 1
		layer.rect(x, y, x+scaled(w2, n), y+h)
	case r == blockRightHalf:
		layer.rect(x+w2-scaled(w2, eighths/2), y, x+w2, y+h)
	case r >= blockShadeLight && r <= blockShadeDark:
		opacity := [...]float64{shadeLight, shadeMedium, shadeDark}[r-blockShadeLight]
		w.Rect(float64(x), float64(y), float64(w2), float64(h), svg.Attrs{
			Fill: layer.fg, FillOpacity: opacity, CrispEdges: true,
		})
	case r == blockUpperEighth:
		layer.rect(x, y, x+w2, y+scaled(h, 1))
	case r == blockRightEighth:
		layer.rect(x+w2-scaled(w2, 1), y, x+w2, y+h)
	case r >= blockQuadFirst:
		drawQuadrants(layer, quadrants[r-blockQuadFirst], x, y)
	}
}

func scaled(size, n int) int {
	return (size*n + eighths/2) / eighths
}

func drawQuadrants(layer *glyphLayer, mask, x, y int) {
	right := cellWidthPx - scaled(cellWidthPx, eighths/2)
	for _, q := range [...]struct {
		bit, x0, y0, x1, y1 int
	}{
		{quadUL, 0, 0, scaled(cellWidthPx, eighths/2), cellHeightPx / 2},
		{quadUR, right, 0, cellWidthPx, cellHeightPx / 2},
		{quadLL, 0, cellHeightPx / 2, scaled(cellWidthPx, eighths/2), cellHeightPx},
		{quadLR, right, cellHeightPx / 2, cellWidthPx, cellHeightPx},
	} {
		if mask&q.bit != 0 {
			layer.rect(x+q.x0, y+q.y0, x+q.x1, y+q.y1)
		}
	}
}
