package wasm

import (
	"image/color"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/style"
)

// Surface stores a terminal grid or an absolute-coordinate view of one.
type Surface struct {
	grid   *backend.Buffer
	bounds geom.CellRect
}

var _ backend.Surface = (*Surface)(nil)

// NewSurface allocates a blank terminal grid.
func NewSurface(size geom.CellSize) *Surface {
	s := new(Surface)
	s.Resize(size)
	return s
}

// Resize replaces this surface with a blank, independently sized grid.
func (s *Surface) Resize(size geom.CellSize) {
	s.grid = backend.NewBuffer(max(0, size.Width), max(0, size.Height))
	s.bounds = s.grid.Bounds()
}

// Size returns the dimensions of the visible region.
func (s *Surface) Size() geom.CellSize {
	return s.bounds.Size
}

// Clip restricts reads and writes without translating coordinates.
func (s *Surface) Clip(rect geom.CellRect) *Surface {
	return &Surface{grid: s.grid, bounds: s.bounds.Intersect(rect)}
}

// Set writes a cell using the backend.Surface convention.
func (s *Surface) Set(x, y int, cell backend.Cell) {
	s.SetCell(x, y, cell)
}

// SetCell writes within the clip, truncating wide cells at its right edge.
func (s *Surface) SetCell(x, y int, cell backend.Cell) {
	if !s.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		return
	}

	cell.Width = min(cell.Width, s.bounds.Origin.X+s.bounds.Size.Width-x)
	s.grid.Set(x, y, cell)
	for i := 1; i < cell.Width; i++ {
		s.grid.Set(x+i, y, backend.Cell{})
	}
}

// CellAt reads a cell using the backend.Surface convention.
func (s *Surface) CellAt(x, y int) backend.Cell {
	return s.At(x, y)
}

// At returns a zero cell for points outside this surface.
func (s *Surface) At(x, y int) backend.Cell {
	if !s.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		return backend.Cell{}
	}

	return s.grid.CellAt(x, y)
}

// Clear resets only the cells visible through this surface.
func (s *Surface) Clear() {
	for row := range s.bounds.Size.Height {
		y := s.bounds.Origin.Y + row
		start := y*s.grid.Width + s.bounds.Origin.X
		clear(s.grid.Cells[start : start+s.bounds.Size.Width])
	}
}

// Diff visits changed glyph origins in row order. A nil previous frame forces
// a full repaint. Damage points invalidate their entire containing glyph.
func (s *Surface) Diff(previous *Surface, damage []geom.CellPoint, visit func(int, int, backend.Cell)) {
	if s.bounds.Size.Width <= 0 || s.bounds.Size.Height <= 0 {
		return
	}

	left := s.bounds.Origin.X
	right := left + s.bounds.Size.Width
	full := previous == nil || previous.bounds != s.bounds
	hasDamage := len(damage) > 0
	currWidth := s.grid.Width
	currCells := s.grid.Cells

	var prevWidth int
	var prevCells []backend.Cell
	if !full {
		prevWidth = previous.grid.Width
		prevCells = previous.grid.Cells
	}

	for row := range s.bounds.Size.Height {
		y := s.bounds.Origin.Y + row
		currRow := currCells[y*currWidth : y*currWidth+right]

		rowHasDamage := false
		if hasDamage {
			for _, point := range damage {
				if point.Y == y {
					rowHasDamage = true
					break
				}
			}
		}

		if full {
			for x := left; x < right; {
				cell := currRow[x]
				end := min(right, x+max(1, cell.Width))
				visit(x, y, cell)
				x = end
			}
			continue
		}

		prevRow := prevCells[y*prevWidth : y*prevWidth+right]
		previousEnd := left
		for x := left; x < right; {
			cell := currRow[x]
			end := min(right, x+max(1, cell.Width))

			changed := x < previousEnd || !sameCell(cell, prevRow[x])
			for previousEnd < end {
				previousEnd += max(1, prevRow[previousEnd].Width)
			}

			if !changed && rowHasDamage {
				for _, point := range damage {
					if point.Y == y && point.X >= x && point.X < end {
						changed = true
						break
					}
				}
			}

			if changed {
				visit(x, y, cell)
			}
			x = end
		}
	}
}

func sameCell(a, b backend.Cell) bool {
	return a.Content == b.Content &&
		a.Style == b.Style &&
		a.Width == b.Width &&
		sameColor(a.Fg, b.Fg) &&
		sameColor(a.Bg, b.Bg)
}

type colorSlot uint8

const (
	colorExplicit colorSlot = iota
	colorDefaultFG
	colorDefaultBG
)

type resolvedColor struct {
	color color.Color
	slot  colorSlot
}

func resolveCellColor(c color.Color, fallback colorSlot) resolvedColor {
	if c == nil || style.IsTerminalDefault(c) {
		return resolvedColor{slot: fallback}
	}
	return resolvedColor{color: c, slot: colorExplicit}
}

func effectiveCellColors(c backend.Cell) (fg, bg resolvedColor) {
	if c.Style&backend.CellReverse != 0 {
		return resolveCellColor(c.Bg, colorDefaultBG), resolveCellColor(c.Fg, colorDefaultFG)
	}
	return resolveCellColor(c.Fg, colorDefaultFG), resolveCellColor(c.Bg, colorDefaultBG)
}

func sameResolvedColor(a, b resolvedColor) bool {
	if a.slot != b.slot {
		return false
	}
	if a.slot != colorExplicit {
		return true
	}
	return sameColor(a.color, b.color)
}

const fgStyleMask = backend.CellBold |
	backend.CellItalic |
	backend.CellFaint |
	backend.CellUnderline |
	backend.CellStrikethrough

const fgDecoMask = backend.CellUnderline | backend.CellStrikethrough

type bgRun struct {
	x, y, span int
	bg         resolvedColor
}

type fgKind uint8

const (
	fgPlainText fgKind = iota
	fgGlyph
	fgBorder
	fgDecoration
)

type fgRun struct {
	kind      fgKind
	x, y      int
	span      int
	textStart int
	textEnd   int
	rawText   string
	glyph     border
	fg        resolvedColor
	style     backend.CellStyle
}

// rowBatcher groups contiguous dirty cells on the same row into background
// fill runs and foreground text/decoration runs using reusable scratch slices.
type rowBatcher struct {
	bgRuns  []bgRun
	fgRuns  []fgRun
	textBuf []byte
}

func (b *rowBatcher) diffRows(
	frame, previous *Surface,
	damage []geom.CellPoint,
	visitRow func(bg []bgRun, fg []fgRun, textBuf []byte),
) {
	if frame.bounds.Size.Width <= 0 || frame.bounds.Size.Height <= 0 {
		return
	}

	left := frame.bounds.Origin.X
	right := left + frame.bounds.Size.Width
	full := previous == nil || previous.bounds != frame.bounds
	hasDamage := len(damage) > 0
	currWidth := frame.grid.Width
	currCells := frame.grid.Cells

	var prevWidth int
	var prevCells []backend.Cell
	if !full {
		prevWidth = previous.grid.Width
		prevCells = previous.grid.Cells
	}

	for row := range frame.bounds.Size.Height {
		y := frame.bounds.Origin.Y + row
		currRow := currCells[y*currWidth : y*currWidth+right]

		rowHasDamage := false
		if hasDamage {
			for _, point := range damage {
				if point.Y == y {
					rowHasDamage = true
					break
				}
			}
		}

		var prevRow []backend.Cell
		if !full {
			prevRow = prevCells[y*prevWidth : y*prevWidth+right]
		}

		b.bgRuns = b.bgRuns[:0]
		b.fgRuns = b.fgRuns[:0]
		b.textBuf = b.textBuf[:0]

		var (
			hasOpenText   bool
			openTextIdx   int
			pendingSpaces int
			hasOpenDeco   bool
			openDecoIdx   int
		)

		closeOpen := func() {
			hasOpenText = false
			pendingSpaces = 0
			hasOpenDeco = false
		}

		previousEnd := left
		for x := left; x < right; {
			cell := currRow[x]
			end := min(right, x+max(1, cell.Width))
			span := end - x

			changed := full
			if !full {
				changed = x < previousEnd || !sameCell(cell, prevRow[x])
				for previousEnd < end {
					previousEnd += max(1, prevRow[previousEnd].Width)
				}
				if !changed && rowHasDamage {
					for _, point := range damage {
						if point.Y == y && point.X >= x && point.X < end {
							changed = true
							break
						}
					}
				}
			}

			if !changed {
				closeOpen()
				x = end
				continue
			}

			fg, bg := effectiveCellColors(cell)

			// Merge contiguous dirty cells with identical effective background.
			if n := len(b.bgRuns); n > 0 {
				last := &b.bgRuns[n-1]
				if last.x+last.span == x && sameResolvedColor(last.bg, bg) {
					last.span += span
				} else {
					b.bgRuns = append(b.bgRuns, bgRun{x: x, y: y, span: span, bg: bg})
				}
			} else {
				b.bgRuns = append(b.bgRuns, bgRun{x: x, y: y, span: span, bg: bg})
			}

			if cell.Style&backend.CellConceal != 0 {
				closeOpen()
				x = end
				continue
			}

			textStyle := cell.Style & fgStyleMask
			hasDeco := textStyle&fgDecoMask != 0

			// Empty cell or single space.
			if cell.Content == "" || cell.Content == " " {
				if hasOpenText && span == 1 && !hasDeco {
					open := &b.fgRuns[openTextIdx]
					if open.x+open.span+pendingSpaces == x &&
						open.style == textStyle &&
						sameResolvedColor(open.fg, fg) {
						pendingSpaces++
						x = end
						continue
					}
				}

				if hasDeco {
					hasOpenText = false
					pendingSpaces = 0
					if hasOpenDeco {
						open := &b.fgRuns[openDecoIdx]
						if open.x+open.span == x &&
							open.style == textStyle &&
							sameResolvedColor(open.fg, fg) {
							open.span += span
							x = end
							continue
						}
					}
					openDecoIdx = len(b.fgRuns)
					b.fgRuns = append(b.fgRuns, fgRun{
						kind:  fgDecoration,
						x:     x,
						y:     y,
						span:  span,
						fg:    fg,
						style: textStyle,
					})
					hasOpenDeco = true
					x = end
					continue
				}

				closeOpen()
				x = end
				continue
			}

			// Single-byte printable ASCII (cell width 1): batch into one fillText run.
			if span == 1 && len(cell.Content) == 1 && cell.Content[0] > ' ' && cell.Content[0] <= '~' {
				hasOpenDeco = false
				if hasOpenText {
					open := &b.fgRuns[openTextIdx]
					if open.x+open.span+pendingSpaces == x &&
						open.style == textStyle &&
						sameResolvedColor(open.fg, fg) {
						for range pendingSpaces {
							b.textBuf = append(b.textBuf, ' ')
						}
						b.textBuf = append(b.textBuf, cell.Content[0])
						open.span += pendingSpaces + 1
						open.textEnd = len(b.textBuf)
						pendingSpaces = 0
						x = end
						continue
					}
				}

				pendingSpaces = 0
				start := len(b.textBuf)
				b.textBuf = append(b.textBuf, cell.Content[0])
				openTextIdx = len(b.fgRuns)
				b.fgRuns = append(b.fgRuns, fgRun{
					kind:      fgPlainText,
					x:         x,
					y:         y,
					span:      1,
					textStart: start,
					textEnd:   len(b.textBuf),
					fg:        fg,
					style:     textStyle,
				})
				hasOpenText = true
				x = end
				continue
			}

			closeOpen()

			// Box-drawing rune: vector border rendering.
			glyph, n := utf8.DecodeRuneInString(cell.Content)
			if shape, ok := boxDrawingSegments(glyph); ok && n == len(cell.Content) {
				b.fgRuns = append(b.fgRuns, fgRun{
					kind:  fgBorder,
					x:     x,
					y:     y,
					span:  span,
					glyph: shape,
					fg:    fg,
					style: textStyle,
				})
				x = end
				continue
			}

			// Non-ASCII, multi-rune, or wide glyph: render individually with exact cell clip.
			b.fgRuns = append(b.fgRuns, fgRun{
				kind:    fgGlyph,
				x:       x,
				y:       y,
				span:    span,
				rawText: cell.Content,
				fg:      fg,
				style:   textStyle,
			})
			x = end
		}

		if len(b.bgRuns) > 0 {
			visitRow(b.bgRuns, b.fgRuns, b.textBuf)
		}
	}
}
