package render

import (
	"iter"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/layout"
)

// BaseRender provides a default implementation for many render.Object methods.
type BaseRender struct {
	self        Object
	parent      Object
	firstChild  Object
	lastChild   Object
	next        Object
	prev        Object
	flags       DirtyFlag
	cachedSpace layout.ConstraintSpace
	cachedFrag  *layout.Fragment

	// caches holds the rarely used intrinsic-size and probe caches. It is
	// allocated on first write so that objects that are laid out only once
	// do not pay for it.
	caches *layoutCaches

	logicalNode   dom.Node
	eventTarget   event.EventTarget
	computedStyle any
	layoutStyle   layout.Style
	offset        layout.Point
}

// layoutCaches groups the layout caches that most render objects never touch.
type layoutCaches struct {
	probeSpace        layout.ConstraintSpace
	probeFrag         *layout.Fragment
	cachedMinMax      layout.MinMaxSizes
	minMaxMetrics     layout.LayoutMetrics
	blockMetrics      layout.LayoutMetrics
	cachedBlockWidth  layout.Unit
	cachedBlockHeight layout.Unit
	minMaxValid       bool
	blockSizeValid    bool
}

// ensureCaches returns the lazily allocated layout caches.
func (b *BaseRender) ensureCaches() *layoutCaches {
	if b.caches == nil {
		b.caches = &layoutCaches{}
	}
	return b.caches
}

// Init sets the self-pointer and logical identity for the BaseRender.
func (b *BaseRender) Init(self Object, logicalNode dom.Node, target event.EventTarget) {
	b.self = self
	b.logicalNode = logicalNode
	b.eventTarget = target
	b.flags = DirtyStyle | DirtyLayout | DirtyPaint
}

func (b *BaseRender) selfObject() Object {
	if b.self != nil {
		return b.self
	}
	// Fallback that shouldn't happen if Init is called.
	return nil
}

func (b *BaseRender) Flags() DirtyFlag {
	return b.flags
}

func (b *BaseRender) MarkDirty(f DirtyFlag) {
	if f&(DirtyLayout|ChildNeedsLayout) != 0 {
		if c := b.caches; c != nil {
			c.probeFrag = nil
			c.minMaxValid = false
			c.blockSizeValid = false
		}
	}
	b.flags |= f
	if b.parent != nil {
		relay := Clean
		if f&(DirtyStyle|ChildNeedsStyle) != 0 {
			relay |= ChildNeedsStyle
		}
		if f&(DirtyLayout|ChildNeedsLayout) != 0 {
			relay |= ChildNeedsLayout
		}
		if f&(DirtyPaint|DirtyScroll|ChildNeedsPaint) != 0 {
			relay |= ChildNeedsPaint
		}
		if relay != Clean {
			b.parent.MarkDirty(relay)
		}
	}
}

func (b *BaseRender) ClearDirty(f DirtyFlag) {
	b.flags &^= f
}

func (b *BaseRender) ClearDirtyRecursive(f DirtyFlag) {
	b.ClearDirty(f)

	for child := b.FirstChild(); child != nil; child = child.NextSibling() {
		child.ClearDirtyRecursive(f)
	}

	// After clearing children, we can clear our own relay flags if no children need them anymore.
	relay := Clean
	if f&DirtyStyle != 0 {
		relay |= ChildNeedsStyle
	}
	if f&DirtyLayout != 0 {
		relay |= ChildNeedsLayout
	}
	if f&(DirtyPaint|DirtyScroll) != 0 {
		relay |= ChildNeedsPaint
	}
	if relay != Clean {
		b.ClearDirty(relay)
	}
}

func (b *BaseRender) MarkChildrenDirty() {
	b.MarkDirty(DirtyLayout | DirtyStyle)
}

func (b *BaseRender) Parent() Object {
	return b.parent
}

func (b *BaseRender) FirstChild() Object {
	return b.firstChild
}

func (b *BaseRender) LastChild() Object {
	return b.lastChild
}

func (b *BaseRender) NextSibling() Object {
	return b.next
}

func (b *BaseRender) PreviousSibling() Object {
	return b.prev
}

func (b *BaseRender) EventTarget() event.EventTarget {
	return b.eventTarget
}

func (b *BaseRender) IsDetached() bool {
	return b.parent == nil
}

func (b *BaseRender) LogicalNode() dom.Node {
	return b.logicalNode
}

func (b *BaseRender) Computed() any {
	return b.computedStyle
}

func (b *BaseRender) LayoutStyle() *layout.Style {
	return &b.layoutStyle
}

func (b *BaseRender) SetComputed(c any) {
	b.computedStyle = c
}

func (b *BaseRender) SetLayoutStyle(s layout.Style) {
	b.layoutStyle = s
	b.MarkDirty(DirtyLayout | DirtyPaint)
}

func (b *BaseRender) IsDirtyPaint() bool       { return b.Flags()&(DirtyPaint|DirtyScroll) != 0 }
func (b *BaseRender) HasChildNeedsPaint() bool { return b.Flags()&ChildNeedsPaint != 0 }

func (b *BaseRender) Offset() layout.Point {
	offset := b.offset
	if b.parent != nil {
		pOffset := b.parent.Offset()
		offset.X += pOffset.X
		offset.Y += pOffset.Y
	}
	return offset
}

func (b *BaseRender) SetOffset(p layout.Point) {
	if b.offset != p {
		b.MarkDirty(DirtyPaint)
		b.offset = p
	}
}

func (b *BaseRender) IsAnonymous() bool {
	return false
}

func (b *BaseRender) MaxScroll() (x, y layout.Unit) {
	if b.cachedFrag == nil {
		return 0, 0
	}
	return layout.MaxScroll(b.cachedFrag)
}

func (b *BaseRender) Children() iter.Seq[Object] {
	return func(yield func(Object) bool) {
		for c := b.firstChild; c != nil; c = c.NextSibling() {
			if !yield(c) {
				return
			}
		}
	}
}

func (b *BaseRender) FirstLayoutChild() layout.Node {
	if b.firstChild == nil {
		return nil
	}
	return b.firstChild.(layout.Node)
}

func (b *BaseRender) NextLayoutSibling(child layout.Node) layout.Node {
	next := child.(Object).NextSibling()
	if next == nil {
		return nil
	}
	return next.(layout.Node)
}

type linker interface {
	setParent(Object)
	setNext(Object)
	setPrev(Object)
}

func (b *BaseRender) setParent(p Object) { b.parent = p }
func (b *BaseRender) setNext(n Object)   { b.next = n }
func (b *BaseRender) setPrev(p Object)   { b.prev = p }

func (b *BaseRender) InsertChild(child, before Object) {
	c, ok := child.(linker)
	if !ok {
		return
	}
	c.setParent(b.selfObject())
	if before == nil {
		c.setPrev(b.lastChild)
		c.setNext(nil)
		if b.lastChild != nil {
			b.lastChild.(linker).setNext(child)
		} else {
			b.firstChild = child
		}
		b.lastChild = child
	} else {
		prev := before.PreviousSibling()
		c.setPrev(prev)
		c.setNext(before)
		before.(linker).setPrev(child)
		if prev != nil {
			prev.(linker).setNext(child)
		} else {
			b.firstChild = child
		}
	}

	// Propagate child's existing flags up the new parent chain.
	if childFlags := child.Flags(); childFlags != Clean {
		b.MarkDirty(childFlags)
	}

	b.MarkDirty(DirtyLayout | DirtyPaint | DirtyStyle | ChildNeedsStyle)
}

func (b *BaseRender) RemoveChild(child Object) {
	c, ok := child.(linker)
	if !ok || child.Parent() != b.selfObject() {
		return
	}
	prev := child.PreviousSibling()
	next := child.NextSibling()
	if prev != nil {
		prev.(linker).setNext(next)
	} else {
		b.firstChild = next
	}
	if next != nil {
		next.(linker).setPrev(prev)
	} else {
		b.lastChild = prev
	}
	c.setParent(nil)
	c.setNext(nil)
	c.setPrev(nil)
	b.MarkDirty(DirtyLayout | DirtyPaint | DirtyStyle | ChildNeedsStyle)
}

// selfObject returns the concrete render object wrapping this BaseRender.
// Since BaseRender doesn't know its wrapper, it must be provided by the wrapper.
// We will modify BaseRender to store a self Object pointer, initialized on creation.

func (b *BaseRender) IsDirtyLayout() bool { return b.flags&DirtyLayout != 0 }
func (b *BaseRender) ClearDirtyLayout()   { b.ClearDirty(DirtyLayout) }

func (b *BaseRender) Fragment() *layout.Fragment { return b.cachedFrag }

func (b *BaseRender) CachedLayout(space layout.ConstraintSpace) *layout.Fragment {
	// If the layout tree is dirty, the cache is invalid.
	if b.flags&(DirtyLayout|ChildNeedsLayout) != 0 {
		return nil
	}
	// Return fragment only if the incoming constraints match exactly.
	if b.cachedSpace == space {
		return b.cachedFrag
	}
	return nil
}

var _ layout.ProbeCache = (*BaseRender)(nil)

func (b *BaseRender) CachedProbe(space layout.ConstraintSpace) *layout.Fragment {
	if c := b.caches; c != nil && c.probeSpace == space {
		return c.probeFrag
	}
	return nil
}

func (b *BaseRender) SetCachedProbe(space layout.ConstraintSpace, frag *layout.Fragment) {
	c := b.ensureCaches()
	c.probeSpace = space
	c.probeFrag = frag
}

func (b *BaseRender) SetCachedLayout(space layout.ConstraintSpace, frag *layout.Fragment) {
	if b.cachedFrag != frag {
		b.MarkDirty(DirtyPaint)
	}
	b.cachedSpace = space
	b.cachedFrag = frag
	// Successfully measured; clean the dirty flag and ensure parents know we are clean.
	b.ClearDirty(DirtyLayout)
}

func (b *BaseRender) CachedMinMaxSizes(metrics layout.LayoutMetrics) (layout.MinMaxSizes, bool) {
	// If the layout tree is dirty, the intrinsic sizes may be invalid.
	if b.flags&(DirtyLayout|ChildNeedsLayout) != 0 {
		return layout.MinMaxSizes{}, false
	}
	c := b.caches
	if c == nil {
		return layout.MinMaxSizes{}, false
	}
	return c.cachedMinMax, c.minMaxValid && c.minMaxMetrics == metrics
}

func (b *BaseRender) SetCachedMinMaxSizes(metrics layout.LayoutMetrics, sizes layout.MinMaxSizes) {
	c := b.ensureCaches()
	c.minMaxMetrics = metrics
	c.cachedMinMax = sizes
	c.minMaxValid = true
}

func (b *BaseRender) CachedBlockSize(metrics layout.LayoutMetrics, width layout.Unit) (layout.Unit, bool) {
	if b.flags&(DirtyLayout|ChildNeedsLayout) != 0 {
		return 0, false
	}
	c := b.caches
	if c != nil && c.blockSizeValid && c.blockMetrics == metrics && c.cachedBlockWidth == width {
		return c.cachedBlockHeight, true
	}
	return 0, false
}

func (b *BaseRender) SetCachedBlockSize(metrics layout.LayoutMetrics, width, height layout.Unit) {
	c := b.ensureCaches()
	c.blockMetrics = metrics
	c.cachedBlockWidth = width
	c.cachedBlockHeight = height
	c.blockSizeValid = true
}

// RenderView is the root of a render tree. It represents the viewport.
type RenderView struct {
	MediaDependent func(dom.Node) bool
	BaseRender
	viewportSize geom.Size
	layers       []Object
	ghost        dragGhost
	inline       bool
}

// dragGhost is the paint-only drag preview of a RenderView. It is never part
// of the render tree, so it takes no part in layout or hit testing.
type dragGhost struct {
	object  Object
	origin  layout.Point
	opacity float32
}

// NewRenderView creates a new RenderView.
func NewRenderView() *RenderView {
	v := &RenderView{}
	v.Init(v, nil, nil)
	v.layers = []Object{v}
	return v
}

// SetInline configures the render view for inline mode.
func (v *RenderView) SetInline(inline bool) {
	v.inline = inline
}

// Inline reports whether inline mode is enabled.
func (v *RenderView) Inline() bool {
	return v.inline
}

// ViewportSize returns the current viewport dimensions.
func (v *RenderView) ViewportSize() geom.Size {
	return v.viewportSize
}

// SetViewportSize updates the viewport dimensions.
func (v *RenderView) SetViewportSize(sz geom.Size) {
	if v.viewportSize == sz {
		return
	}
	v.viewportSize = sz
	v.MarkDirty(DirtyLayout | DirtyPaint)

	v.InvalidateMediaStyles()
}

func (v *RenderView) InvalidateMediaStyles() {
	if v.MediaDependent == nil {
		return
	}
	for _, layer := range v.layers {
		v.invalidateMediaStyles(layer)
	}
}

// Layers returns every paint layer from bottom to top. The first layer is
// always the view itself, the main document tree; the rest are the roots of
// the CSS top layer.
func (v *RenderView) Layers() []Object {
	return v.layers
}

// TopLayer returns the top-layer roots, bottom of the stack first.
func (v *RenderView) TopLayer() []Object {
	return v.layers[1:]
}

func (v *RenderView) HasDirty(mask DirtyFlag) bool {
	if v.Flags()&mask != 0 {
		return true
	}
	for _, overlay := range v.layers[1:] {
		if overlay.Flags()&mask != 0 {
			return true
		}
	}
	return false
}

// SetDragGhost shows ro as a floating preview whose top-left corner sits at
// origin in the viewport, painted at opacity above the overlays. The preview
// is paint-only: it never joins the tree, so moving it marks only
// [DirtyPaint] and never runs layout or changes hit testing.
func (v *RenderView) SetDragGhost(ro Object, origin layout.Point, opacity float32) {
	next := dragGhost{object: ro, origin: origin, opacity: opacity}
	if v.ghost == next {
		return
	}

	v.ghost = next
	v.MarkDirty(DirtyPaint)
}

// ClearDragGhost removes the floating preview.
func (v *RenderView) ClearDragGhost() {
	if v.ghost == (dragGhost{}) {
		return
	}

	v.ghost = dragGhost{}
	v.MarkDirty(DirtyPaint)
}

// DragGhost returns the floating preview object, its viewport origin and its
// opacity. The boolean is false when no preview is set.
func (v *RenderView) DragGhost() (Object, layout.Point, float32, bool) {
	ghost := v.ghost

	return ghost.object, ghost.origin, ghost.opacity, ghost.object != nil
}

// SetTopLayer replaces the top-layer roots while keeping the view as the
// first layer. It reuses the layer slice's capacity.
func (v *RenderView) SetTopLayer(roots []Object) {
	clear(v.layers[1:])
	v.layers = append(v.layers[:1], roots...)
	v.MarkDirty(DirtyLayout | DirtyPaint)
}

func (v *RenderView) IsDetached() bool {
	return false
}

func (v *RenderView) SetLogicalNode(n dom.Node) {
	v.logicalNode = n
}

// LayoutSubtree lays out a render subtree with the given constraint space.
func LayoutSubtree(ctx *layout.Context, root Object, space layout.ConstraintSpace) *layout.Fragment {
	if ctx == nil {
		ctx = &layout.Context{}
	}
	algo := layout.GetAlgorithm(root)
	frag := algo.Layout(ctx, root, space)
	propagateOffsets(frag)
	return frag
}

// LayoutPhase runs the layout process for the given subtree using the LayoutNG-inspired architecture.
func LayoutPhase(ctx *layout.Context, root Object, available geom.Size) {
	// 1. Build the constraint space for the viewport.
	viewport := layout.Sz(layout.Unit(available.Width), layout.Unit(available.Height))
	builder := layout.NewConstraintSpaceBuilder(viewport).
		SetContainingSpace(viewport).
		SetContainerSpace(viewport).
		SetIsFixedInlineSize(true)

	if rv, ok := root.(*RenderView); ok && rv.Inline() {
		builder.SetIsFixedBlockSize(false)
	} else {
		builder.SetIsFixedBlockSize(true)
	}
	space := builder.ToConstraintSpace()

	// 2. Execute the layout pass.
	// This will recursively visit children and cache fragments internally.
	LayoutSubtree(ctx, root, space)

	// 3. Layout overlays.
	rv, ok := root.(*RenderView)
	if !ok {
		return
	}
	for _, overlay := range rv.TopLayer() {
		comp := overlay.LayoutStyle()
		avail := viewport
		if comp != nil {
			avail.Width = max(0, avail.Width-layout.Unit(comp.Margin.Left+comp.Margin.Right))
			avail.Height = max(0, avail.Height-layout.Unit(comp.Margin.Top+comp.Margin.Bottom))
		}

		osb := layout.NewConstraintSpaceBuilder(avail).
			SetContainingSpace(viewport).
			SetContainerSpace(viewport)

		if comp != nil {
			if comp.Width.Kind() == layout.KindPercent && comp.Width.PercentValue() == 100 {
				osb.SetIsFixedInlineSize(true)
			}
			if comp.Height.Kind() == layout.KindPercent && comp.Height.PercentValue() == 100 {
				osb.SetIsFixedBlockSize(true)
			}
		}
		overlaySpace := osb.ToConstraintSpace()

		frag := LayoutSubtree(ctx, overlay, overlaySpace)
		overlay.SetCachedLayout(overlaySpace, frag)

		// If the overlay doesn't have a custom positioner (like OverlayAlgorithm),
		// we fallback to margin-based positioning relative to the viewport.
		if _, ok := overlay.(layout.OverlayLever); !ok {
			if cs := overlay.LayoutStyle(); cs != nil {
				// Use margins for absolute positioning relative to viewport.
				x, y := cs.Margin.Left, cs.Margin.Top
				overlay.SetOffset(layout.Pt(layout.Unit(x), layout.Unit(y)))
			}
		}
	}
}

func propagateOffsets(frag *layout.Fragment) {
	propagateOffsetsAccum(frag, layout.Point{})
}

func propagateOffsetsAccum(frag *layout.Fragment, accum layout.Point) {
	if frag == nil {
		return
	}
	for _, link := range frag.Children {
		offset := layout.Pt(accum.X+link.Offset.X, accum.Y+link.Offset.Y)
		if ro, ok := link.Fragment.Node.(Object); ok {
			ro.SetOffset(offset)
			if ro.Flags()&(DirtyLayout|ChildNeedsLayout) != 0 {
				propagateOffsetsAccum(link.Fragment, layout.Point{})
			}
		} else {
			propagateOffsetsAccum(link.Fragment, offset)
		}
	}
}

// Unlink removes obj from its parent.
func Unlink(obj Object) {
	if obj == nil || obj.Parent() == nil {
		return
	}
	obj.Parent().RemoveChild(obj)
}

func (v *RenderView) invalidateMediaStyles(obj Object) {
	if obj == nil {
		return
	}
	if n := obj.LogicalNode(); n != nil && v.MediaDependent(n) {
		obj.MarkDirty(DirtyStyle)
	}
	for child := obj.FirstChild(); child != nil; child = child.NextSibling() {
		v.invalidateMediaStyles(child)
	}
}
