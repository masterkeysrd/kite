package paint

import (
	"image"
	"math"
	"slices"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/engine"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/gfx/text"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
)

const atlasPageSize = 2048

type clippedLeaf struct {
	line        *text.ShapedLine
	origin      geom.Point
	clip        geom.Rect
	scale, size float32
}

type animEpoch struct {
	anim  *style.Animation
	start time.Time
}

// Painter records a fragment tree into a scene.
type Painter struct {
	backgrounds          map[render.Object]backend.Color
	clipped, nextClipped map[clippedLeaf]struct{}
	animEpochs           map[render.Object]animEpoch
	Scene                *Scene
	rasters              *RasterCache
	defined              map[backend.TextureID]struct{}
	Fonts                *text.FontRegistry
	batch                []backend.Glyph
	shaper               *text.Shaper
	maskText             bool
	selection            []SelectionRect
	selectionDrawn       []bool
	outlines             []pendingOutline
	tableBorders         []tableBorder
	borderScopes         []borderScope
	borderScope          int
	cleanups             []boxCleanup
	surf                 backend.Surface
	sceneTransparency    float32
	canvas               backend.Color
	spreadRoot           render.Object

	// CaretHidden suppresses the text input caret for the blink's off phase.
	CaretHidden bool
	// DebugXRay overlays translucent margin, padding, and content bounds on
	// painted boxes for DevTools visual layout inspection.
	DebugXRay bool
	// DebugGrid draws a translucent alignment grid across the viewport every
	// DebugGrid logical pixels when > 0.
	DebugGrid float32
	// HighlightTarget isolates a single render object for DevTools box-model
	// highlighting and full-viewport edge alignment guides.
	HighlightTarget render.Object
	highlightBounds geom.Rect
	highlightStyle  style.Computed
	highlightFound  bool
	// HoveredScrollbar and ActiveScrollbar identify the scrollbar part currently
	// under the pointer or being dragged so its thumb renders hover/active tints.
	HoveredScrollbar ScrollbarTarget
	ActiveScrollbar  ScrollbarTarget
	// Now is the current frame timestamp used by paint-driven animations.
	Now time.Time
	// HasActiveAnimation reports whether the last Paint call drew any visible
	// element with an active declarative style animation. Offscreen elements are
	// culled and do not set this flag.
	HasActiveAnimation bool

	paintedOnce      bool
	transformSubtree map[render.Object]struct{}
}

func New(fonts *text.FontRegistry) *Painter {
	return NewShared(fonts, nil)
}

// NewShared creates a window painter sharing immutable rasters with its app.
func NewShared(fonts *text.FontRegistry, cache *RasterCache) *Painter {
	if cache == nil {
		cache = new(RasterCache)
	}
	return &Painter{
		Scene:   newScene(),
		rasters: cache,
		defined: make(map[backend.TextureID]struct{}, 32),
		Fonts:   fonts,
	}
}

// SetSceneTransparency sets how see-through the whole painted scene is: the
// painter draws the document and its overlays through one root layer with this
// transparency. Values outside [0, 1] are clamped and NaN is 0 (fully
// visible). The engine uses it as the client-side whole-window fade when the OS
// cannot apply transparency natively.
func (p *Painter) SetSceneTransparency(t float32) {
	if t != t {
		t = 0
	}
	p.sceneTransparency = max(0, min(t, 1))
}

// SceneTransparency returns the transparency of the root layer; 0 means the
// scene is drawn without one.
func (p *Painter) SceneTransparency() float32 { return p.sceneTransparency }

// SetCanvasColor sets the theme's canvas color, the first thing every frame
// paints, under the root box and the overlays. Frames start fully transparent
// and the backend never fills them, so an opaque window sets the theme color
// and a see-through window sets a transparent one and paints only what the
// document draws.
//
// Like a CSS canvas, the root element's background then spreads over the whole
// frame, over this color; the root box does not paint it a second time.
func (p *Painter) SetCanvasColor(c backend.Color) { p.canvas = c }

// CanvasColor returns the color of the canvas.
func (p *Painter) CanvasColor() backend.Color { return p.canvas }

// ScrollbarTarget identifies the scrollbar axis and part currently hovered or active.
type ScrollbarTarget = engine.ScrollbarTarget

// HasAnyTransform reports whether the last painted frame contained any
// transformed node (or has not painted yet).
func (p *Painter) HasAnyTransform() bool {
	return !p.paintedOnce || len(p.transformSubtree) > 0
}

// CanPruneHitTest reports whether a render object and its descendants had no
// paint-time transforms in the last painted frame and may safely prune
// hit-tests outside its own border-box.
func (p *Painter) CanPruneHitTest(ro render.Object) bool {
	if !p.paintedOnce {
		return false
	}
	if len(p.transformSubtree) == 0 {
		return true
	}
	_, has := p.transformSubtree[ro]
	return !has
}

// SelectionRect is a resolved text-selection highlight in logical pixels.
type SelectionRect struct {
	Rect geom.Rect
	Bg   backend.Color
}

// TrackBackgrounds enables test-only fill recording before the first frame.
func (p *Painter) TrackBackgrounds() { p.backgrounds = make(map[render.Object]backend.Color) }

// Background returns the last painted fill on the document loop.
func (p *Painter) Background(ro render.Object) backend.Color { return p.backgrounds[ro] }

func (p *Painter) recordBackground(ro render.Object, c backend.Color) {
	if p.backgrounds != nil && c.A > 0 {
		p.backgrounds[ro] = c
	}
}

// Paint records one frame on the document loop.
func (p *Painter) Paint(tree *render.RenderView, selection []SelectionRect) {
	clear(p.backgrounds)
	p.HasActiveAnimation = false
	p.highlightFound = false
	p.paintedOnce = true
	clear(p.transformSubtree)
	p.cleanups = p.cleanups[:0]
	p.clipped, p.nextClipped = p.nextClipped, p.clipped
	clear(p.nextClipped)
	p.selection = selection
	p.selectionDrawn = slices.Grow(p.selectionDrawn[:0], len(selection))[:len(selection)]
	clear(p.selectionDrawn)
	frame := p.Scene.surface()
	p.surf = frame
	if p.sceneTransparency > 0 {
		p.surf = frame.Layer(backend.LayerOptions{Transparency: p.sceneTransparency})
	}
	root, rootStyle := canvasRoot(tree)
	p.spreadRoot = root
	coversCanvas := rootStyle != nil && rootStyle.Animation == nil &&
		rootStyle.Background.A == 255
	if !p.canvas.IsTransparent() && !coversCanvas {
		p.surf.DrawRect(backend.Rect{
			Bounds:     geom.Rect{Size: p.Scene.Viewport()},
			Background: p.canvas,
		})
	}
	p.fragment(tree.Fragment(), geom.Point{}, nil)
	p.spreadRoot = nil
	p.flushOutlines(0)
	for _, o := range tree.Overlays() {
		p.fragment(o.Fragment(), point(o.Offset()), nil)
		p.flushOutlines(0)
	}
	p.dragGhost(tree)
	p.surf = frame
	// Highlights normally paint inside text(), under the glyphs they cover so
	// selected text keeps its own color. Any rect that matched no text
	// fragment paints last; ResolveSelection has already clipped each rect to
	// its scroll container's viewport.
	for i, s := range selection {
		if !p.selectionDrawn[i] {
			p.drawSelection(s)
		}
	}
	p.selection = nil
	if p.DebugGrid > 0 {
		p.drawGrid(p.DebugGrid)
	}
	if p.highlightFound {
		p.drawHighlight(p.highlightBounds, &p.highlightStyle)
	}
	p.pruneAnimations(tree)
}

// dragGhost paints the floating drag preview above the overlays. The preview
// is the fragment of an element that already exists in the tree, drawn at the
// ghost origin inside one opacity layer, so moving it costs no layout.
func (p *Painter) dragGhost(tree *render.RenderView) {
	ro, origin, opacity, ok := tree.DragGhost()
	if !ok {
		return
	}

	frag := ro.Fragment()
	if frag == nil {
		return
	}

	selection := p.selection
	p.selection = nil

	layer := p.beginLayer(backend.LayerOptions{
		Transparency: 1 - min(max(opacity, 0), 1),
	})
	p.fragment(frag, point(origin), ro.Parent())
	p.closeLayer(layer)
	p.flushOutlines(0)

	p.selection = selection
}

// canvasRoot returns the root element, the first box under the view, and its
// style. Its background spreads over the whole canvas.
func canvasRoot(tree *render.RenderView) (render.Object, *style.Computed) {
	frag := tree.Fragment()
	if frag == nil {
		return nil, nil
	}
	for _, link := range frag.Children {
		f := link.Fragment
		if f == nil || len(f.Text) > 0 || f.IsLineBox {
			continue
		}
		ro, _ := f.Node.(render.Object)
		if ro == nil {
			continue
		}
		if c, ok := ro.Computed().(*style.Computed); ok && c != nil {
			return ro, c
		}
	}
	return nil, nil
}

func isRenderAttached(ro render.Object, tree *render.RenderView) bool {
	if ro == nil || tree == nil {
		return false
	}
	cur := ro
	for cur.Parent() != nil {
		cur = cur.Parent()
	}
	if cur == tree {
		return true
	}
	return slices.Contains(tree.Overlays(), cur)
}

func (p *Painter) pruneAnimations(tree *render.RenderView) {
	for ro, ep := range p.animEpochs {
		if !isRenderAttached(ro, tree) {
			delete(p.animEpochs, ro)
			continue
		}
		if c, ok := ro.Computed().(*style.Computed); !ok || c == nil || c.Animation != ep.anim {
			delete(p.animEpochs, ro)
		}
	}
}

type tableBorder struct {
	quad  backend.Rect
	scope int
}

type borderScope struct {
	parent int
	surf   backend.Surface
	layer  backend.LayerOptions
	clip   geom.Rect
	radii  backend.CornerRadii
}

func (p *Painter) pushBorderScope(s borderScope) {
	s.parent = p.borderScope
	p.borderScopes = append(p.borderScopes, s)
	p.borderScope = len(p.borderScopes)
}

func (p *Painter) borderSurface(id int) backend.Surface {
	s := &p.borderScopes[id-1]
	if s.surf == nil {
		parent := p.borderSurface(s.parent)
		if s.layer != (backend.LayerOptions{}) {
			s.surf = parent.Layer(s.layer)
		} else {
			s.surf = parent.Clip(s.clip, s.radii)
		}
	}
	return s.surf
}

func (p *Painter) flushTableBorders(first, scopes int) {
	for _, border := range p.tableBorders[first:] {
		p.drawQuadOn(p.borderSurface(border.scope), border.quad)
	}
	p.tableBorders = p.tableBorders[:first]
	clear(p.borderScopes[scopes:])
	p.borderScopes = p.borderScopes[:scopes]
}

// pendingOutline is an outline waiting for the rest of its root to paint.
type pendingOutline struct {
	quad backend.Rect
	surf backend.Surface
}

// queueOutline records the outline of a box so it can paint above the box's
// neighbors, as browsers do, while keeping the clip of the box's ancestors.
// The ring lies outside the border edge and follows the border's corner radii.
// It waits for the end of the layer that holds the box, or of the root, like
// the outline step of a CSS stacking context.
//
// A flush ring (no offset) shares its inner edge with the box's outer edge. Both
// edges are anti-aliased along rounded corners and are composited separately, so
// the page behind them would show through as a light sliver where each covers
// about half a pixel. The ring is therefore widened half a device pixel inward,
// under the box's edge, which it paints over.
func (p *Painter) queueOutline(o style.Outline, bounds geom.Rect, radii backend.CornerRadii) {
	grow := o.Offset + o.Width
	if o.Width <= 0 || grow <= 0 || o.Color.IsTransparent() {
		return
	}
	var overlap float32
	if scale := p.Scene.ScaleFactor(); o.Offset == 0 && scale > 0 {
		overlap = min(0.5/scale, o.Width)
	}
	expand := func(r float32) float32 {
		if r <= 0 {
			return 0
		}
		return r + grow
	}
	pending := pendingOutline{quad: backend.Rect{
		Bounds: rect(
			bounds.Origin.X-grow,
			bounds.Origin.Y-grow,
			bounds.Size.Width+2*grow,
			bounds.Size.Height+2*grow,
		),
		BorderWidths: backend.UniformBorder(o.Width + overlap),
		BorderColor:  color(o.Color),
		CornerRadii: backend.CornerRadii{
			TopLeft:     expand(radii.TopLeft),
			TopRight:    expand(radii.TopRight),
			BottomLeft:  expand(radii.BottomLeft),
			BottomRight: expand(radii.BottomRight),
		},
	}, surf: p.surf}
	p.outlines = append(p.outlines, pending)
}

// flushOutlines paints the outlines queued since mark. Each one is drawn
// through the surface that held its box, so a ring never escapes a scroll
// container.
func (p *Painter) flushOutlines(mark int) {
	for _, o := range p.outlines[mark:] {
		p.drawQuadOn(o.surf, o.quad)
	}
	clear(p.outlines[mark:])
	p.outlines = p.outlines[:mark]
}

func (p *Painter) drawSelection(s SelectionRect) {
	if s.Rect.Size.Width <= 0 || s.Rect.Size.Height <= 0 {
		return
	}
	p.drawQuad(backend.Rect{Bounds: s.Rect, Background: s.Bg})
}

// drawSelectionUnder paints the highlights that belong to the text fragment of
// size (w, h) at o. Selection rects are cut from text fragments, so each one
// shares its fragment's top edge and lies within its horizontal extent.
func (p *Painter) drawSelectionUnder(o geom.Point, w, h float32) {
	const eps = 0.05
	for i, s := range p.selection {
		r := s.Rect
		if p.selectionDrawn[i] ||
			r.Origin.Y < o.Y-eps || r.Origin.Y > o.Y+eps ||
			r.Size.Height > h+eps ||
			r.Origin.X < o.X-eps || r.Origin.X+r.Size.Width > o.X+w+eps {
			continue
		}
		p.selectionDrawn[i] = true
		p.drawSelection(s)
	}
}

func point(o layout.Point) geom.Point {
	return geom.Point{
		X: port.UnitToPx(o.X),
		Y: port.UnitToPx(o.Y),
	}
}

func rect(x, y, w, h float32) geom.Rect {
	return geom.Rect{
		Origin: geom.Point{X: x, Y: y},
		Size:   geom.Size{Width: w, Height: h},
	}
}

func snapRect(r geom.Rect, scale float32) geom.Rect {
	if scale <= 0 {
		return r
	}
	snap := func(edge float32) float32 {
		return float32(math.Round(float64(edge*scale))) / scale
	}
	left := snap(r.Origin.X)
	top := snap(r.Origin.Y)
	right := snap(r.Origin.X + r.Size.Width)
	bottom := snap(r.Origin.Y + r.Size.Height)
	return rect(left, top, right-left, bottom-top)
}

func (p *Painter) clipDescendants(c *style.Computed, clip backend.Clip) {
	clip.Bounds = snapRect(clip.Bounds, p.Scene.ScaleFactor())
	p.surf = p.surf.Clip(clip.Bounds, clip.Radii)
	if p.borderScope != 0 && c.Display != style.DisplayTableCell {
		p.pushBorderScope(borderScope{clip: clip.Bounds, radii: clip.Radii})
	}
}

func innerBackground(q backend.Rect, c *style.Computed) backend.Rect {
	e := style.Edges(q.BorderWidths)
	if c.BackgroundClip == style.BackgroundClipContentBox {
		e.Left += c.Padding.Left
		e.Right += c.Padding.Right
		e.Top += c.Padding.Top
		e.Bottom += c.Padding.Bottom
	}
	return backend.Rect{
		Bounds: rect(
			q.Bounds.Origin.X+e.Left,
			q.Bounds.Origin.Y+e.Top,
			max(0, q.Bounds.Size.Width-e.Left-e.Right),
			max(0, q.Bounds.Size.Height-e.Top-e.Bottom),
		),
		CornerRadii: port.InsetRadii(q.CornerRadii, e),
		Background:  q.Background,
	}
}

func tableBackground(r geom.Rect, b backend.BorderWidths, edges layout.EdgeMask) geom.Rect {
	if edges&layout.EdgeLeft != 0 {
		r.Origin.X += b.Left / 2
		r.Size.Width -= b.Left / 2
	}
	if edges&layout.EdgeRight != 0 {
		r.Size.Width -= b.Right / 2
	}
	if edges&layout.EdgeTop != 0 {
		r.Origin.Y += b.Top / 2
		r.Size.Height -= b.Top / 2
	}
	if edges&layout.EdgeBottom != 0 {
		r.Size.Height -= b.Bottom / 2
	}
	return r
}

func (p *Painter) drawQuad(quad backend.Rect) { p.drawQuadOn(p.surf, quad) }

func (p *Painter) drawQuadOn(surf backend.Surface, quad backend.Rect) {
	quad.Bounds = snapRect(quad.Bounds, p.Scene.ScaleFactor())
	surf.DrawRect(quad)
}

func (p *Painter) drawXRay(bounds geom.Rect, c *style.Computed, activeClip geom.Rect) {
	m := c.Margin
	if m.Top > 0 || m.Right > 0 || m.Bottom > 0 || m.Left > 0 {
		marginRect := rect(
			bounds.Origin.X-m.Left,
			bounds.Origin.Y-m.Top,
			bounds.Size.Width+m.Left+m.Right,
			bounds.Size.Height+m.Top+m.Bottom,
		)
		if activeClip.Overlaps(marginRect) {
			p.drawQuad(backend.Rect{
				Bounds:     marginRect,
				Background: backend.RGBA8(246, 178, 107, 45),
			})
		}
	}
	if !activeClip.Overlaps(bounds) {
		return
	}
	bw := c.Border.Widths
	pad := c.Padding
	padRect := rect(
		bounds.Origin.X+bw.Left,
		bounds.Origin.Y+bw.Top,
		max(0, bounds.Size.Width-bw.Left-bw.Right),
		max(0, bounds.Size.Height-bw.Top-bw.Bottom),
	)
	if pad.Top > 0 || pad.Right > 0 || pad.Bottom > 0 || pad.Left > 0 {
		p.drawQuad(backend.Rect{
			Bounds:     padRect,
			Background: backend.RGBA8(147, 196, 125, 45),
		})
	}
	contentRect := rect(
		padRect.Origin.X+pad.Left,
		padRect.Origin.Y+pad.Top,
		max(0, padRect.Size.Width-pad.Left-pad.Right),
		max(0, padRect.Size.Height-pad.Top-pad.Bottom),
	)
	p.drawQuad(backend.Rect{
		Bounds:       contentRect,
		Background:   backend.RGBA8(111, 168, 220, 35),
		BorderWidths: backend.UniformBorder(1),
		BorderColor:  backend.RGBA8(61, 133, 198, 180),
	})
}

func (p *Painter) drawGrid(step float32) {
	step = max(step, 4)
	vp := p.Scene.Viewport()
	if vp.Width <= 0 || vp.Height <= 0 {
		return
	}
	scale := p.Scene.ScaleFactor()
	lineW := float32(1)
	if scale > 0 {
		lineW = 1 / scale
	}
	minor := backend.RGBA8(59, 130, 246, 24)
	major := backend.RGBA8(59, 130, 246, 56)

	for i := 1; ; i++ {
		x := float32(i) * step
		if x >= vp.Width {
			break
		}
		col := minor
		if i%4 == 0 {
			col = major
		}
		p.drawQuad(backend.Rect{
			Bounds:     rect(x, 0, lineW, vp.Height),
			Background: col,
		})
	}
	for i := 1; ; i++ {
		y := float32(i) * step
		if y >= vp.Height {
			break
		}
		col := minor
		if i%4 == 0 {
			col = major
		}
		p.drawQuad(backend.Rect{
			Bounds:     rect(0, y, vp.Width, lineW),
			Background: col,
		})
	}
}

func (p *Painter) drawHighlight(bounds geom.Rect, c *style.Computed) {
	vp := p.Scene.Viewport()
	scale := p.Scene.ScaleFactor()
	lineW := float32(1)
	if scale > 0 {
		lineW = 1 / scale
	}
	guideCol := backend.RGBA8(14, 165, 233, 130)

	// Full-viewport alignment guides extending from all four border-box edges.
	p.drawQuad(backend.Rect{Bounds: rect(bounds.Origin.X, 0, lineW, vp.Height), Background: guideCol})
	p.drawQuad(backend.Rect{Bounds: rect(bounds.Origin.X+bounds.Size.Width, 0, lineW, vp.Height), Background: guideCol})
	p.drawQuad(backend.Rect{Bounds: rect(0, bounds.Origin.Y, vp.Width, lineW), Background: guideCol})
	p.drawQuad(backend.Rect{Bounds: rect(0, bounds.Origin.Y+bounds.Size.Height, vp.Width, lineW), Background: guideCol})

	// Box-model tints (margin, padding, content) + crisp highlight border.
	m := c.Margin
	if m.Top > 0 || m.Right > 0 || m.Bottom > 0 || m.Left > 0 {
		marginRect := rect(
			bounds.Origin.X-m.Left,
			bounds.Origin.Y-m.Top,
			bounds.Size.Width+m.Left+m.Right,
			bounds.Size.Height+m.Top+m.Bottom,
		)
		p.drawQuad(backend.Rect{Bounds: marginRect, Background: backend.RGBA8(246, 178, 107, 65)})
	}
	bw := c.Border.Widths
	pad := c.Padding
	padRect := rect(
		bounds.Origin.X+bw.Left,
		bounds.Origin.Y+bw.Top,
		max(0, bounds.Size.Width-bw.Left-bw.Right),
		max(0, bounds.Size.Height-bw.Top-bw.Bottom),
	)
	if pad.Top > 0 || pad.Right > 0 || pad.Bottom > 0 || pad.Left > 0 {
		p.drawQuad(backend.Rect{Bounds: padRect, Background: backend.RGBA8(147, 196, 125, 65)})
	}
	contentRect := rect(
		padRect.Origin.X+pad.Left,
		padRect.Origin.Y+pad.Top,
		max(0, padRect.Size.Width-pad.Left-pad.Right),
		max(0, padRect.Size.Height-pad.Top-pad.Bottom),
	)
	p.drawQuad(backend.Rect{Bounds: contentRect, Background: backend.RGBA8(111, 168, 220, 55)})
	p.drawQuad(backend.Rect{
		Bounds:       bounds,
		BorderWidths: backend.UniformBorder(1),
		BorderColor:  backend.RGBA8(37, 99, 235, 220),
	})
}

func color(c style.Color) backend.Color {
	return backend.RGBA8(c.R, c.G, c.B, c.A)
}

func (p *Painter) visibleClip() geom.Rect { return p.surf.Bounds() }

// fragment paints f at o. painted is the nearest ancestor whose own box was
// painted: render objects between it and f (inline elements, which have no
// box fragment) still apply their opacity, through [Painter.openInlineLayer].
func (p *Painter) fragment(f *layout.Fragment, o geom.Point, painted render.Object) {
	if f == nil {
		return
	}
	ro, _ := f.Node.(render.Object)
	if len(f.Text) > 0 {
		if parent, ok := f.ParentNode.(render.Object); ok {
			ro = parent
		}
		if ro != nil {
			if c, ok := ro.Computed().(*style.Computed); ok {
				p.inlineText(f, o, c, ro, painted)
			}
		}
		return
	}

	var hasCleanup, skipChildren, collapsedTable bool
	var inline layerScope
	parentScope := p.borderScope
	first, scopes := len(p.tableBorders), len(p.borderScopes)
	if ro != nil && !f.IsLineBox {
		if c, ok := ro.Computed().(*style.Computed); ok {
			switch c.Display {
			case style.DisplayTable:
				collapsedTable = c.BorderCollapse == style.BorderCollapse
				p.borderScope = 0
			case style.DisplayTableHeaderGroup, style.DisplayTableRowGroup,
				style.DisplayTableFooterGroup, style.DisplayTableRow, style.DisplayTableCell:
			default:
				p.borderScope = 0
			}
			inline = p.openInlineLayer(ro.Parent(), painted)
			painted = ro
			o, hasCleanup, skipChildren = p.box(f, o, c, ro)
			if c.Display == style.DisplayTableCell {
				p.borderScope = 0
			}
		}
	}

	if !skipChildren {
		for _, child := range f.Children {
			offset := point(child.Offset)
			p.fragment(
				child.Fragment,
				geom.Point{
					X: o.X + offset.X,
					Y: o.Y + offset.Y,
				},
				painted,
			)
		}
	}
	if collapsedTable {
		p.flushTableBorders(first, scopes)
	}
	p.borderScope = parentScope
	if hasCleanup {
		idx := len(p.cleanups) - 1
		p.finishBox(&p.cleanups[idx])
		p.cleanups[idx] = boxCleanup{}
		p.cleanups = p.cleanups[:idx]
	}
	p.closeLayer(inline)
}

// inlineText paints a text run inside its inline layers, skipping the glyphs
// when the owning element is hidden.
func (p *Painter) inlineText(
	f *layout.Fragment,
	o geom.Point,
	c *style.Computed,
	ro, painted render.Object,
) {
	inline := p.openInlineLayer(ro, painted)
	if c.Visibility == style.VisibilityVisible {
		p.text(f, o, c)
	}
	p.closeLayer(inline)
}

// openInlineLayer opens one layer for the combined opacity of node and its
// ancestors up to, not including, painted. Those are inline elements without
// a box fragment of their own, so no box opened a layer for them.
func (p *Painter) openInlineLayer(node, painted render.Object) layerScope {
	opacity := float32(1)
	for ; node != nil && node != painted; node = node.Parent() {
		if c, ok := node.Computed().(*style.Computed); ok && c.Opacity == c.Opacity {
			opacity *= min(max(c.Opacity, 0), 1)
		}
	}
	if opacity >= 1 {
		return layerScope{}
	}
	return p.beginLayer(backend.LayerOptions{Transparency: 1 - opacity})
}

func (p *Painter) beginLayer(opts backend.LayerOptions) layerScope {
	scope := layerScope{open: true, prev: p.surf, mark: len(p.outlines)}
	p.surf = p.surf.Layer(opts)
	if p.borderScope != 0 {
		p.pushBorderScope(borderScope{layer: opts})
	}
	return scope
}

// layerScope is a layer a box opened for its subtree: the surface to return to
// and the outlines queued before it, which wait for the end of the layer.
type layerScope struct {
	open bool
	prev backend.Surface
	mark int
}

type boxCleanup struct {
	hasCaret bool
	hasClip  bool
	hasBars  bool
	caret    backend.Rect
	ro       render.Object
	bounds   geom.Rect
	f        *layout.Fragment
	c        *style.Computed
	x, y     float32
	maxX     float32
	maxY     float32
	unclip   backend.Surface
	barSurf  backend.Surface
	layer    layerScope
}

func (p *Painter) openLayer(c *style.Computed) layerScope {
	transparency := 1 - c.Opacity
	if c.Opacity != c.Opacity {
		transparency = 0
	}
	mode := c.MixBlendMode
	if transparency <= 0 && mode == style.BlendNormal {
		return layerScope{}
	}
	return p.beginLayer(backend.LayerOptions{
		Transparency: transparency,
		Blend:        backend.BlendMode(mode),
	})
}

func (p *Painter) closeLayer(l layerScope) {
	if !l.open {
		return
	}
	p.flushOutlines(l.mark)
	p.surf = l.prev
}

func (p *Painter) finishBox(b *boxCleanup) {
	p.maskText = false
	if b.hasCaret {
		p.drawQuad(b.caret)
	}
	if b.hasBars {
		p.surf = b.barSurf
		p.paintScrollbars(b.ro, b.f, b.c, b.bounds, b.x, b.y, b.maxX, b.maxY)
	}
	if b.hasClip {
		p.surf = b.unclip
	}
	p.closeLayer(b.layer)
}

func (p *Painter) box(
	f *layout.Fragment,
	o geom.Point,
	c *style.Computed,
	ro render.Object,
) (geom.Point, bool, bool) {
	var animActive bool
	if c.Animation != nil {
		now := p.Now
		if now.IsZero() {
			now = time.Now()
		}
		if p.animEpochs == nil {
			p.animEpochs = make(map[render.Object]animEpoch)
		}
		ep, ok := p.animEpochs[ro]
		if !ok || ep.anim != c.Animation || now.Before(ep.start) {
			ep = animEpoch{anim: c.Animation, start: now}
			p.animEpochs[ro] = ep
		}
		var t float64
		t, animActive = c.Animation.Progress(now.Sub(ep.start))
		animated := c.Animation.ApplyPaint(*c, t)
		c = &animated
	} else if len(p.animEpochs) > 0 {
		delete(p.animEpochs, ro)
	}
	hidden := c.Visibility == style.VisibilityHidden
	if ro == p.spreadRoot && !c.Background.IsTransparent() && !hidden {
		p.surf.DrawRect(backend.Rect{
			Bounds:     geom.Rect{Size: p.Scene.Viewport()},
			Background: color(c.Background),
		})
		p.recordBackground(ro, color(c.Background))
		unfilled := *c
		unfilled.Background = style.Color{}
		c = &unfilled
	}

	bounds := rect(
		o.X,
		o.Y,
		port.UnitToPx(f.Size.Width),
		port.UnitToPx(f.Size.Height),
	)
	if !c.Transform.IsZero() {
		tx := port.ResolveTransformAxis(c.Transform.TranslateX, bounds.Size.Width)
		ty := port.ResolveTransformAxis(c.Transform.TranslateY, bounds.Size.Height)
		o.X += tx
		o.Y += ty
		bounds.Origin.X += tx
		bounds.Origin.Y += ty
		if p.transformSubtree == nil {
			p.transformSubtree = make(map[render.Object]struct{})
		}
		for cur := ro; cur != nil; cur = cur.Parent() {
			if _, seen := p.transformSubtree[cur]; seen {
				break
			}
			p.transformSubtree[cur] = struct{}{}
		}
	}
	activeClip := p.visibleClip()
	if animActive && activeClip.Overlaps(bounds) {
		p.HasActiveAnimation = true
	}
	radii := backend.CornerRadii(c.Border.Radius)

	if bf, ok := c.BackdropFilter.Get(); ok && !hidden &&
		bounds.Size.Width > 0 && bounds.Size.Height > 0 &&
		activeClip.Overlaps(bounds) {
		p.surf.DrawBackdropFilter(backend.BackdropFilter{
			Bounds:      snapRect(bounds, p.Scene.ScaleFactor()),
			CornerRadii: radii,
			BlurRadius:  bf.BlurRadius(),
			Matrix:      bf.Matrix(),
			HasMatrix:   bf.HasMatrix(),
		})
	}
	layer := p.openLayer(c)
	if c.Display == style.DisplayTable && c.BorderCollapse == style.BorderCollapse {
		p.pushBorderScope(borderScope{surf: p.surf})
	}

	s := c.BoxShadow
	if !hidden && !s.Color.IsTransparent() &&
		(s.Blur > 0 || s.Spread != 0 || s.OffsetX != 0 || s.OffsetY != 0) {
		pad := max(s.Spread, 0) + 3*max(s.Blur, 0)
		shadowBounds := rect(
			bounds.Origin.X+s.OffsetX-pad,
			bounds.Origin.Y+s.OffsetY-pad,
			bounds.Size.Width+2*pad,
			bounds.Size.Height+2*pad,
		)
		if activeClip.Overlaps(shadowBounds) {
			p.surf.DrawShadow(backend.Shadow{
				Bounds:       snapRect(bounds, p.Scene.ScaleFactor()),
				Offset:       geom.Point{X: s.OffsetX, Y: s.OffsetY},
				BlurRadius:   s.Blur,
				SpreadRadius: s.Spread,
				CornerRadii:  radii,
				Color:        color(s.Color),
			})
		}
	}

	b := c.Border.Widths

	paintBox := func() {
		q := backend.Rect{
			Bounds:       bounds,
			Background:   color(c.Background),
			BorderWidths: backend.BorderWidths(b),
			BorderColor:  color(c.Border.Color),
			CornerRadii:  radii,
		}
		suppressBorders(&q, b, f.SuppressedBorders)
		if c.Display == style.DisplayTableCell && c.BorderCollapse == style.BorderCollapse {
			q.CornerRadii = backend.CornerRadii{}
		}
		if q.Background.A > 0 && c.BackgroundClip != style.BackgroundClipBorderBox {
			fill := innerBackground(q, c)
			if fill.Bounds.Size.Width > 0 && fill.Bounds.Size.Height > 0 &&
				activeClip.Overlaps(fill.Bounds) {
				p.drawQuad(fill)
				p.recordBackground(ro, fill.Background)
			}
			q.Background = backend.Color{}
		} else if f.TablePerimeter != 0 && q.Background.A > 0 {
			snapped := snapRect(q.Bounds, p.Scene.ScaleFactor())
			fill := tableBackground(snapped, q.BorderWidths, f.TablePerimeter)
			if activeClip.Overlaps(fill) {
				p.surf.DrawRect(backend.Rect{Bounds: fill, Background: q.Background})
				p.recordBackground(ro, q.Background)
			}
			q.Background = backend.Color{}
		}
		if f.SuppressedBorders == 0 || activeClip.Overlaps(q.Bounds) {
			if p.borderScope != 0 && q.BorderWidths != (backend.BorderWidths{}) {
				stroke := q
				stroke.Background = backend.Color{}
				if c.Display == style.DisplayTable {
					stroke.Bounds = bounds
				}
				p.tableBorders = append(p.tableBorders, tableBorder{stroke, p.borderScope})
				q.BorderWidths = backend.BorderWidths{}
				q.BorderColor = backend.Color{}
			}
			if q.Background.A > 0 || q.BorderWidths != (backend.BorderWidths{}) {
				p.drawQuad(q)
				p.recordBackground(ro, q.Background)
			}
		}
	}

	if !hidden && (!c.Background.IsTransparent() || b != (style.Edges{})) &&
		activeClip.Overlaps(bounds) {
		paintBox()
	}
	if grow := c.Outline.Offset + c.Outline.Width; !hidden && c.Outline.Width > 0 && grow > 0 {
		outlineBounds := rect(
			bounds.Origin.X-grow,
			bounds.Origin.Y-grow,
			bounds.Size.Width+2*grow,
			bounds.Size.Height+2*grow,
		)
		if activeClip.Overlaps(outlineBounds) {
			p.queueOutline(c.Outline, bounds, radii)
		}
	}
	if p.DebugXRay {
		p.drawXRay(bounds, c, activeClip)
	}
	if p.HighlightTarget != nil && ro == p.HighlightTarget {
		p.highlightBounds = bounds
		p.highlightStyle = *c
		p.highlightFound = true
	}

	paintVisibleImage := func() {
		if !hidden && activeClip.Overlaps(bounds) {
			if img, ok := ro.LogicalNode().(interface{ ImageSource() (uint64, image.Image) }); ok {
				l, t, r, bt := b.Left+c.Padding.Left,
					b.Top+c.Padding.Top,
					b.Right+c.Padding.Right,
					b.Bottom+c.Padding.Bottom
				content := rect(
					o.X+l,
					o.Y+t,
					max(0, bounds.Size.Width-l-r),
					max(0, bounds.Size.Height-t-bt),
				)
				if activeClip.Overlaps(content) {
					id, src := img.ImageSource()
					borderInnerRadii := port.InsetRadii(radii, b)
					p.image(id, src, snapRect(content, p.Scene.ScaleFactor()), borderInnerRadii)
				}
			}
		}
	}

	if c.OverflowX == style.OverflowVisible && c.OverflowY == style.OverflowVisible {
		paintVisibleImage()
		if layer.open {
			p.cleanups = append(p.cleanups, boxCleanup{layer: layer})
			return o, true, false
		}
		return o, false, false
	}

	content, clip, _ := port.ChildClipRect(f, c, bounds, p.Scene.Viewport())
	unclip := p.surf
	scrollX := c.OverflowX == style.OverflowAuto || c.OverflowX == style.OverflowScroll
	scrollY := c.OverflowY == style.OverflowAuto || c.OverflowY == style.OverflowScroll
	childVisible := activeClip.Intersect(clip)
	culled := childVisible.Size.Width <= 0 || childVisible.Size.Height <= 0
	ro.ClearDirty(render.DirtyScroll)
	if culled && !activeClip.Overlaps(bounds) {
		p.closeLayer(layer)
		return o, false, true
	}

	el, _ := ro.LogicalNode().(dom.Element)
	var x, y, maxX, maxY float32
	if _, isCaret := el.(dom.CaretOwner); scrollX || scrollY || isCaret {
		x, y, maxX, maxY = port.ResolveScrollOffset(ro, el, c)
	}
	inner := port.InsetRadii(radii, b)
	childClip := backend.Clip{Bounds: clip, Radii: inner}
	showX, showY := port.ScrollbarAxesVisible(f, c, maxX, maxY)
	hasBars := showX || showY
	if hasBars && !inner.IsZero() {
		p.clipDescendants(c, backend.Clip{Bounds: port.PaddingBox(bounds, b), Radii: inner})
		childClip.Radii = backend.CornerRadii{}
	}
	if !hidden && activeClip.Overlaps(content) {
		if img, ok := el.(interface{ ImageSource() (uint64, image.Image) }); ok {
			id, src := img.ImageSource()
			p.image(id, src, snapRect(content, p.Scene.ScaleFactor()), inner)
		}
	}
	drawBars := hasBars && !hidden
	if culled {
		if drawBars {
			p.paintScrollbars(ro, f, c, bounds, x, y, maxX, maxY)
		}
		p.surf = unclip
		p.closeLayer(layer)
		return o, false, true
	}

	input, _ := el.(element.TextControl)
	barSurf := p.surf
	p.clipDescendants(c, childClip)
	o.X -= x
	o.Y -= y

	var caretQuad backend.Rect
	var hasCaret bool
	if !hidden && input != nil && !input.IsDisabled() &&
		el.OwnerDocument().IsElementFocused(el) {
		if !p.CaretHidden && !input.PreeditCaretHidden() {
			caretQuad, hasCaret = p.caret(input, f, o, c)
		}
		if start, end, targets := input.Preedit(); start < end {
			stroke := preeditStroke{ink: color(c.Color), width: style.PreeditUnderline}
			stroke.start, stroke.end = start, end
			p.underline(f, o, stroke)
			stroke.width = style.PreeditTargetUnderline
			for a, b := range targets {
				stroke.start, stroke.end = a, b
				p.underline(f, o, stroke)
			}
		}
	}
	p.maskText = input != nil && input.MaskedText()
	p.cleanups = append(p.cleanups, boxCleanup{
		hasCaret: hasCaret,
		hasClip:  true,
		hasBars:  drawBars,
		caret:    caretQuad,
		ro:       ro,
		bounds:   bounds,
		f:        f,
		c:        c,
		x:        x,
		y:        y,
		maxX:     maxX,
		maxY:     maxY,
		unclip:   unclip,
		barSurf:  barSurf,
		layer:    layer,
	})
	return o, true, false
}

func (p *Painter) paintScrollbars(
	ro render.Object,
	f *layout.Fragment,
	c *style.Computed,
	bounds geom.Rect,
	x, y, maxX, maxY float32,
) {
	bars := port.ComputeScrollbars(f, c, bounds, x, y, maxX, maxY)
	sb := c.ScrollbarStyle()
	if bars.HasY {
		p.drawScrollbarAxis(ro, port.ScrollbarAxisY, bars.Y, sb)
	}
	if bars.HasX {
		p.drawScrollbarAxis(ro, port.ScrollbarAxisX, bars.X, sb)
	}
}

func (p *Painter) drawScrollbarAxis(
	ro render.Object,
	axis port.ScrollbarAxis,
	g port.ScrollbarAxisGeometry,
	sb style.ScrollbarStyle,
) {
	if !sb.TrackColor.IsTransparent() || (!sb.TrackBorderColor.IsTransparent() && g.TrackBorder > 0) {
		track := color(sb.TrackColor)
		border := color(sb.TrackBorderColor)
		if g.MaxScroll <= 0 {
			track.A *= 0.5
			border.A *= 0.5
		}
		p.drawQuad(backend.Rect{
			Bounds:       g.Track,
			CornerRadii:  backend.UniformRadii(g.TrackRadius),
			Background:   track,
			BorderWidths: backend.UniformBorder(g.TrackBorder),
			BorderColor:  border,
		})
	}
	if g.ThumbLength == 0 {
		return
	}
	thumbColor := sb.ThumbColor
	if p.ActiveScrollbar.Object == ro && p.ActiveScrollbar.Axis == axis && p.ActiveScrollbar.Part == port.ScrollbarPartThumb {
		thumbColor = sb.ThumbActiveColor
	} else if p.HoveredScrollbar.Object == ro && p.HoveredScrollbar.Axis == axis && p.HoveredScrollbar.Part == port.ScrollbarPartThumb {
		thumbColor = sb.ThumbHoverColor
	}
	if !thumbColor.IsTransparent() {
		p.drawQuad(backend.Rect{
			Bounds:      g.Thumb,
			CornerRadii: backend.UniformRadii(g.ThumbRadius),
			Background:  color(thumbColor),
		})
	}
}

// caret builds the insertion caret for a focused input. It spans the font's
// ascent and descent around the text baseline, so its height and thickness
// follow the font size and it stays aligned with the glyphs when the line box
// is taller than the text. o is the input's scrolled origin; the caret is
// positioned the same way the painter places the content fragment.
func (p *Painter) caret(
	input element.TextControl,
	f *layout.Fragment,
	o geom.Point,
	c *style.Computed,
) (backend.Rect, bool) {
	if len(f.Children) == 0 {
		return backend.Rect{}, false
	}
	link := f.Children[0]
	ink := c
	if ro, ok := link.Fragment.Node.(render.Object); ok {
		if cc, ok := ro.Computed().(*style.Computed); ok && cc != nil {
			ink = cc
		}
	}
	if p.shaper == nil {
		p.shaper = text.NewShaper(p.Fonts)
	}
	line := p.shaper.ShapeGlyphs("", ink)

	hit := text.HitTester{}
	x, y, _ := hit.PositionForOffset(link.Fragment, input.DisplayOffset(input.CaretOffset()))
	origin := point(link.Offset)
	baseline := o.Y + origin.Y + port.UnitToPx(y) + line.AscentPx
	width := max(1, ink.FontSize/14)
	// Selection highlight itself is painted by the document selection pass.
	return backend.Rect{
		Bounds: rect(
			o.X+origin.X+port.UnitToPx(x),
			baseline-line.FontAscentPx,
			width,
			line.FontAscentPx+line.DescentPx,
		),
		Background: color(c.Color),
	}, true
}

func (p *Painter) image(id uint64, src image.Image, bounds geom.Rect, radii backend.CornerRadii) {
	if src == nil {
		return
	}

	key := backend.ImageTextureID(id)
	r := p.rasters.get(key, func() raster { return rasterImage(src) })
	if !p.define(key, r.data) {
		return
	}

	p.surf.DrawImage(backend.Image{
		Bounds:      bounds,
		Texture:     key,
		CornerRadii: radii,
		Tint:        backend.RGBA8(255, 255, 255, 255),
	})
}

// maskDiscs draws one disc per shaped cluster of a password mask, centered on
// the font box and on the cluster's advance. Drawing them instead of the font's
// bullet glyph keeps the dots the same size and height in every font.
func (p *Painter) maskDiscs(line *text.ShapedLine, o geom.Point, c *style.Computed) {
	scale := p.Scene.ScaleFactor()
	snap := func(v float32) float32 { return float32(math.Round(float64(v*scale))) / scale }
	cy := o.Y + line.AscentPx + (line.DescentPx-line.FontAscentPx)/2
	for _, g := range line.Glyphs {
		d := max(1/scale, snap(min(c.FontSize*0.4, g.Advance*0.8)))
		cx := o.X + g.X + g.Advance/2
		p.drawQuad(backend.Rect{
			Bounds:      rect(snap(cx-d/2), snap(cy+g.Y-d/2), d, d),
			Background:  color(c.Color),
			CornerRadii: backend.UniformRadii(d / 2),
		})
	}
}

func (p *Painter) rememberClipped(key clippedLeaf) {
	if p.nextClipped == nil {
		p.nextClipped = make(map[clippedLeaf]struct{})
	}
	p.nextClipped[key] = struct{}{}
}

func (p *Painter) text(f *layout.Fragment, o geom.Point, c *style.Computed) {
	line, _ := f.TextShape.(*text.ShapedLine)
	if line == nil {
		return
	}
	p.drawSelectionUnder(o, port.UnitToPx(f.Size.Width), port.UnitToPx(f.Size.Height))
	if p.maskText {
		p.maskDiscs(line, o, c)
		return
	}
	scale := p.Scene.ScaleFactor()
	clip := p.visibleClip()
	if clip.Size.Width <= 0 || clip.Size.Height <= 0 {
		return
	}
	key := clippedLeaf{line, o, clip, scale, c.FontSize}
	if _, ok := p.clipped[key]; ok {
		p.rememberClipped(key)
		return
	}
	ppem := c.FontSize * scale
	p.batch = slices.Grow(p.batch[:0], len(line.Glyphs))
	for _, g := range line.Glyphs {
		physicalX := (o.X + g.X) * scale
		physicalY := (o.Y + line.AscentPx + g.Y) * scale
		quarterPixel := int64(math.Floor(float64(physicalX)*4 + 0.5))
		baseX := float32(quarterPixel >> 2)
		phase := uint32(quarterPixel & 3)
		baseY := float32(math.Round(float64(physicalY)))
		key := backend.GlyphTextureID(
			uint64(g.FontID)<<32|uint64(math.Float32bits(c.FontSize)),
			uint32(g.GlyphID),
			math.Float32bits(ppem)&^3|phase,
		)
		r := p.rasters.get(key, func() raster {
			return rasterGlyph(p.Fonts, g.FontID, g.GlyphID, glyphScale{
				ppem: ppem, size: c.FontSize, phase: float32(phase) * 0.25,
			})
		})
		if !p.define(key, r.data) {
			continue
		}
		bearing := r.bearing
		isColor := r.data.Format == backend.FormatRGBA8
		glyphColor := color(c.Color)
		if isColor {
			glyphColor = backend.RGBA8(255, 255, 255, 255)
		}
		p.batch = append(p.batch, backend.Glyph{
			Bounds: rect(
				(baseX+bearing.X)/scale,
				(baseY-bearing.Y)/scale,
				float32(r.data.Width)/scale,
				float32(r.data.Height)/scale,
			),
			Texture: key,
			Color:   glyphColor,
			IsColor: isColor,
		})
	}
	for _, g := range p.batch {
		if clip.Overlaps(g.Bounds) {
			p.surf.DrawGlyphs(p.batch...)
			return
		}
	}
	p.rememberClipped(key)
}

func suppressBorders(q *backend.Rect, b style.Edges, mask layout.EdgeMask) {
	if mask&layout.EdgeTop != 0 {
		q.Bounds.Origin.Y += b.Top
		q.Bounds.Size.Height = max(0, q.Bounds.Size.Height-b.Top)
		q.BorderWidths.Top = 0
	}
	if mask&layout.EdgeRight != 0 {
		q.Bounds.Size.Width = max(0, q.Bounds.Size.Width-b.Right)
		q.BorderWidths.Right = 0
	}
	if mask&layout.EdgeBottom != 0 {
		q.Bounds.Size.Height = max(0, q.Bounds.Size.Height-b.Bottom)
		q.BorderWidths.Bottom = 0
	}
	if mask&layout.EdgeLeft != 0 {
		q.Bounds.Origin.X += b.Left
		q.Bounds.Size.Width = max(0, q.Bounds.Size.Width-b.Left)
		q.BorderWidths.Left = 0
	}
}
