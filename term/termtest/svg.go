package termtest

import (
	"image/color"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/internal/svg"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/style"
)

const (
	cellWidthPx  = 9
	cellHeightPx = 18
	svgFontSize  = 15
	svgBaseline  = 5
	svgFontStack = "Menlo, Consolas, 'DejaVu Sans Mono', monospace"
)

var (
	svgDefaultFg = svg.RGB(0xe2, 0xe8, 0xf0)
	svgDefaultBg = svg.RGB(0x0f, 0x17, 0x2a)
)

// svgTextStyle is the part of a cell style that changes how text is drawn.
const svgTextStyle = backend.CellBold | backend.CellItalic |
	backend.CellUnderline | backend.CellStrikethrough

type svgCell struct {
	fg, bg  svg.Color
	content string
	style   backend.CellStyle
}

// svgRect is a block of cells that share one background, in cell units.
type svgRect struct {
	x0, y0, x1, y1 int
	fill           svg.Color
}

// svgRun is a horizontal run of cells that share one foreground and style.
type svgRun struct {
	fg    svg.Color
	style backend.CellStyle
	y     int
	xs    []float64
	text  []byte
}

// DumpSVG translates the current FrameBuffer into a standalone SVG image.
// Cell backgrounds become rectangles, merged across equal neighbours, and
// text becomes monospace runs, one glyph per cell column. Box-drawing and
// block-element characters are drawn as vector shapes that fill the whole
// cell, so borders stay continuous whatever font the viewer uses. The output
// is deterministic, so it can be committed and compared across runs. Cells
// that use the terminal default colors are drawn with a fixed light-on-dark
// palette.
func (e *Environment) DumpSVG() string {
	frame := e.Backend.LastFrame()
	if frame.Surface == nil {
		return ""
	}

	fb := frame.Surface
	bounds := fb.Bounds()
	cols, rows := bounds.Size.Width, bounds.Size.Height
	cells := make([]svgCell, cols*rows)
	for y := range rows {
		for x := range cols {
			cells[y*cols+x] = resolveCell(fb.CellAt(x+bounds.Origin.X, y+bounds.Origin.Y))
		}
	}

	w := svg.NewWriter(svg.Options{
		Width:      float64(cols * cellWidthPx),
		Height:     float64(rows * cellHeightPx),
		Standalone: true,
	})
	w.Rect(0, 0, float64(cols*cellWidthPx), float64(rows*cellHeightPx),
		svg.Attrs{Fill: svgDefaultBg, CrispEdges: true})
	for _, r := range backgroundRects(cells, cols, rows) {
		w.Rect(
			float64(r.x0*cellWidthPx), float64(r.y0*cellHeightPx),
			float64((r.x1-r.x0)*cellWidthPx), float64((r.y1-r.y0)*cellHeightPx),
			svg.Attrs{Fill: r.fill, CrispEdges: true},
		)
	}

	var layers glyphLayers
	var runs []*svgRun
	for y := range rows {
		var current *svgRun
		for x := range cols {
			cell := cells[y*cols+x]
			if cell.content == "" || cell.content == " " {
				current = nil
				continue
			}
			if r, size := utf8.DecodeRuneInString(cell.content); size == len(cell.content) &&
				isVectorGlyph(r) {
				drawVectorGlyph(w, layers.layer(cell.fg), r, x*cellWidthPx, y*cellHeightPx)
				current = nil
				continue
			}
			textStyle := cell.style & svgTextStyle
			if current == nil || current.fg != cell.fg || current.style != textStyle {
				current = &svgRun{fg: cell.fg, style: textStyle, y: y}
				runs = append(runs, current)
			}
			current.xs = append(current.xs, float64(x*cellWidthPx))
			current.text = append(current.text, cell.content...)
		}
	}
	layers.write(w)

	w.Group(svg.Attrs{FontFamily: svgFontStack, FontSize: svgFontSize, Preserve: true})
	for _, run := range runs {
		w.TextRun(run.xs, float64(run.y*cellHeightPx+cellHeightPx-svgBaseline), string(run.text),
			svg.Attrs{
				Fill:          run.fg,
				Bold:          run.style&backend.CellBold != 0,
				Italic:        run.style&backend.CellItalic != 0,
				Underline:     run.style&backend.CellUnderline != 0,
				Strikethrough: run.style&backend.CellStrikethrough != 0,
			})
	}
	return w.String()
}

func resolveCell(cell backend.Cell) svgCell {
	fg := svgColor(cell.Fg, svgDefaultFg)
	bg := svgColor(cell.Bg, svgDefaultBg)
	if cell.Style&backend.CellReverse != 0 {
		fg, bg = bg, fg
	}
	return svgCell{fg: fg, bg: bg, content: cell.Content, style: cell.Style}
}

// backgroundRects merges cells with a non-default background into as few
// rectangles as possible: equal neighbours in a row become one run, and runs
// with the same span in consecutive rows become one taller block.
func backgroundRects(cells []svgCell, cols, rows int) []svgRect {
	var rects []svgRect
	var above, current []int
	for y := range rows {
		current = current[:0]
		for x := 0; x < cols; {
			fill := cells[y*cols+x].bg
			end := x + 1
			for end < cols && cells[y*cols+end].bg == fill {
				end++
			}
			if fill != svgDefaultBg {
				current = append(current, placeRun(&rects, above, x, end, y, fill))
			}
			x = end
		}
		above, current = current, above
	}
	return rects
}

// placeRun extends the block above that has the same span and color, or starts
// a new one, and returns its index.
func placeRun(rects *[]svgRect, above []int, x0, x1, y int, fill svg.Color) int {
	for _, i := range above {
		r := &(*rects)[i]
		if r.x0 == x0 && r.x1 == x1 && r.fill == fill && r.y1 == y {
			r.y1 = y + 1
			return i
		}
	}
	*rects = append(*rects, svgRect{x0: x0, y0: y, x1: x1, y1: y + 1, fill: fill})
	return len(*rects) - 1
}

func svgColor(c color.Color, fallback svg.Color) svg.Color {
	if c == nil || style.IsTerminalDefault(c) {
		return fallback
	}
	r, g, b, a := c.RGBA()
	if a == 0 {
		return fallback
	}
	return svg.RGB(uint8(r>>8), uint8(g>>8), uint8(b>>8))
}
