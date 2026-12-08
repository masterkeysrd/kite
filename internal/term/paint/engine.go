package paint

import (
	"image/color"
	"unsafe"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	shared "github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/layout"
	port "github.com/masterkeysrd/kite/internal/term"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/style"
)

// overflowClips reports whether the given Overflow value requires clipping
// descendant content. Visible does not clip; all other values do.
func overflowClips(o layout.Overflow) bool {
	return o != layout.OverflowVisible
}

// PaintEngine handles the paint phase of the pipeline.
type PaintEngine struct {
	DebugXRay       bool
	HighlightTarget layout.Node

	// HoveredScrollbar and ActiveScrollbar identify the scrollbar part currently
	// under the pointer or being dragged so its thumb renders hover/active tints.
	HoveredScrollbar shared.ScrollbarTarget
	ActiveScrollbar  shared.ScrollbarTarget

	highlightFrag   *layout.Fragment
	highlightOrigin geom.CellPoint
	highlightSize   geom.CellSize
	highlightFound  bool

	borderPoints []geom.CellPoint
	clipStack    []geom.CellRect
	rootSurface  Surface

	borderGrid []bool // tracks active border cells by flat index
}

// NewPaintEngine creates a new PaintEngine.
func NewPaintEngine() *PaintEngine {
	return &PaintEngine{
		borderPoints: make([]geom.CellPoint, 0, 1024),
		clipStack:    make([]geom.CellRect, 0, 16),
	}
}

// PaintFragment draws the immutable fragment tree onto the surface at the given origin.
func (p *PaintEngine) PaintFragment(ctx *Context, frag *layout.Fragment, origin layout.Point, surface Surface) {
	if frag == nil {
		return
	}
	defer ctx.Begin("Paint:PaintFragment")()
	p.rootSurface = surface
	defer func() {
		p.rootSurface = nil
	}()
	p.clipStack = p.clipStack[:0]
	p.clipStack = append(p.clipStack, surface.Bounds())
	p.paintFragment(ctx, frag, origin, color.Transparent)
}

func (p *PaintEngine) clearBorderGrid(bounds geom.CellRect) {
	size := bounds.Size.Width * bounds.Size.Height
	if len(p.borderGrid) < size {
		p.borderGrid = make([]bool, size)
	} else {
		clear(p.borderGrid)
	}
}

// ResolveBorders resolves border junctions across the entire surface.
func (p *PaintEngine) ResolveBorders(ctx *Context, surface Surface) {
	defer ctx.Begin("Paint:ResolveBorders")()
	p.rootSurface = surface
	defer func() {
		p.rootSurface = nil
	}()
	p.resolveBorders(surface)
	p.borderPoints = p.borderPoints[:0]
	p.clearBorderGrid(surface.Bounds())
}

// ResetHighlight clears transient per-frame highlight bounds captured during PaintFragment.
func (p *PaintEngine) ResetHighlight() {
	p.highlightFrag = nil
	p.highlightOrigin = geom.CellPoint{}
	p.highlightSize = geom.CellSize{}
	p.highlightFound = false
}

// PaintHighlight renders the captured single-element DevTools highlight on top
// of the fully painted and border-resolved surface.
func (p *PaintEngine) PaintHighlight(surface Surface) {
	if !p.highlightFound || p.highlightFrag == nil || surface == nil {
		p.ResetHighlight()
		return
	}
	p.drawHighlight(surface, p.highlightFrag, p.highlightOrigin, p.highlightSize)
	p.ResetHighlight()
}

// Paint draws the immutable fragment tree onto the surface and resolves borders.
func (p *PaintEngine) Paint(ctx *Context, frag *layout.Fragment, surface Surface) {
	if frag == nil {
		return
	}
	defer ctx.Begin("Paint")()
	p.ResetHighlight()
	p.borderPoints = p.borderPoints[:0]
	p.clearBorderGrid(surface.Bounds())
	p.PaintFragment(ctx, frag, layout.Point{}, surface)
	p.ResolveBorders(ctx, surface)

	var selection []SelectionRect
	if ctx != nil {
		selection = ctx.Selection
	}
	p.applySelection(surface, selection)
	p.PaintHighlight(surface)
}

func (p *PaintEngine) ApplySelection(surface Surface, selection []SelectionRect) {
	p.applySelection(surface, selection)
}

func (p *PaintEngine) applySelection(surface Surface, selection []SelectionRect) {
	if len(selection) == 0 {
		return
	}

	bounds := surface.Bounds()
	for _, sr := range selection {
		// Intersect with surface bounds
		rect := sr.Rect.Intersect(bounds)
		if rect.Size.Width <= 0 || rect.Size.Height <= 0 {
			continue
		}

		for y := rect.Origin.Y; y < rect.Origin.Y+rect.Size.Height; y++ {
			for x := rect.Origin.X; x < rect.Origin.X+rect.Size.Width; x++ {
				cell := surface.CellAt(x, y)
				fgSet := sr.Fg != nil && !style.IsTerminalDefault(sr.Fg)
				bgSet := sr.Bg != nil && !style.IsTerminalDefault(sr.Bg)

				if fgSet || bgSet {
					if fgSet {
						cell.Fg = sr.Fg
					}
					if bgSet {
						cell.Bg = sr.Bg
					}
				} else {
					cell.Style |= AttrInverse
				}
				surface.Set(x, y, cell)
			}
		}
	}
}

func (p *PaintEngine) setCell(x, y int, c Cell) {
	// Check against the current clip stack top.
	clip := p.clipStack[len(p.clipStack)-1]
	if x < clip.Origin.X || y < clip.Origin.Y || x >= clip.Origin.X+clip.Size.Width || y >= clip.Origin.Y+clip.Size.Height {
		return
	}

	p.rootSurface.Set(x, y, c)

	bounds := p.rootSurface.Bounds()
	width := bounds.Size.Width
	height := bounds.Size.Height
	size := width * height

	if len(p.borderGrid) < size {
		newGrid := make([]bool, size)
		copy(newGrid, p.borderGrid)
		p.borderGrid = newGrid
	}

	idx := (y-bounds.Origin.Y)*width + (x - bounds.Origin.X)
	if c.BorderStyle != BorderNone {
		if !p.borderGrid[idx] {
			p.borderGrid[idx] = true
			p.borderPoints = append(p.borderPoints, geom.CellPoint{X: x, Y: y})
		}
	} else {
		p.borderGrid[idx] = false
	}
}

func (p *PaintEngine) paintFragment(ctx *Context, frag *layout.Fragment, position layout.Point, blockBg color.Color) {
	if frag == nil {
		return
	}
	defer ctx.Begin("Paint:paintFragment")()

	// 0. Frustum Culling: skip if fragment is entirely outside current clip bounds.
	clip := p.clipStack[len(p.clipStack)-1]
	origin := geom.PointAs[int](position)
	size := geom.SizeAs[int](frag.Size)
	fragRect := geom.CellRect{Origin: origin, Size: size}
	if !clip.Overlaps(fragRect) {
		return
	}

	if p.HighlightTarget != nil && frag.Node == p.HighlightTarget {
		if !p.highlightFound {
			p.highlightFrag = frag
			p.highlightOrigin = origin
			p.highlightSize = size
			p.highlightFound = true
		} else {
			minX := min(p.highlightOrigin.X, origin.X)
			minY := min(p.highlightOrigin.Y, origin.Y)
			maxX := max(p.highlightOrigin.X+p.highlightSize.Width, origin.X+size.Width)
			maxY := max(p.highlightOrigin.Y+p.highlightSize.Height, origin.Y+size.Height)
			p.highlightOrigin = geom.CellPoint{X: minX, Y: minY}
			p.highlightSize = geom.CellSize{Width: maxX - minX, Height: maxY - minY}
		}
	}

	isTextNode := false
	if frag.Node != nil && frag.Node.LogicalNode() != nil {
		if frag.Node.LogicalNode().Kind() == dom.KindText {
			isTextNode = true
		}
	}

	currentBlockBg := blockBg
	if frag.Node != nil && computedStyle(frag.Node) != nil {
		s := computedStyle(frag.Node)
		if s.Background != nil && !isTransparent(s.Background) {
			currentBlockBg = s.Background
		}
	}

	// 1. Draw self (background and border).
	if !isTextNode && frag.Node != nil && computedStyle(frag.Node) != nil {
		s := computedStyle(frag.Node)
		if mask := frag.SuppressedBorders; mask != 0 {
			p.paintSuppressedBox(fragRect, s, mask)
		} else {
			hasBorder := s.Border.Edges.Top || s.Border.Edges.Bottom || s.Border.Edges.Left || s.Border.Edges.Right
			hasBg := s.Background != nil && !isTransparent(s.Background)
			if hasBg {
				p.fillRect(fragRect, " ", color.Transparent, s.Background)
			}
			if hasBorder {
				p.drawBorder(fragRect, s.Border, color.Transparent)
			}
		}
	}

	// 2. Render text clusters for THIS fragment.
	if len(frag.Text) > 0 {
		fg, bg, attrs := p.getInheritedStyle(frag)
		textBg := bg
		if colorsEqual(bg, blockBg) {
			textBg = color.Transparent
		}

		currentX := origin.X
		for _, cluster := range frag.Text {
			if cluster.BreakClass == layout.BreakMandatory {
				continue
			}
			// Use unsafe to avoid allocation for string conversion.
			cellWidth := int(cluster.Advance)
			content := unsafe.String(unsafe.SliceData(cluster.Bytes), len(cluster.Bytes))
			if content == "\t" {
				// Expand tab into space cells of width 1.
				for w := range cellWidth {
					p.setCell(currentX+w, origin.Y, Cell{
						Cell: backend.Cell{
							Content: " ",
							Width:   1,
							Fg:      fg,
							Bg:      textBg,
							Style:   attrs,
						},
					})
				}
			} else {
				p.setCell(currentX, origin.Y, Cell{
					Cell: backend.Cell{
						Content: content,
						Width:   cellWidth,
						Fg:      fg,
						Bg:      textBg,
						Style:   attrs,
					},
				})
			}
			currentX += cellWidth
		}
	}

	// 3. Compute child clip stack based on this fragment's overflow style.
	p.pushChildClip(frag, origin, size)

	// 4. Handle Scroll translation (ADR-012).
	scrollX, scrollY := 0, 0
	if frag.Node != nil {
		if el, ok := frag.Node.LogicalNode().(dom.Element); ok {
			s := computedStyle(frag.Node)
			if port.IsScrollContainer(s) {
				rawX, rawY := el.Scroll()
				scrollLimitX, scrollLimitY := layout.MaxScroll(frag)
				maxSX, maxSY := int(scrollLimitX), int(scrollLimitY)
				scrollX = int(max(0, min(rawX, float32(maxSX))))
				scrollY = int(max(0, min(rawY, float32(maxSY))))
			}
		}
	}

	// 5. X-Ray Mode (Task 33)
	if p.DebugXRay && frag.Node != nil {
		p.drawXRay(frag, origin, size)
	}

	// 6. Recurse children (children are painted over parent).
	position.X -= layout.Unit(scrollX)
	position.Y -= layout.Unit(scrollY)
	for _, childLink := range frag.Children {
		childOrigin := layout.Pt(position.X+childLink.Offset.X, position.Y+childLink.Offset.Y)
		p.paintFragment(ctx, childLink.Fragment, childOrigin, currentBlockBg)
	}

	// Pop child clip.
	p.popClip()

	// 7. Paint scrollbars OVER children (Task 36)
	// Scrollbars are painted after popping the content clip so they can sit
	// on the edge of the content area without being clipped by it. They are
	// still clipped by the fragment's own clip (pushed at the start).
	p.paintScrollbars(frag, origin, size)
}

func (p *PaintEngine) paintSuppressedBox(fragRect geom.CellRect, s *style.Computed, mask layout.EdgeMask) {
	effectiveBorder := s.Border
	drawRect := fragRect
	borderRect := fragRect
	if mask&layout.EdgeTop != 0 && effectiveBorder.Edges.Top {
		effectiveBorder.Edges.Top = false
		borderRect.Origin.Y++
		borderRect.Size.Height = max(0, borderRect.Size.Height-1)
		if s.Display != style.DisplayTable {
			drawRect.Origin.Y++
			drawRect.Size.Height = max(0, drawRect.Size.Height-1)
		}
	}
	if mask&layout.EdgeBottom != 0 && effectiveBorder.Edges.Bottom {
		effectiveBorder.Edges.Bottom = false
		borderRect.Size.Height = max(0, borderRect.Size.Height-1)
		if s.Display != style.DisplayTable {
			drawRect.Size.Height = max(0, drawRect.Size.Height-1)
		}
	}
	if mask&layout.EdgeLeft != 0 && effectiveBorder.Edges.Left {
		effectiveBorder.Edges.Left = false
		borderRect.Origin.X++
		borderRect.Size.Width = max(0, borderRect.Size.Width-1)
		if s.Display != style.DisplayTable {
			drawRect.Origin.X++
			drawRect.Size.Width = max(0, drawRect.Size.Width-1)
		}
	}
	if mask&layout.EdgeRight != 0 && effectiveBorder.Edges.Right {
		effectiveBorder.Edges.Right = false
		borderRect.Size.Width = max(0, borderRect.Size.Width-1)
		if s.Display != style.DisplayTable {
			drawRect.Size.Width = max(0, drawRect.Size.Width-1)
		}
	}
	if s.Background != nil && !isTransparent(s.Background) {
		p.fillRect(drawRect, " ", color.Transparent, s.Background)
	}
	if effectiveBorder.Edges.Top || effectiveBorder.Edges.Bottom || effectiveBorder.Edges.Left || effectiveBorder.Edges.Right {
		p.drawBorder(borderRect, effectiveBorder, color.Transparent)
	}
}

func (p *PaintEngine) paintScrollbars(frag *layout.Fragment, origin geom.CellPoint, size geom.CellSize) {
	if !frag.HasScrollbarY && !frag.HasScrollbarX {
		return
	}

	s := computedStyle(frag.Node)
	if s == nil {
		return
	}
	sb := s.Scrollbar

	scrollLimitX, scrollLimitY := layout.MaxScroll(frag)
	maxSX, maxSY := int(scrollLimitX), int(scrollLimitY)
	scrollX, scrollY := 0, 0
	if el, ok := frag.Node.LogicalNode().(dom.Element); ok {
		x, y := el.Scroll()
		scrollX, scrollY = int(x), int(y)
	}

	bars := port.ComputeScrollbars(frag, s, origin, size, scrollX, scrollY, maxSX, maxSY)
	if !bars.HasY && !bars.HasX {
		return
	}

	// Determine colors
	trackFG := sb.TrackColor.UnwrapOr(s.Foreground)
	if trackFG == style.TerminalDefault {
		trackFG = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	}
	baseThumbFG := sb.ThumbColor.UnwrapOr(s.Foreground)
	if baseThumbFG == style.TerminalDefault {
		baseThumbFG = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	}
	bg := color.Transparent

	resolveThumbStyle := func(axis shared.ScrollbarAxis) (color.Color, backend.CellStyle) {
		isActive := p.ActiveScrollbar.Object == frag.Node &&
			p.ActiveScrollbar.Axis == axis &&
			p.ActiveScrollbar.Part == shared.ScrollbarPartThumb
		isHovered := p.HoveredScrollbar.Object == frag.Node &&
			p.HoveredScrollbar.Axis == axis &&
			p.HoveredScrollbar.Part == shared.ScrollbarPartThumb

		if isActive {
			if c, ok := sb.ThumbActiveColor.Get(); ok && c != style.TerminalDefault {
				return c, 0
			}
			if c, ok := sb.ThumbHoverColor.Get(); ok && c != style.TerminalDefault {
				return c, 0
			}
			return baseThumbFG, AttrBold
		}
		if isHovered {
			if c, ok := sb.ThumbHoverColor.Get(); ok && c != style.TerminalDefault {
				return c, 0
			}
			return baseThumbFG, AttrBold
		}
		return baseThumbFG, 0
	}

	// Vertical Scrollbar
	if bars.HasY {
		trackGlyph := string(sb.TrackGlyph.UnwrapOr(style.DefaultScrollbarTrackVertical))
		trackX := bars.Y.Track.Origin.X
		trackYStart := bars.Y.Track.Origin.Y
		for i := range bars.Y.TrackLength {
			p.setCell(trackX, trackYStart+i, Cell{
				Cell: backend.Cell{
					Content: trackGlyph,
					Width:   1,
					Fg:      trackFG,
					Bg:      bg,
				},
			})
		}

		thumbGlyph := string(sb.ThumbGlyph.UnwrapOr(style.DefaultScrollbarThumbVertical))
		thumbFG, thumbAttrs := resolveThumbStyle(shared.ScrollbarAxisY)
		for i := range bars.Y.ThumbLength {
			p.setCell(trackX, bars.Y.Thumb.Origin.Y+i, Cell{
				Cell: backend.Cell{
					Content: thumbGlyph,
					Width:   1,
					Fg:      thumbFG,
					Bg:      bg,
					Style:   thumbAttrs,
				},
			})
		}
	}

	// Horizontal Scrollbar
	if bars.HasX {
		trackGlyph := string(sb.TrackGlyph.UnwrapOr(style.DefaultScrollbarTrackHorizontal))
		trackY := bars.X.Track.Origin.Y
		trackXStart := bars.X.Track.Origin.X
		for i := range bars.X.TrackLength {
			p.setCell(trackXStart+i, trackY, Cell{
				Cell: backend.Cell{
					Content: trackGlyph,
					Width:   1,
					Fg:      trackFG,
					Bg:      bg,
				},
			})
		}

		thumbGlyph := string(sb.ThumbGlyph.UnwrapOr(style.DefaultScrollbarThumbHorizontal))
		thumbFG, thumbAttrs := resolveThumbStyle(shared.ScrollbarAxisX)
		for i := range bars.X.ThumbLength {
			p.setCell(bars.X.Thumb.Origin.X+i, trackY, Cell{
				Cell: backend.Cell{
					Content: thumbGlyph,
					Width:   1,
					Fg:      thumbFG,
					Bg:      bg,
					Style:   thumbAttrs,
				},
			})
		}
	}
}

func (p *PaintEngine) pushChildClip(frag *layout.Fragment, origin geom.CellPoint, size geom.CellSize) {
	parentClip := p.clipStack[len(p.clipStack)-1]
	childClip, _ := port.ChildClipRect(frag, origin, size, parentClip)
	p.clipStack = append(p.clipStack, childClip)
}

func (p *PaintEngine) popClip() {
	if len(p.clipStack) > 0 {
		p.clipStack = p.clipStack[:len(p.clipStack)-1]
	}
}

func (p *PaintEngine) drawXRay(frag *layout.Fragment, origin geom.CellPoint, size geom.CellSize) {
	s := computedStyle(frag.Node)
	if s == nil {
		return
	}

	bw := s.Border.Widths()
	pad := s.Padding
	mar := s.Margin

	// 1. Margin Box (Red border/tint)
	marginRect := geom.CellRect{
		Origin: geom.CellPoint{X: origin.X - mar.Left, Y: origin.Y - mar.Top},
		Size: geom.CellSize{
			Width:  size.Width + mar.Left + mar.Right,
			Height: size.Height + mar.Top + mar.Bottom,
		},
	}
	p.tintRect(marginRect, color.RGBA{100, 0, 0, 255})

	// 2. Padding Box (Green border/tint)
	paddingRect := geom.CellRect{
		Origin: geom.CellPoint{X: origin.X + bw.Left, Y: origin.Y + bw.Top},
		Size: geom.CellSize{
			Width:  max(0, size.Width-bw.Left-bw.Right),
			Height: max(0, size.Height-bw.Top-bw.Bottom),
		},
	}
	p.tintRect(paddingRect, color.RGBA{0, 100, 0, 255})

	// 3. Content Box (Blue border/tint)
	contentRect := geom.CellRect{
		Origin: geom.CellPoint{X: paddingRect.Origin.X + pad.Left, Y: paddingRect.Origin.Y + pad.Top},
		Size: geom.CellSize{
			Width:  max(0, paddingRect.Size.Width-pad.Left-pad.Right),
			Height: max(0, paddingRect.Size.Height-pad.Top-pad.Bottom),
		},
	}
	p.tintRect(contentRect, color.RGBA{0, 0, 100, 255})
}

func (p *PaintEngine) tintRect(r geom.CellRect, c color.Color) {
	for y := 0; y < r.Size.Height; y++ {
		for x := 0; x < r.Size.Width; x++ {
			absX, absY := r.Origin.X+x, r.Origin.Y+y
			cell := p.rootSurface.CellAt(absX, absY)
			cell.Bg = c
			p.setCell(absX, absY, cell)
		}
	}
}

var (
	highlightMarginBg  = color.RGBA{R: 140, G: 80, B: 20, A: 255}
	highlightPaddingBg = color.RGBA{R: 30, G: 110, B: 50, A: 255}
	highlightContentBg = color.RGBA{R: 30, G: 80, B: 160, A: 255}
)

func (p *PaintEngine) drawHighlight(surface Surface, frag *layout.Fragment, origin geom.CellPoint, size geom.CellSize) {
	s := computedStyle(frag.Node)
	if s == nil {
		tintSurfaceRect(surface, geom.CellRect{Origin: origin, Size: size}, highlightContentBg)
		return
	}

	bw := s.Border.Widths()
	pad := s.Padding
	mar := s.Margin

	// 1. Margin / Border Box (Orange tint)
	marginRect := geom.CellRect{
		Origin: geom.CellPoint{X: origin.X - mar.Left, Y: origin.Y - mar.Top},
		Size: geom.CellSize{
			Width:  size.Width + mar.Left + mar.Right,
			Height: size.Height + mar.Top + mar.Bottom,
		},
	}
	tintSurfaceRect(surface, marginRect, highlightMarginBg)

	// 2. Padding Box (Green tint)
	paddingRect := geom.CellRect{
		Origin: geom.CellPoint{X: origin.X + bw.Left, Y: origin.Y + bw.Top},
		Size: geom.CellSize{
			Width:  max(0, size.Width-bw.Left-bw.Right),
			Height: max(0, size.Height-bw.Top-bw.Bottom),
		},
	}
	tintSurfaceRect(surface, paddingRect, highlightPaddingBg)

	// 3. Content Box (Blue tint)
	contentRect := geom.CellRect{
		Origin: geom.CellPoint{X: paddingRect.Origin.X + pad.Left, Y: paddingRect.Origin.Y + pad.Top},
		Size: geom.CellSize{
			Width:  max(0, paddingRect.Size.Width-pad.Left-pad.Right),
			Height: max(0, paddingRect.Size.Height-pad.Top-pad.Bottom),
		},
	}
	tintSurfaceRect(surface, contentRect, highlightContentBg)
}

func tintSurfaceRect(surface Surface, r geom.CellRect, c color.Color) {
	visible := r.Intersect(surface.Bounds())
	if visible.Size.Width <= 0 || visible.Size.Height <= 0 {
		return
	}
	for y := visible.Origin.Y; y < visible.Origin.Y+visible.Size.Height; y++ {
		for x := visible.Origin.X; x < visible.Origin.X+visible.Size.Width; x++ {
			cell := surface.CellAt(x, y)
			cell.Bg = c
			surface.Set(x, y, cell)
		}
	}
}

func getFirstRune(s string) rune {
	if s == "" {
		return 0
	}
	for _, r := range s {
		return r
	}
	return 0
}

func (p *PaintEngine) resolveBorders(surface Surface) {
	if len(p.borderPoints) == 0 {
		return
	}

	bounds := surface.Bounds()
	width := bounds.Size.Width
	height := bounds.Size.Height

	for _, pt := range p.borderPoints {
		x, y := pt.X, pt.Y
		rx := x - bounds.Origin.X
		ry := y - bounds.Origin.Y
		if rx < 0 || ry < 0 || rx >= width || ry >= height {
			continue
		}
		idx := ry*width + rx
		if idx >= len(p.borderGrid) || !p.borderGrid[idx] {
			continue
		}

		c := surface.CellAt(x, y)
		if c.BorderStyle == BorderNone {
			continue
		}

		// Check cardinal neighbors
		up := surface.CellAt(x, y-1)
		down := surface.CellAt(x, y+1)
		left := surface.CellAt(x-1, y)
		right := surface.CellAt(x+1, y)

		mask := 0
		if up.BorderStyle == c.BorderStyle && colorsEqual(up.Fg, c.Fg) && colorsEqual(up.Bg, c.Bg) && p.connectsDown(up) {
			mask |= 8
		}
		if down.BorderStyle == c.BorderStyle && colorsEqual(down.Fg, c.Fg) && colorsEqual(down.Bg, c.Bg) && p.connectsUp(down) {
			mask |= 4
		}
		if left.BorderStyle == c.BorderStyle && colorsEqual(left.Fg, c.Fg) && colorsEqual(left.Bg, c.Bg) && p.connectsRight(left) {
			mask |= 2
		}
		if right.BorderStyle == c.BorderStyle && colorsEqual(right.Fg, c.Fg) && colorsEqual(right.Bg, c.Bg) && p.connectsLeft(right) {
			mask |= 1
		}

		newContent := p.getJunctionGlyph(c.BorderStyle, mask)
		if newContent != "" && newContent != c.Content {
			c.Content = newContent
			surface.Set(x, y, c)
		}
	}
}

func (p *PaintEngine) connectsUp(c Cell) bool {
	r := getFirstRune(c.Content)
	switch r {
	case '│', '║', '┃', '|',
		'└', '╚', '┗', '╰',
		'┘', '╝', '┛', '╯',
		'┴', '╩', '┻',
		'├', '╠', '┣',
		'┤', '╣', '┫',
		'┼', '╬', '╋',
		'+':
		return true
	}
	return false
}

func (p *PaintEngine) connectsDown(c Cell) bool {
	r := getFirstRune(c.Content)
	switch r {
	case '│', '║', '┃', '|',
		'┌', '╔', '┏', '╭',
		'┐', '╗', '┓', '╮',
		'┬', '╦', '┳',
		'├', '╠', '┣',
		'┤', '╣', '┫',
		'┼', '╬', '╋',
		'+':
		return true
	}
	return false
}

func (p *PaintEngine) connectsLeft(c Cell) bool {
	r := getFirstRune(c.Content)
	switch r {
	case '─', '═', '━', '-',
		'┐', '╗', '┓', '╮',
		'┘', '╝', '┛', '╯',
		'┬', '╦', '┳',
		'┴', '╩', '┻',
		'┤', '╣', '┫',
		'┼', '╬', '╋',
		'+':
		return true
	}
	return false
}

func (p *PaintEngine) connectsRight(c Cell) bool {
	r := getFirstRune(c.Content)
	switch r {
	case '─', '═', '━', '-',
		'┌', '╔', '┏', '╭',
		'└', '╚', '┗', '╰',
		'┬', '╦', '┳',
		'┴', '╩', '┻',
		'├', '╠', '┣',
		'┼', '╬', '╋',
		'+':
		return true
	}
	return false
}

func colorsEqual(c1, c2 color.Color) bool {
	if c1 == nil || c2 == nil {
		return c1 == c2
	}

	rgba1, ok1 := c1.(color.RGBA)
	rgba2, ok2 := c2.(color.RGBA)
	if ok1 && ok2 {
		return rgba1 == rgba2
	}
	if ok1 != ok2 {
		return false
	}

	if style.IsTerminalDefault(c1) && style.IsTerminalDefault(c2) {
		return true
	}

	r1, g1, b1, a1 := c1.RGBA()
	r2, g2, b2, a2 := c2.RGBA()
	return r1 == r2 && g1 == g2 && b1 == b2 && a1 == a2
}

var borderSingle = [16]string{
	0: "", 1: "─", 2: "─", 3: "─",
	4: "│", 5: "┌", 6: "┐", 7: "┬",
	8: "│", 9: "└", 10: "┘", 11: "┴",
	12: "│", 13: "├", 14: "┤", 15: "┼",
}

var borderDuble = [16]string{
	0: "", 1: "═", 2: "═", 3: "═",
	4: "║", 5: "╔", 6: "╗", 7: "╦",
	8: "║", 9: "╚", 10: "╝", 11: "╩",
	12: "║", 13: "╠", 14: "╣", 15: "╬",
}

var borderThick = [16]string{
	0: "", 1: "━", 2: "━", 3: "━",
	4: "┃", 5: "┏", 6: "┓", 7: "┳",
	8: "┃", 9: "┗", 10: "┛", 11: "┻",
	12: "┃", 13: "┣", 14: "┫", 15: "╋",
}

var borderASCII = [16]string{
	0: "", 1: "-", 2: "-", 3: "-",
	4: "|", 5: "+", 6: "+", 7: "+",
	8: "|", 9: "+", 10: "+", 11: "+",
	12: "|", 13: "+", 14: "+", 15: "+",
}

func (p *PaintEngine) getJunctionGlyph(style BorderStyle, mask int) string {
	switch style {
	case BorderDouble:
		return borderDuble[mask]
	case BorderThick:
		return borderThick[mask]
	case BorderASCII:
		return borderASCII[mask]
	case BorderRounded:
		// Rounded uses single-line junctions for non-corners
		if mask == 5 {
			return "╭"
		}
		if mask == 6 {
			return "╮"
		}
		if mask == 9 {
			return "╰"
		}
		if mask == 10 {
			return "╯"
		}
		fallthrough
	default: // BorderSingle
		return borderSingle[mask]
	}
}

func (p *PaintEngine) fillRect(r geom.CellRect, content string, fg, bg color.Color) {
	clip := p.clipStack[len(p.clipStack)-1]

	visibleRect := r.Intersect(clip)
	if visibleRect.Size.Width <= 0 || visibleRect.Size.Height <= 0 {
		return
	}

	for y := 0; y < visibleRect.Size.Height; y++ {
		for x := 0; x < visibleRect.Size.Width; x++ {
			p.setCell(visibleRect.Origin.X+x, visibleRect.Origin.Y+y, Cell{
				Cell: backend.Cell{
					Content: content,
					Width:   1,
					Fg:      fg,
					Bg:      bg,
				},
			})
		}
	}
}

func (p *PaintEngine) drawBorder(r geom.CellRect, border style.Border, bg color.Color) {
	width := r.Size.Width
	height := r.Size.Height
	if width <= 0 || height <= 0 {
		return
	}
	x := r.Origin.X
	y := r.Origin.Y
	clip := p.clipStack[len(p.clipStack)-1]

	// Helper to get glyphs for a side
	getGlyphs := func(s style.BorderStyle) style.BorderGlyphs {
		if s == style.BorderCustom {
			return border.Glyphs
		}
		return style.BorderGlyphsMap[s]
	}

	mapStyle := func(s style.BorderStyle) BorderStyle {
		switch s {
		case style.BorderNone:
			return BorderNone
		case style.BorderSingle:
			return BorderSingle
		case style.BorderDouble:
			return BorderDouble
		case style.BorderRounded:
			return BorderRounded
		case style.BorderThick:
			return BorderThick
		case style.BorderASCII:
			return BorderASCII
		default:
			return BorderSingle
		}
	}

	// Draw Edges
	if border.Edges.Top && y >= clip.Origin.Y && y < clip.Origin.Y+clip.Size.Height {
		glyphs := getGlyphs(border.Styles.Top)
		bs := mapStyle(border.Styles.Top)
		c := border.Colors.Top
		if c == nil {
			c = color.RGBA{255, 255, 255, 255}
		}
		xStart := max(x, clip.Origin.X)
		xEnd := min(x+width, clip.Origin.X+clip.Size.Width)
		for cx := xStart; cx < xEnd; cx++ {
			p.setCell(cx, y, Cell{
				Cell: backend.Cell{
					Content: glyphs.H,
					Width:   1,
					Fg:      c,
					Bg:      bg,
				},
				BorderStyle: bs,
			})
		}
	}
	if border.Edges.Bottom {
		bottomY := y + height - 1
		if bottomY >= clip.Origin.Y && bottomY < clip.Origin.Y+clip.Size.Height {
			glyphs := getGlyphs(border.Styles.Bottom)
			bs := mapStyle(border.Styles.Bottom)
			c := border.Colors.Bottom
			if c == nil {
				c = color.RGBA{255, 255, 255, 255}
			}
			xStart := max(x, clip.Origin.X)
			xEnd := min(x+width, clip.Origin.X+clip.Size.Width)
			for cx := xStart; cx < xEnd; cx++ {
				p.setCell(cx, bottomY, Cell{
					Cell: backend.Cell{
						Content: glyphs.H,
						Width:   1,
						Fg:      c,
						Bg:      bg,
					},
					BorderStyle: bs,
				})
			}
		}
	}
	if border.Edges.Left && x >= clip.Origin.X && x < clip.Origin.X+clip.Size.Width {
		glyphs := getGlyphs(border.Styles.Left)
		bs := mapStyle(border.Styles.Left)
		c := border.Colors.Left
		if c == nil {
			c = color.RGBA{255, 255, 255, 255}
		}
		yStart := max(y, clip.Origin.Y)
		yEnd := min(y+height, clip.Origin.Y+clip.Size.Height)
		for cy := yStart; cy < yEnd; cy++ {
			p.setCell(x, cy, Cell{
				Cell: backend.Cell{
					Content: glyphs.V,
					Width:   1,
					Fg:      c,
					Bg:      bg,
				},
				BorderStyle: bs,
			})
		}
	}
	if border.Edges.Right {
		rightX := x + width - 1
		if rightX >= clip.Origin.X && rightX < clip.Origin.X+clip.Size.Width {
			glyphs := getGlyphs(border.Styles.Right)
			bs := mapStyle(border.Styles.Right)
			c := border.Colors.Right
			if c == nil {
				c = color.RGBA{255, 255, 255, 255}
			}
			yStart := max(y, clip.Origin.Y)
			yEnd := min(y+height, clip.Origin.Y+clip.Size.Height)
			for cy := yStart; cy < yEnd; cy++ {
				p.setCell(rightX, cy, Cell{
					Cell: backend.Cell{
						Content: glyphs.V,
						Width:   1,
						Fg:      c,
						Bg:      bg,
					},
					BorderStyle: bs,
				})
			}
		}
	}

	// Draw Corners
	// Top-Left
	if border.Edges.Top && border.Edges.Left {
		glyph := border.Glyphs.EffectiveTL()
		if glyph == "" {
			glyph = getGlyphs(border.Styles.Top).TL
		}
		bs := mapStyle(border.Styles.Top)
		c := border.Colors.Top
		if c == nil {
			c = color.RGBA{255, 255, 255, 255}
		}
		p.setCell(x, y, Cell{
			Cell: backend.Cell{
				Content: glyph,
				Width:   1,
				Fg:      c,
				Bg:      bg,
			},
			BorderStyle: bs,
		})
	}
	// Top-Right
	if border.Edges.Top && border.Edges.Right {
		glyph := border.Glyphs.EffectiveTR()
		if glyph == "" {
			glyph = getGlyphs(border.Styles.Top).TR
		}
		bs := mapStyle(border.Styles.Top)
		c := border.Colors.Top
		if c == nil {
			c = color.RGBA{255, 255, 255, 255}
		}
		p.setCell(x+width-1, y, Cell{
			Cell: backend.Cell{
				Content: glyph,
				Width:   1,
				Fg:      c,
				Bg:      bg,
			},
			BorderStyle: bs,
		})
	}
	// Bottom-Left
	if border.Edges.Bottom && border.Edges.Left {
		glyph := border.Glyphs.EffectiveBL()
		if glyph == "" {
			glyph = getGlyphs(border.Styles.Bottom).BL
		}
		bs := mapStyle(border.Styles.Bottom)
		c := border.Colors.Bottom
		if c == nil {
			c = color.RGBA{255, 255, 255, 255}
		}
		p.setCell(x, y+height-1, Cell{
			Cell: backend.Cell{
				Content: glyph,
				Width:   1,
				Fg:      c,
				Bg:      bg,
			},
			BorderStyle: bs,
		})
	}
	// Bottom-Right
	if border.Edges.Bottom && border.Edges.Right {
		glyph := border.Glyphs.EffectiveBR()
		if glyph == "" {
			glyph = getGlyphs(border.Styles.Bottom).BR
		}
		bs := mapStyle(border.Styles.Bottom)
		c := border.Colors.Bottom
		if c == nil {
			c = color.RGBA{255, 255, 255, 255}
		}
		p.setCell(x+width-1, y+height-1, Cell{
			Cell: backend.Cell{
				Content: glyph,
				Width:   1,
				Fg:      c,
				Bg:      bg,
			},
			BorderStyle: bs,
		})
	}
}

func (p *PaintEngine) getInheritedStyle(frag *layout.Fragment) (fg, bg color.Color, attrs backend.CellStyle) {
	// Default values
	fg = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	bg = color.Transparent

	// 1. Determine Foreground
	if frag.Node != nil && computedStyle(frag.Node) != nil {
		s := computedStyle(frag.Node)
		if s.Foreground != nil && s.Foreground != style.TerminalDefault {
			fg = s.Foreground
		} else if frag.ParentNode != nil && computedStyle(frag.ParentNode) != nil {
			ps := computedStyle(frag.ParentNode)
			if ps.Foreground != nil && ps.Foreground != style.TerminalDefault {
				fg = ps.Foreground
			}
		}
	}

	// 2. Determine Background
	// Important: we only want to set a background if it's explicitly non-transparent.
	// Otherwise, we must return color.Transparent so surface.Set preserves the box background.
	if frag.Node != nil && computedStyle(frag.Node) != nil {
		s := computedStyle(frag.Node)
		if s.Background != nil && !isTransparent(s.Background) {
			bg = s.Background
		}
	}

	if isTransparent(bg) && frag.ParentNode != nil && computedStyle(frag.ParentNode) != nil {
		ps := computedStyle(frag.ParentNode)
		if ps.Background != nil && !isTransparent(ps.Background) {
			bg = ps.Background
		}
	}

	// 3. Determine Text Attributes (Bold, Italic, Underline, Strikethrough, Reverse)
	var s *style.Computed
	if frag.Node != nil && computedStyle(frag.Node) != nil {
		s = computedStyle(frag.Node)
	}
	var ps *style.Computed
	if frag.ParentNode != nil && computedStyle(frag.ParentNode) != nil {
		ps = computedStyle(frag.ParentNode)
	}

	if (s != nil && s.Bold) || (ps != nil && ps.Bold) {
		attrs |= AttrBold
	}
	if (s != nil && s.Italic) || (ps != nil && ps.Italic) {
		attrs |= AttrItalic
	}
	if (s != nil && s.Underline) || (ps != nil && ps.Underline) {
		attrs |= AttrUnderline
	}
	if (s != nil && s.Strikethrough) || (ps != nil && ps.Strikethrough) {
		attrs |= AttrStrikethrough
	}
	if (s != nil && s.Reverse) || (ps != nil && ps.Reverse) {
		attrs |= AttrInverse
	}

	return fg, bg, attrs
}

func isTransparent(c color.Color) bool {
	if c == nil || c == color.Transparent {
		return true
	}

	if rgba, ok := c.(color.RGBA); ok {
		return rgba.A == 0
	}

	_, _, _, a := c.RGBA()
	return a == 0
}

func computedStyle(node layout.Node) *style.Computed {
	if provider, ok := node.(interface{ Computed() any }); ok {
		c, _ := provider.Computed().(*style.Computed)
		return c
	}
	return nil
}
