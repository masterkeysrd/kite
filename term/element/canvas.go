package element

import (
	"image/color"
	"math"
	"unicode"

	"github.com/rivo/uniseg"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/term/bitmap"
	"github.com/masterkeysrd/kite/term/style"
)

// CanvasMode selects the resolution of a terminal bitmap.
type CanvasMode uint8

const (
	// CanvasBlock draws one full block or text glyph per cell.
	CanvasBlock CanvasMode = iota
	// CanvasHalfBlock draws two independently colored vertical units per cell.
	CanvasHalfBlock
	// CanvasBraille draws two by four dots sharing the last ink color.
	CanvasBraille
)

// CanvasElement retains a bitmap independently of its styled layout size.
type CanvasElement struct {
	elementBase[CanvasElement]
	ctx CanvasContext
}

var _ Element = (*CanvasElement)(nil)

// Canvas creates a bitmap with dimensions in drawing units.
func Canvas(width, height int, mode CanvasMode) *CanvasElement {
	return NewCanvas(orphanDocument, width, height, mode)
}

// NewCanvas creates a canvas owned by doc.
func NewCanvas(doc dom.Document, width, height int, mode CanvasMode) *CanvasElement {
	c := &CanvasElement{}
	r := &internaldom.Replaced{
		ElementStorage: internaldom.NewElement(doc, "canvas", c),
		Content:        &c.ctx.grid,
	}
	c.initBase(r, c, elementStyles{})
	c.ctx.source = r
	c.ctx.Color = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	c.resize(width, height, mode)
	return c
}

// Context returns the stable drawing context for use on the window loop.
func (c *CanvasElement) Context() *CanvasContext { return &c.ctx }

// Resize clears the bitmap and dispatches canvasresize when size or mode changes.
func (c *CanvasElement) Resize(width, height int, mode CanvasMode) {
	if c.resize(width, height, mode) {
		internaldom.AsDirtyElement(c).MarkStyleDirty()
		c.ctx.source.Invalidate()
		s := c.ctx.size
		c.DispatchEvent(&event.ResizeEvent{
			BaseEvent: *event.New(event.EventCanvasResize, event.Init{}),
			Width:     float32(s.Width),
			Height:    float32(s.Height),
		})
	}
}

func (c *CanvasElement) resize(width, height int, mode CanvasMode) bool {
	size := geom.CellSize{Width: max(0, width), Height: max(0, height)}
	scale := geom.CellSize{Width: 1, Height: 1}
	switch mode {
	case CanvasHalfBlock:
		scale.Height = 2
	case CanvasBraille:
		scale.Width, scale.Height = 2, 4
	default:
		mode = CanvasBlock
	}
	if c.defaultStyle != nil && c.ctx.size == size && c.ctx.mode == mode {
		return false
	}
	w := int((uint(size.Width) + uint(scale.Width-1)) / uint(scale.Width))
	h := int((uint(size.Height) + uint(scale.Height-1)) / uint(scale.Height))
	if h > 0 && w > math.MaxInt/h {
		return false
	}
	c.ctx.mode, c.ctx.size = mode, size
	c.ctx.grid = bitmap.Grid{
		Size: geom.CellSize{Width: w, Height: h}, Scale: scale, Cells: make([]bitmap.Cell, w*h),
	}
	s := displayInlineBlockStyle.Width(style.Cells(w)).Height(style.Cells(h))
	c.defaultStyle = &s
	return true
}

// CanvasContext draws into a retained terminal bitmap on the window loop.
type CanvasContext struct {
	// Color is the current straight-alpha foreground, initially white.
	Color color.NRGBA
	// Background fills the paper behind Block glyphs, initially transparent.
	Background color.NRGBA
	size       geom.CellSize
	mode       CanvasMode
	grid       bitmap.Grid
	source     *internaldom.Replaced
}

// Size returns the bitmap dimensions in drawing units.
func (c *CanvasContext) Size() geom.CellSize { return c.size }

// Clear erases all units without changing the drawing colors.
func (c *CanvasContext) Clear() {
	clear(c.grid.Cells)
	c.source.Invalidate()
}

var dots = [2][4]byte{{1, 2, 4, 64}, {8, 16, 32, 128}}
var braille = func() [256]string {
	var glyphs [256]string
	for i := range glyphs {
		glyphs[i] = string(rune(0x2800 + i))
	}
	return glyphs
}()

// Set colors one unit. Coordinates outside the bitmap are ignored.
func (c *CanvasContext) Set(x, y int) {
	if c.plot(x, y) {
		c.source.Invalidate()
	}
}

func (c *CanvasContext) plot(x, y int) bool {
	if uint(x) >= uint(c.size.Width) || uint(y) >= uint(c.size.Height) {
		return false
	}
	g := &c.grid
	cell := &g.Cells[y/g.Scale.Height*g.Size.Width+x/g.Scale.Width]
	switch c.mode {
	case CanvasBraille:
		cell.Mask |= dots[x&1][y&3]
		cell.Glyph, cell.Ink = braille[cell.Mask], c.Color
	case CanvasHalfBlock:
		if y&1 == 0 {
			if cell.Mask == 2 {
				cell.Paper = cell.Ink
			}
			cell.Glyph, cell.Ink = "▀", c.Color
			cell.Mask |= 1
		} else {
			if cell.Mask&1 == 0 {
				cell.Glyph, cell.Ink = "▄", c.Color
			} else {
				cell.Paper = c.Color
			}
			cell.Mask |= 2
		}
	default:
		cell.Glyph, cell.Ink, cell.Paper = "█", c.Color, c.Background
	}
	return true
}

// Line draws the segment between two points, including both endpoints.
func (c *CanvasContext) Line(a, b geom.CellPoint) {
	dx, dy := float64(b.X)-float64(a.X), float64(b.Y)-float64(a.Y)
	if dx == 0 && dy == 0 {
		c.Set(a.X, a.Y)
		return
	}
	if math.Abs(dx) >= math.Abs(dy) {
		for x := max(0, min(a.X, b.X)); x <= min(c.size.Width-1, max(a.X, b.X)); x++ {
			y := float64(a.Y) + (float64(x)-float64(a.X))*dy/dx
			c.plot(x, int(math.Round(y)))
		}
	} else {
		for y := max(0, min(a.Y, b.Y)); y <= min(c.size.Height-1, max(a.Y, b.Y)); y++ {
			x := float64(a.X) + (float64(y)-float64(a.Y))*dx/dy
			c.plot(int(math.Round(x)), y)
		}
	}
	c.source.Invalidate()
}

// Rect outlines the inside edge of r in drawing units.
func (c *CanvasContext) Rect(r geom.CellRect) {
	if r.Size.Width <= 0 || r.Size.Height <= 0 {
		return
	}
	a := r.Origin
	b := geom.CellPoint{X: a.X + r.Size.Width - 1, Y: a.Y + r.Size.Height - 1}
	tr, bl := geom.CellPoint{X: b.X, Y: a.Y}, geom.CellPoint{X: a.X, Y: b.Y}
	c.Line(a, tr)
	c.Line(tr, b)
	c.Line(b, bl)
	c.Line(bl, a)
}

// FillRect fills the intersection of r and the bitmap.
func (c *CanvasContext) FillRect(r geom.CellRect) {
	r = r.Intersect(geom.CellRect{Size: c.size})
	for y := range r.Size.Height {
		for x := range r.Size.Width {
			c.plot(r.Origin.X+x, r.Origin.Y+y)
		}
	}
	c.source.Invalidate()
}

// Circle outlines a circle in drawing units. A negative radius draws nothing.
func (c *CanvasContext) Circle(center geom.CellPoint, radius int) {
	if radius < 0 {
		return
	}
	r := float64(radius)
	for x := max(0, center.X-radius); x <= min(c.size.Width-1, center.X+radius); x++ {
		dx := float64(x - center.X)
		dy := int(math.Round(math.Sqrt(r*r - dx*dx)))
		c.plot(x, center.Y+dy)
		c.plot(x, center.Y-dy)
	}
	for y := max(0, center.Y-radius); y <= min(c.size.Height-1, center.Y+radius); y++ {
		dy := float64(y - center.Y)
		dx := int(math.Round(math.Sqrt(r*r - dy*dy)))
		c.plot(center.X+dx, y)
		c.plot(center.X-dx, y)
	}
	c.source.Invalidate()
}

// Text writes printable single-cell glyphs in Block mode only.
func (c *CanvasContext) Text(x, y int, text string) {
	if c.mode != CanvasBlock || uint(y) >= uint(c.size.Height) {
		return
	}
	state := -1
	for text != "" && x < c.size.Width {
		glyph, rest, width, next := uniseg.FirstGraphemeClusterInString(text, state)
		text, state = rest, next
		if width != 1 || !printable(glyph) {
			continue
		}
		if x >= 0 {
			cell := &c.grid.Cells[y*c.size.Width+x]
			cell.Glyph, cell.Ink, cell.Paper = glyph, c.Color, c.Background
		}
		x++
	}
	c.source.Invalidate()
}

func printable(s string) bool {
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
