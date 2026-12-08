package paint

import (
	"image/color"
	"unsafe"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/blend"
	shared "github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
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
	p.paintFragment(ctx, frag, origin, color.Transparent, 1.0)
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
	if c.BorderStyle != BorderNone && c.BorderStyle != BorderCustom {
		if !p.borderGrid[idx] {
			p.borderGrid[idx] = true
			p.borderPoints = append(p.borderPoints, geom.CellPoint{X: x, Y: y})
		}
	} else {
		p.borderGrid[idx] = false
	}
}

func (p *PaintEngine) setCellMode(x, y int, c Cell, mode blend.Mode) {
	if mode == blend.Normal {
		p.setCell(x, y, c)
		return
	}
	p.setCellBlended(x, y, c, mode)
}

func (p *PaintEngine) setCellBlended(x, y int, c Cell, mode blend.Mode) {
	clip := p.clipStack[len(p.clipStack)-1]
	if x < clip.Origin.X || y < clip.Origin.Y || x >= clip.Origin.X+clip.Size.Width || y >= clip.Origin.Y+clip.Size.Height {
		return
	}

	if blender, ok := p.rootSurface.(interface {
		SetBlended(int, int, Cell, blend.Mode)
	}); ok {
		blender.SetBlended(x, y, c, mode)
	} else {
		p.rootSurface.Set(x, y, c)
	}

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
	if c.BorderStyle != BorderNone && c.BorderStyle != BorderCustom {
		if !p.borderGrid[idx] {
			p.borderGrid[idx] = true
			p.borderPoints = append(p.borderPoints, geom.CellPoint{X: x, Y: y})
		}
	} else {
		p.borderGrid[idx] = false
	}
}

func (p *PaintEngine) paintFragment(ctx *Context, frag *layout.Fragment, position layout.Point, blockBg color.Color, parentAlpha float32) {
	if frag == nil {
		return
	}
	defer ctx.Begin("Paint:paintFragment")()

	isTextNode := false
	if frag.Node != nil && frag.Node.LogicalNode() != nil {
		if frag.Node.LogicalNode().Kind() == dom.KindText {
			isTextNode = true
		}
	}

	var s *style.Computed
	if frag.Node != nil {
		s = computedStyle(frag.Node)
	}

	alpha := parentAlpha
	blendMode := style.BlendNormal
	if isTextNode {
		cur, _ := frag.ParentNode.(render.Object)
		if cur == nil {
			if ro, ok := frag.Node.(render.Object); ok && ro != nil {
				cur = ro.Parent()
			}
		}
		for ; cur != nil; cur = cur.Parent() {
			cs := computedStyle(cur)
			if cs == nil {
				break
			}
			if cs.Display != style.DisplayInline {
				if blendMode == style.BlendNormal && cs.MixBlendMode != style.BlendNormal && isTransparent(cs.Background) {
					blendMode = cs.MixBlendMode
				}
				break
			}
			alpha *= clamp01(cs.Opacity)
			if blendMode == style.BlendNormal && cs.MixBlendMode != style.BlendNormal {
				blendMode = cs.MixBlendMode
			}
		}
	} else if s != nil && !frag.IsLineBox {
		alpha *= clamp01(s.Opacity)
		blendMode = s.MixBlendMode
		if ro, ok := frag.Node.(render.Object); ok && ro != nil {
			for cur := ro.Parent(); cur != nil; cur = cur.Parent() {
				cs := computedStyle(cur)
				if cs == nil || cs.Display != style.DisplayInline {
					break
				}
				alpha *= clamp01(cs.Opacity)
			}
		}
	}
	if alpha <= 0 {
		return
	}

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

	// 0b. Apply backdrop-filter to existing backdrop cells before painting self.
	if !isTextNode && !frag.IsLineBox && s != nil && s.BackdropFilter != nil && !s.BackdropFilter.IsZero() {
		visibleRect := fragRect.Intersect(clip)
		if visibleRect.Size.Width > 0 && visibleRect.Size.Height > 0 {
			m := s.BackdropFilter.Matrix()
			if alpha < 1 {
				m = lerpMatrix(blend.Identity(), m, alpha)
			}
			p.applyBackdropFilterRect(visibleRect, m)
		}
	}

	currentBlockBg := blockBg
	var effectiveBg color.Color
	hasBg := false
	if !isTextNode && s != nil && s.Background != nil && !isTransparent(s.Background) {
		effectiveBg = s.Background
		if alpha < 1 {
			effectiveBg = scaleColorAlpha(effectiveBg, alpha)
		}
		if !isTransparent(effectiveBg) {
			hasBg = true
			currentBlockBg = effectiveBg
		}
	}

	// 1. Draw self (background and border).
	if !isTextNode && s != nil {
		if blendMode == style.BlendNormal {
			if mask := frag.SuppressedBorders; mask != 0 {
				p.paintSuppressedBox(fragRect, s, mask, alpha, blend.Normal)
			} else {
				hasBorder := s.Border.Edges.Top || s.Border.Edges.Bottom || s.Border.Edges.Left || s.Border.Edges.Right
				if hasBg {
					p.fillRect(fragRect, " ", color.Transparent, effectiveBg)
				}
				if hasBorder {
					p.drawBorder(fragRect, s.Border, color.Transparent, alpha, blend.Normal)
				}
			}
		} else {
			mode := blend.Mode(blendMode)
			if mask := frag.SuppressedBorders; mask != 0 {
				p.paintSuppressedBox(fragRect, s, mask, alpha, mode)
			} else {
				hasBorder := s.Border.Edges.Top || s.Border.Edges.Bottom || s.Border.Edges.Left || s.Border.Edges.Right
				if hasBg {
					p.fillRectBlended(fragRect, " ", color.Transparent, effectiveBg, mode)
				}
				if hasBorder {
					p.drawBorder(fragRect, s.Border, color.Transparent, alpha, mode)
				}
			}
		}
	}

	// 2. Render text clusters for THIS fragment.
	if len(frag.Text) > 0 {
		fg, bg, attrs := p.getInheritedStyle(frag)
		if alpha < 1 {
			fg = scaleColorAlpha(fg, alpha)
			if bg != nil && !isTransparent(bg) {
				bg = scaleColorAlpha(bg, alpha)
			}
		}
		textBg := bg
		if colorsEqual(bg, blockBg) {
			textBg = color.Transparent
		}

		currentX := origin.X
		if blendMode == style.BlendNormal {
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
		} else {
			mode := blend.Mode(blendMode)
			for _, cluster := range frag.Text {
				if cluster.BreakClass == layout.BreakMandatory {
					continue
				}
				cellWidth := int(cluster.Advance)
				content := unsafe.String(unsafe.SliceData(cluster.Bytes), len(cluster.Bytes))
				if content == "\t" {
					for w := range cellWidth {
						p.setCellBlended(currentX+w, origin.Y, Cell{
							Cell: backend.Cell{
								Content: " ",
								Width:   1,
								Fg:      fg,
								Bg:      textBg,
								Style:   attrs,
							},
						}, mode)
					}
				} else {
					p.setCellBlended(currentX, origin.Y, Cell{
						Cell: backend.Cell{
							Content: content,
							Width:   cellWidth,
							Fg:      fg,
							Bg:      textBg,
							Style:   attrs,
						},
					}, mode)
				}
				currentX += cellWidth
			}
		}
	}

	// 3. Compute child clip stack based on this fragment's overflow style.
	p.pushChildClip(frag, origin, size)

	// 4. Handle Scroll translation (ADR-012).
	scrollX, scrollY := 0, 0
	if frag.Node != nil {
		if el, ok := frag.Node.LogicalNode().(dom.Element); ok {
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
		p.paintFragment(ctx, childLink.Fragment, childOrigin, currentBlockBg, alpha)
	}

	// Pop child clip.
	p.popClip()

	// 7. Paint scrollbars OVER children (Task 36)
	// Scrollbars are painted after popping the content clip so they can sit
	// on the edge of the content area without being clipped by it. They are
	// still clipped by the fragment's own clip (pushed at the start).
	p.paintScrollbars(frag, origin, size, alpha, blend.Mode(blendMode))
}

func (p *PaintEngine) paintSuppressedBox(fragRect geom.CellRect, s *style.Computed, mask layout.EdgeMask, alpha float32, mode blend.Mode) {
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
		bg := s.Background
		if alpha < 1 {
			bg = scaleColorAlpha(bg, alpha)
		}
		if !isTransparent(bg) {
			if mode == blend.Normal {
				p.fillRect(drawRect, " ", color.Transparent, bg)
			} else {
				p.fillRectBlended(drawRect, " ", color.Transparent, bg, mode)
			}
		}
	}
	if effectiveBorder.Edges.Top || effectiveBorder.Edges.Bottom || effectiveBorder.Edges.Left || effectiveBorder.Edges.Right {
		p.drawBorder(borderRect, effectiveBorder, color.Transparent, alpha, mode)
	}
}

func (p *PaintEngine) paintScrollbars(frag *layout.Fragment, origin geom.CellPoint, size geom.CellSize, alpha float32, mode blend.Mode) {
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
	if trackFG == nil || style.IsTerminalDefault(trackFG) {
		trackFG = p.defaultFg()
	}
	baseThumbFG := sb.ThumbColor.UnwrapOr(s.Foreground)
	if baseThumbFG == nil || style.IsTerminalDefault(baseThumbFG) {
		baseThumbFG = p.defaultFg()
	}
	if alpha < 1 {
		trackFG = scaleColorAlpha(trackFG, alpha)
		baseThumbFG = scaleColorAlpha(baseThumbFG, alpha)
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
			if c, ok := sb.ThumbActiveColor.Get(); ok && c != nil && !style.IsTerminalDefault(c) {
				if alpha < 1 {
					c = scaleColorAlpha(c, alpha)
				}
				return c, 0
			}
			if c, ok := sb.ThumbHoverColor.Get(); ok && c != nil && !style.IsTerminalDefault(c) {
				if alpha < 1 {
					c = scaleColorAlpha(c, alpha)
				}
				return c, 0
			}
			return baseThumbFG, AttrBold
		}
		if isHovered {
			if c, ok := sb.ThumbHoverColor.Get(); ok && c != nil && !style.IsTerminalDefault(c) {
				if alpha < 1 {
					c = scaleColorAlpha(c, alpha)
				}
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
			p.setCellMode(trackX, trackYStart+i, Cell{
				Cell: backend.Cell{
					Content: trackGlyph,
					Width:   1,
					Fg:      trackFG,
					Bg:      bg,
				},
			}, mode)
		}

		thumbGlyph := string(sb.ThumbGlyph.UnwrapOr(style.DefaultScrollbarThumbVertical))
		thumbFG, thumbAttrs := resolveThumbStyle(shared.ScrollbarAxisY)
		for i := range bars.Y.ThumbLength {
			p.setCellMode(trackX, bars.Y.Thumb.Origin.Y+i, Cell{
				Cell: backend.Cell{
					Content: thumbGlyph,
					Width:   1,
					Fg:      thumbFG,
					Bg:      bg,
					Style:   thumbAttrs,
				},
			}, mode)
		}
	}

	// Horizontal Scrollbar
	if bars.HasX {
		trackGlyph := string(sb.TrackGlyph.UnwrapOr(style.DefaultScrollbarTrackHorizontal))
		trackY := bars.X.Track.Origin.Y
		trackXStart := bars.X.Track.Origin.X
		for i := range bars.X.TrackLength {
			p.setCellMode(trackXStart+i, trackY, Cell{
				Cell: backend.Cell{
					Content: trackGlyph,
					Width:   1,
					Fg:      trackFG,
					Bg:      bg,
				},
			}, mode)
		}

		thumbGlyph := string(sb.ThumbGlyph.UnwrapOr(style.DefaultScrollbarThumbHorizontal))
		thumbFG, thumbAttrs := resolveThumbStyle(shared.ScrollbarAxisX)
		for i := range bars.X.ThumbLength {
			p.setCellMode(bars.X.Thumb.Origin.X+i, trackY, Cell{
				Cell: backend.Cell{
					Content: thumbGlyph,
					Width:   1,
					Fg:      thumbFG,
					Bg:      bg,
					Style:   thumbAttrs,
				},
			}, mode)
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

	if rgba1, ok1 := c1.(color.RGBA); ok1 {
		if rgba2, ok2 := c2.(color.RGBA); ok2 {
			return rgba1 == rgba2
		}
	}
	if nrgba1, ok1 := c1.(color.NRGBA); ok1 {
		if nrgba2, ok2 := c2.(color.NRGBA); ok2 {
			return nrgba1 == nrgba2
		}
	}

	if style.IsTerminalDefault(c1) != style.IsTerminalDefault(c2) {
		return false
	}
	if style.IsTerminalDefault(c1) {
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

	if isTranslucent(bg) {
		p.scrimRect(visibleRect, bg)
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

func (p *PaintEngine) scrimRect(visibleRect geom.CellRect, bg color.Color) {
	if blender, ok := p.rootSurface.(interface{ BlendBackdrop(int, int, color.Color) }); ok {
		for y := 0; y < visibleRect.Size.Height; y++ {
			absY := visibleRect.Origin.Y + y
			for x := 0; x < visibleRect.Size.Width; x++ {
				blender.BlendBackdrop(visibleRect.Origin.X+x, absY, bg)
			}
		}
		return
	}
	for y := 0; y < visibleRect.Size.Height; y++ {
		absY := visibleRect.Origin.Y + y
		for x := 0; x < visibleRect.Size.Width; x++ {
			absX := visibleRect.Origin.X + x
			existing := p.rootSurface.CellAt(absX, absY)
			existing.Bg = bg
			p.rootSurface.Set(absX, absY, existing)
		}
	}
}

func (p *PaintEngine) fillRectBlended(r geom.CellRect, content string, fg, bg color.Color, mode blend.Mode) {
	clip := p.clipStack[len(p.clipStack)-1]
	visibleRect := r.Intersect(clip)
	if visibleRect.Size.Width <= 0 || visibleRect.Size.Height <= 0 {
		return
	}

	if isTranslucent(bg) {
		p.scrimRectBlended(visibleRect, bg, mode)
		return
	}

	for y := 0; y < visibleRect.Size.Height; y++ {
		for x := 0; x < visibleRect.Size.Width; x++ {
			p.setCellBlended(visibleRect.Origin.X+x, visibleRect.Origin.Y+y, Cell{
				Cell: backend.Cell{
					Content: content,
					Width:   1,
					Fg:      fg,
					Bg:      bg,
				},
			}, mode)
		}
	}
}

func (p *PaintEngine) scrimRectBlended(visibleRect geom.CellRect, bg color.Color, mode blend.Mode) {
	if blender, ok := p.rootSurface.(interface {
		BlendBackdropMode(int, int, color.Color, blend.Mode)
	}); ok {
		for y := 0; y < visibleRect.Size.Height; y++ {
			absY := visibleRect.Origin.Y + y
			for x := 0; x < visibleRect.Size.Width; x++ {
				blender.BlendBackdropMode(visibleRect.Origin.X+x, absY, bg, mode)
			}
		}
		return
	}
	srcBg := toNRGBA(bg)
	for y := 0; y < visibleRect.Size.Height; y++ {
		absY := visibleRect.Origin.Y + y
		for x := 0; x < visibleRect.Size.Width; x++ {
			absX := visibleRect.Origin.X + x
			existing := p.rootSurface.CellAt(absX, absY)
			dstBg := toNRGBA(existing.Bg)
			if dstBg.A == 0 {
				def := p.defaultBg()
				dstBg = color.NRGBA{R: def.R, G: def.G, B: def.B, A: 255}
			}
			existing.Bg = nrgbaToColor(blend.BlendNRGBA(dstBg, srcBg, mode))
			p.rootSurface.Set(absX, absY, existing)
		}
	}
}

func (p *PaintEngine) applyBackdropFilterRect(visibleRect geom.CellRect, m blend.Matrix) {
	if filterer, ok := p.rootSurface.(interface {
		ApplyBackdropFilter(int, int, blend.Matrix)
	}); ok {
		for y := 0; y < visibleRect.Size.Height; y++ {
			absY := visibleRect.Origin.Y + y
			for x := 0; x < visibleRect.Size.Width; x++ {
				filterer.ApplyBackdropFilter(visibleRect.Origin.X+x, absY, m)
			}
		}
		return
	}
	for y := 0; y < visibleRect.Size.Height; y++ {
		absY := visibleRect.Origin.Y + y
		for x := 0; x < visibleRect.Size.Width; x++ {
			absX := visibleRect.Origin.X + x
			existing := p.rootSurface.CellAt(absX, absY)
			bgNRGBA := toNRGBA(existing.Bg)
			if bgNRGBA.A == 0 {
				def := p.defaultBg()
				bgNRGBA = color.NRGBA{R: def.R, G: def.G, B: def.B, A: 255}
			}
			existing.Bg = nrgbaToColor(m.ApplyNRGBA(bgNRGBA))
			if hasVisibleGlyph(existing) {
				fg := existing.Fg
				if fg == nil || style.IsTerminalDefault(fg) {
					fg = p.defaultFg()
				}
				if !isTransparent(fg) {
					existing.Fg = nrgbaToColor(m.ApplyNRGBA(toNRGBA(fg)))
				}
			}
			p.rootSurface.Set(absX, absY, existing)
		}
	}
}

func lerpMatrix(a, b blend.Matrix, t float32) blend.Matrix {
	inv := 1 - t
	var out blend.Matrix
	for i := range out {
		out[i] = a[i]*inv + b[i]*t
	}
	return out
}

func (p *PaintEngine) resolveBorderColor(c color.Color, alpha float32) color.Color {
	if c == nil || style.IsTerminalDefault(c) {
		c = p.defaultFg()
	}
	if alpha < 1 {
		return scaleColorAlpha(c, alpha)
	}
	return c
}

func (p *PaintEngine) drawBorder(r geom.CellRect, border style.Border, bg color.Color, alpha float32, mode blend.Mode) {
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
		case style.BorderCustom:
			return BorderCustom
		default:
			return BorderSingle
		}
	}

	// Draw Edges
	if border.Edges.Top && y >= clip.Origin.Y && y < clip.Origin.Y+clip.Size.Height {
		glyphs := getGlyphs(border.Styles.Top)
		bs := mapStyle(border.Styles.Top)
		c := p.resolveBorderColor(border.Colors.Top, alpha)
		xStart := max(x, clip.Origin.X)
		xEnd := min(x+width, clip.Origin.X+clip.Size.Width)
		for cx := xStart; cx < xEnd; cx++ {
			p.setCellMode(cx, y, Cell{
				Cell: backend.Cell{
					Content: glyphs.H,
					Width:   1,
					Fg:      c,
					Bg:      bg,
				},
				BorderStyle: bs,
			}, mode)
		}
	}
	if border.Edges.Bottom {
		bottomY := y + height - 1
		if bottomY >= clip.Origin.Y && bottomY < clip.Origin.Y+clip.Size.Height {
			glyphs := getGlyphs(border.Styles.Bottom)
			bs := mapStyle(border.Styles.Bottom)
			c := p.resolveBorderColor(border.Colors.Bottom, alpha)
			xStart := max(x, clip.Origin.X)
			xEnd := min(x+width, clip.Origin.X+clip.Size.Width)
			for cx := xStart; cx < xEnd; cx++ {
				p.setCellMode(cx, bottomY, Cell{
					Cell: backend.Cell{
						Content: glyphs.H,
						Width:   1,
						Fg:      c,
						Bg:      bg,
					},
					BorderStyle: bs,
				}, mode)
			}
		}
	}
	if border.Edges.Left && x >= clip.Origin.X && x < clip.Origin.X+clip.Size.Width {
		glyphs := getGlyphs(border.Styles.Left)
		bs := mapStyle(border.Styles.Left)
		c := p.resolveBorderColor(border.Colors.Left, alpha)
		yStart := max(y, clip.Origin.Y)
		yEnd := min(y+height, clip.Origin.Y+clip.Size.Height)
		for cy := yStart; cy < yEnd; cy++ {
			p.setCellMode(x, cy, Cell{
				Cell: backend.Cell{
					Content: glyphs.V,
					Width:   1,
					Fg:      c,
					Bg:      bg,
				},
				BorderStyle: bs,
			}, mode)
		}
	}
	if border.Edges.Right {
		rightX := x + width - 1
		if rightX >= clip.Origin.X && rightX < clip.Origin.X+clip.Size.Width {
			glyphs := getGlyphs(border.Styles.Right)
			bs := mapStyle(border.Styles.Right)
			c := p.resolveBorderColor(border.Colors.Right, alpha)
			yStart := max(y, clip.Origin.Y)
			yEnd := min(y+height, clip.Origin.Y+clip.Size.Height)
			for cy := yStart; cy < yEnd; cy++ {
				p.setCellMode(rightX, cy, Cell{
					Cell: backend.Cell{
						Content: glyphs.V,
						Width:   1,
						Fg:      c,
						Bg:      bg,
					},
					BorderStyle: bs,
				}, mode)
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
		c := p.resolveBorderColor(border.Colors.Top, alpha)
		p.setCellMode(x, y, Cell{
			Cell: backend.Cell{
				Content: glyph,
				Width:   1,
				Fg:      c,
				Bg:      bg,
			},
			BorderStyle: bs,
		}, mode)
	}
	// Top-Right
	if border.Edges.Top && border.Edges.Right {
		glyph := border.Glyphs.EffectiveTR()
		if glyph == "" {
			glyph = getGlyphs(border.Styles.Top).TR
		}
		bs := mapStyle(border.Styles.Top)
		c := p.resolveBorderColor(border.Colors.Top, alpha)
		p.setCellMode(x+width-1, y, Cell{
			Cell: backend.Cell{
				Content: glyph,
				Width:   1,
				Fg:      c,
				Bg:      bg,
			},
			BorderStyle: bs,
		}, mode)
	}
	// Bottom-Left
	if border.Edges.Bottom && border.Edges.Left {
		glyph := border.Glyphs.EffectiveBL()
		if glyph == "" {
			glyph = getGlyphs(border.Styles.Bottom).BL
		}
		bs := mapStyle(border.Styles.Bottom)
		c := p.resolveBorderColor(border.Colors.Bottom, alpha)
		p.setCellMode(x, y+height-1, Cell{
			Cell: backend.Cell{
				Content: glyph,
				Width:   1,
				Fg:      c,
				Bg:      bg,
			},
			BorderStyle: bs,
		}, mode)
	}
	// Bottom-Right
	if border.Edges.Bottom && border.Edges.Right {
		glyph := border.Glyphs.EffectiveBR()
		if glyph == "" {
			glyph = getGlyphs(border.Styles.Bottom).BR
		}
		bs := mapStyle(border.Styles.Bottom)
		c := p.resolveBorderColor(border.Colors.Bottom, alpha)
		p.setCellMode(x+width-1, y+height-1, Cell{
			Cell: backend.Cell{
				Content: glyph,
				Width:   1,
				Fg:      c,
				Bg:      bg,
			},
			BorderStyle: bs,
		}, mode)
	}
}

func (p *PaintEngine) defaultFg() color.Color {
	if provider, ok := p.rootSurface.(interface{ DefaultFg() color.RGBA }); ok {
		fg := provider.DefaultFg()
		switch fg {
		case defaultDarkFg:
			return defaultDarkFgColor
		case defaultLightFg:
			return defaultLightFgColor
		default:
			return fg
		}
	}
	return defaultDarkFgColor
}

func (p *PaintEngine) defaultBg() color.RGBA {
	if provider, ok := p.rootSurface.(interface{ DefaultBg() color.RGBA }); ok {
		return provider.DefaultBg()
	}
	return defaultDarkBg
}

func (p *PaintEngine) getInheritedStyle(frag *layout.Fragment) (fg, bg color.Color, attrs backend.CellStyle) {
	// Default values
	fg = p.defaultFg()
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
	if nrgba, ok := c.(color.NRGBA); ok {
		return nrgba.A == 0
	}

	_, _, _, a := c.RGBA()
	return a == 0
}

func isTranslucent(c color.Color) bool {
	if c == nil || c == color.Transparent || style.IsTerminalDefault(c) {
		return false
	}
	if rgba, ok := c.(color.RGBA); ok {
		return rgba.A > 0 && rgba.A < 255
	}
	if nrgba, ok := c.(color.NRGBA); ok {
		return nrgba.A > 0 && nrgba.A < 255
	}
	n := toNRGBA(c)
	return n.A > 0 && n.A < 255
}

func clamp01(v float32) float32 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func scaleColorAlpha(c color.Color, alpha float32) color.Color {
	if alpha >= 1 || c == nil || style.IsTerminalDefault(c) {
		return c
	}
	if alpha <= 0 {
		return color.Transparent
	}
	if rgba, ok := c.(color.RGBA); ok && rgba.A == 255 {
		a := uint8(float32(255)*alpha + 0.5)
		if a == 0 {
			return color.Transparent
		}
		return color.NRGBA{R: rgba.R, G: rgba.G, B: rgba.B, A: a}
	}
	n := toNRGBA(c)
	if n.A == 0 {
		return color.Transparent
	}
	a := uint8(float32(n.A)*alpha + 0.5)
	if a == 0 {
		return color.Transparent
	}
	return color.NRGBA{R: n.R, G: n.G, B: n.B, A: a}
}

func computedStyle(node layout.Node) *style.Computed {
	if provider, ok := node.(interface{ Computed() any }); ok {
		c, _ := provider.Computed().(*style.Computed)
		return c
	}
	return nil
}
