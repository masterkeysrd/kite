package layout

import (
	"math"
	"slices"
)

// InfiniteBlockSize is the height used when probing a node's intrinsic block
// size. It represents an unconstrained vertical axis: the node should size to
// its content, not to the available height. The sentinel leaves headroom
// when arithmetic is performed on top of it.
const InfiniteBlockSize Unit = math.MaxInt32 / 4

// EdgeMask identifies box edges (for example, collapsed borders suppressed during paint).
type EdgeMask uint8

const (
	EdgeTop EdgeMask = 1 << iota
	EdgeRight
	EdgeBottom
	EdgeLeft
)

// Fragment represents the immutable output of a layout algorithm.
// Once created, a Fragment's fields must never be modified. This immutability
// allows fragments to be cached and reused across layout passes.
type Fragment struct {
	Metrics LayoutMetrics
	// Size is the computed physical dimensions of this fragment in layout quanta.
	Size Size

	// Node is the layout node that generated this fragment.
	Node Node

	// Children contains the positioned child fragments relative to this fragment.
	Children []FragmentLink

	// Text contains the shaped clusters if this fragment represents a text run.
	Text      []ShapedCluster
	TextShape any

	// ParentNode is the containing inline element for text fragments (for style inheritance).
	ParentNode Node

	// BreakToken is the token to resume layout in the next fragmentainer.
	BreakToken *BreakToken

	// HasScrollbarX indicates that a horizontal scrollbar was reserved during layout.
	HasScrollbarX bool
	// HasScrollbarY indicates that a vertical scrollbar was reserved during layout.
	HasScrollbarY bool
	IsLineBox     bool
	// SuppressedBorders marks edges whose border stroke was suppressed by border-collapse.
	SuppressedBorders EdgeMask
	// TablePerimeter marks edges on the outside of a collapsed table grid.
	TablePerimeter EdgeMask
}

// BreakToken represents the state needed to resume layout of a node in a new
// fragmentainer (e.g., the next page or column).
type BreakToken struct {
	Node        Node
	ChildIndex  int
	InlineToken any // For resuming text layout
}

// FragmentLink connects a child Fragment to its parent at a specific physical offset.
// Positioning information is stored here rather than inside the Fragment itself,
// allowing the exact same Fragment to be reused in different positions.
type FragmentLink struct {
	// Offset is the physical position of the child relative to the parent fragment's origin.
	Offset Point

	// Fragment is the immutable child fragment.
	Fragment *Fragment
}

// ConstraintSpace defines the inputs for a layout operation. It encapsulates the
// physical size constraints alongside any additional context required during the
// layout walk (e.g., parent reference sizes, break tokens).
//
// The three size fields serve distinct roles (ADR-018):
//   - AvailableSize: per-child space after subtracting margins (or an explicit size).
//   - ContainerSpace: parent's content-box (ContainingSpace − border − padding).
//     KindPercent dimensions resolve against this field, and it is the base for
//     computing per-child AvailableSize. In CSS, percentage widths/heights always
//     resolve against the containing block's content area.
//   - ContainingSpace: parent's resolved border-box. Carries the parent's total
//     outer size for algorithms that require it (e.g. intrinsic sizing, positioning).
type ConstraintSpace struct {
	// AvailableSize is the ideal size the node should consume, provided by the parent.
	AvailableSize Size

	// ContainingSpace is the parent's resolved border-box dimensions.
	ContainingSpace Size

	// ContainerSpace is the parent's content-box dimensions
	// (ContainingSpace minus border minus padding).
	// KindPercent resolution and per-child AvailableSize derive from this field.
	ContainerSpace Size

	// IsFixedInlineSize indicates the inline size (width) is pre-determined.
	IsFixedInlineSize bool

	// IsFixedBlockSize indicates the block size (height) is pre-determined.
	IsFixedBlockSize bool

	// IsFragmenting indicates the node is laid out into a fragmentainer (a
	// page or column) that continues in the next one, so content that does not
	// fit is deferred through a BreakToken. Without it, content that overflows a
	// fixed block size stays in the fragment tree and overflows the box, where
	// the box's overflow decides whether it is clipped or scrolled.
	IsFragmenting bool

	// SuppressedBorders carries collapsed table-cell border edges to omit during
	// painting so cells stamp the mask directly onto their fragment without copying.
	SuppressedBorders EdgeMask
	// TablePerimeter marks edges on the outside of a collapsed table grid.
	TablePerimeter EdgeMask

	// BreakToken is the token to resume layout from.
	BreakToken *BreakToken
}

// MinMaxSizes represents the intrinsic minimum and maximum widths of a node.
type MinMaxSizes struct {
	Min, Max Unit
}

// ResolvedDecorations contains the computed sizes and visibility flags for an
// element's non-content area (borders, padding, and scrollbars).
type ResolvedDecorations struct {
	// Insets is the total space consumed by decorations on each side.
	// This is the sum of Border + Padding + (if present) Scrollbar.
	Insets Edges

	// HasScrollbarX indicates if a horizontal scrollbar is active.
	HasScrollbarX bool
	// HasScrollbarY indicates if a vertical scrollbar is active.
	HasScrollbarY bool
}

// ResolveDecorations computes the decoration sizes for a node based on its style
// and whether scrollbars have been requested/forced by the layout algorithm.
func (m LayoutMetrics) ResolveDecorations(node Node, scrollX, scrollY bool) ResolvedDecorations {
	s := node.LayoutStyle()
	bw := s.BorderWidth
	p := s.Padding

	res := ResolvedDecorations{
		Insets: Edges{
			Top:    bw.Top + p.Top,
			Right:  bw.Right + p.Right,
			Bottom: bw.Bottom + p.Bottom,
			Left:   bw.Left + p.Left,
		},
		HasScrollbarX: scrollX,
		HasScrollbarY: scrollY,
	}

	if scrollX {
		h := m.ScrollbarHeight
		if s.ScrollbarHeight > 0 {
			h = s.ScrollbarHeight
		}
		res.Insets.Bottom += h
	}
	if scrollY {
		w := m.ScrollbarWidth
		if s.ScrollbarWidth > 0 {
			w = s.ScrollbarWidth
		}
		res.Insets.Right += w
	}

	return res
}

// ShouldReserveScrollbar returns true if space for a scrollbar must be reserved
// regardless of content size (i.e. style is OverflowScroll).
func ShouldReserveScrollbar(s *Style) (x, y bool) {
	return s.ReserveScrollbarX, s.ReserveScrollbarY
}

// initialScrollbarReservation returns the scrollbars the first layout pass
// assumes. Forced scrollbars always count. An auto scrollbar the previous
// fragment showed is assumed again, so a steady-state overflowing container
// lays out its children at one width instead of alternating between two and
// evicting their single-entry layout caches every frame.
func initialScrollbarReservation(node Node, comp *Style) (x, y bool) {
	x, y = ShouldReserveScrollbar(comp)

	prev := node.Fragment()
	if prev == nil {
		return x, y
	}

	x = x || (comp.AutoScrollbarX && prev.HasScrollbarX)
	y = y || (comp.AutoScrollbarY && prev.HasScrollbarY)

	return x, y
}

// wantedScrollbars returns the scrollbars the content requires: the forced
// ones plus each auto scrollbar whose content exceeds the viewport.
func wantedScrollbars(comp *Style, content, viewport Size) (x, y bool) {
	x, y = ShouldReserveScrollbar(comp)
	x = x || (comp.AutoScrollbarX && content.Width > viewport.Width)
	y = y || (comp.AutoScrollbarY && content.Height > viewport.Height)

	return x, y
}

// ViewportSize returns the available content area for a fragment of the given
// outer size, accounting for decorations.
func (d ResolvedDecorations) ViewportSize(outer Size) Size {
	return Size{
		Width:  max(0, outer.Width-d.Insets.Left-d.Insets.Right),
		Height: max(0, outer.Height-d.Insets.Top-d.Insets.Bottom),
	}
}

// Encompass expands the min/max bounds to fit another MinMaxSizes.
func (m *MinMaxSizes) Encompass(other MinMaxSizes) {
	m.Min = max(m.Min, other.Min)
	m.Max = max(m.Max, other.Max)
}

// EncompassSize expands the min/max bounds to fit an explicit value.
func (m *MinMaxSizes) EncompassSize(value Unit) {
	m.Min = max(m.Min, value)
	m.Max = max(m.Max, value)
}

// Constrain caps the boundaries (min/max) to a specific value.
func (m MinMaxSizes) Constrain(value Unit) MinMaxSizes {
	return MinMaxSizes{
		Min: min(m.Min, value),
		Max: min(m.Max, value),
	}
}

// Add shifts both min and max sizes simultaneously.
func (m MinMaxSizes) Add(value Unit) MinMaxSizes {
	return MinMaxSizes{
		Min: m.Min + value,
		Max: m.Max + value,
	}
}

// Subtract shifts both min and max sizes simultaneously.
func (m MinMaxSizes) Subtract(value Unit) MinMaxSizes {
	return MinMaxSizes{
		Min: max(0, m.Min-value),
		Max: max(0, m.Max-value),
	}
}

// Algorithm is the interface that all LayoutNG-inspired layout formatters must implement.
type Algorithm interface {
	// Layout computes and returns an immutable Fragment based on the underlying node and constraints.
	Layout(ctx *Context, node Node, space ConstraintSpace) *Fragment

	// ComputeMinMaxSizes calculates the intrinsic minimum and maximum sizes of the node.
	ComputeMinMaxSizes(ctx *Context, node Node) MinMaxSizes
}

var (
	blockAlgo        = &BlockAlgorithm{}
	flexAlgo         = &FlexAlgorithm{}
	gridAlgo         = &GridAlgorithm{}
	tableAlgo        = &TableAlgorithm{}
	tableSectionAlgo = &TableSectionAlgorithm{}
	tableRowAlgo     = &TableRowAlgorithm{}
	listAlgo         = &ListAlgorithm{}
	overlayAlgo      = &OverlayAlgorithm{}
	noneAlgo         = &NoneAlgorithm{}
)

// NewAlgorithm is deprecated: use GetAlgorithm instead.
func NewAlgorithm(node Node, space ConstraintSpace) Algorithm {
	return GetAlgorithm(node)
}

// GetAlgorithm returns the appropriate layout algorithm for the given node.
func GetAlgorithm(node Node) Algorithm {
	comp := node.LayoutStyle()
	if comp.Display == DisplayNone {
		return noneAlgo
	}
	if _, ok := node.(OverlayLever); ok {
		return overlayAlgo
	}

	return algorithmForDisplay(comp.Display)
}

// algorithmForDisplay returns the layout algorithm a display value selects,
// ignoring overlay behaviour.
func algorithmForDisplay(display Display) Algorithm {
	switch display {
	case DisplayFlex, DisplayInlineFlex:
		return flexAlgo
	case DisplayGrid:
		return gridAlgo
	case DisplayTable:
		return tableAlgo
	case DisplayTableHeaderGroup, DisplayTableRowGroup, DisplayTableFooterGroup:
		return tableSectionAlgo
	case DisplayTableRow:
		return tableRowAlgo
	case DisplayTableCell:
		// Cells just act as BFCs with rigid constraints passed by the row.
		return blockAlgo
	case DisplayListItem:
		return listAlgo
	default:
		return blockAlgo
	}
}

// NoneAlgorithm is a layout formatter for nodes with display: none.
// It always returns an empty fragment.
type NoneAlgorithm struct{}

func (a *NoneAlgorithm) Layout(ctx *Context, node Node, space ConstraintSpace) *Fragment {
	return &Fragment{
		Node: node,
	}
}

func (a *NoneAlgorithm) ComputeMinMaxSizes(ctx *Context, node Node) MinMaxSizes {
	return MinMaxSizes{}
}

// IntrinsicMinMaxSizes computes the intrinsic min/max widths for a node by selecting
// the correct algorithm based on its display style.
func IntrinsicMinMaxSizes(ctx *Context, node Node) MinMaxSizes {
	if sizes, ok := node.CachedMinMaxSizes(ctx.metrics()); ok {
		return sizes
	}
	return GetAlgorithm(node).ComputeMinMaxSizes(ctx, node)
}

// IntrinsicBlockSize returns the intrinsic block size (height) of a node given an
// available inline size (width).
func IntrinsicBlockSize(ctx *Context, node Node, availableWidth Unit) Unit {
	if node != nil {
		if height, ok := node.CachedBlockSize(ctx.metrics(), availableWidth); ok {
			return height
		}
	}

	// ContainerSpace and ContainingSpace must be set to the probe width so that
	// children with KindPercent widths resolve correctly inside the probe.
	// Without this, a child with width:100% would resolve to 0 (ContainerSpace.Width=0),
	// causing the IFC to place each character on its own line and return a wildly
	// inflated block height.
	probeSize := Size{Width: availableWidth, Height: InfiniteBlockSize}
	space := NewConstraintSpaceBuilder(probeSize).
		SetContainerSpace(probeSize).
		SetContainingSpace(probeSize).
		ToConstraintSpace()
	if ctx == nil {
		ctx = &Context{}
	}
	wasProbing := ctx.probing
	ctx.probing = true
	defer func() { ctx.probing = wasProbing }()
	height := GetAlgorithm(node).Layout(ctx, node, space).Size.Height

	if node != nil {
		node.SetCachedBlockSize(ctx.metrics(), availableWidth, height)
	}
	return height
}

// AbsoluteBounds traverses the fragment tree starting at root and computes the absolute
// bounding rectangle of the target node. Returns the rect and true if found, or a zero
// rect and false if the node is not present in the tree.
func AbsoluteBounds(root *Fragment, target Node) (Rect, bool) {
	if root == nil {
		return Rect{}, false
	}
	if root.Node == target {
		return Rect{Origin: Point{X: 0, Y: 0}, Size: root.Size}, true
	}
	for _, childLink := range root.Children {
		if rect, found := AbsoluteBounds(childLink.Fragment, target); found {
			// Add this link's offset to the child's absolute origin.
			rect.Origin.X += childLink.Offset.X
			rect.Origin.Y += childLink.Offset.Y
			return rect, true
		}
	}
	return Rect{}, false
}

// ScrolledAbsoluteBounds returns the absolute bounding box of target, shifted
// by all ancestor scroll offsets and clipped by all ancestor overflow regions.
//
// It returns:
//   - rect: the absolute border-box of target (scrolled).
//   - clip: the absolute content-box clip rectangle of the nearest clipping
//     ancestor (intersected with all further clipping ancestors).
//   - found: true if target was found in the subtree.
func ScrolledAbsoluteBounds(root *Fragment, target Node) (rect Rect, clip Rect, found bool) {
	return scrolledAbsoluteBounds(root, target, Point{X: 0, Y: 0}, InfiniteRect(), nil, 1)
}

func ScrolledAbsoluteBoundsPath(root *Fragment, target Node, path []Node) (rect Rect, clip Rect, found bool) {
	return ScrolledBoundsAtScale(root, target, path, 1)
}

// ScrolledBoundsAtScale translates logical scroll offsets to quanta while walking the fragment path.
func ScrolledBoundsAtScale(root *Fragment, target Node, path []Node, scale float32) (Rect, Rect, bool) {
	return scrolledAbsoluteBounds(root, target, Point{}, InfiniteRect(), path, scale)
}

type scrollableElement interface {
	Scroll() (x, y float32)
}

func scrolledAbsoluteBounds(frag *Fragment, target Node, origin Point, currentClip Rect, path []Node, scale float32) (Rect, Rect, bool) {
	if frag == nil {
		return Rect{}, Rect{}, false
	}

	// 1. If this is the target, we found it.
	if frag.Node == target {
		return Rect{Origin: origin, Size: frag.Size}, currentClip, true
	}

	// Pruning check: only recurse if frag.Node is in the path (or is an anonymous layout wrapper).
	if len(path) > 0 && frag.Node != nil && !frag.Node.IsAnonymous() {
		inPath := slices.Contains(path, frag.Node)
		if !inPath {
			return Rect{}, Rect{}, false
		}
	}

	childBase, newClip := frag.childViewport(origin, currentClip, scale)

	// 4. Recurse.
	for _, childLink := range frag.Children {
		childOrigin := Point{
			X: childBase.X + childLink.Offset.X,
			Y: childBase.Y + childLink.Offset.Y,
		}
		if r, c, found := scrolledAbsoluteBounds(childLink.Fragment, target, childOrigin, newClip, path, scale); found {
			return r, c, true
		}
	}

	return Rect{}, Rect{}, false
}

// ChildClip intersects the parent clip with the padding box minus gutters
// on each non-visible axis.
func (f *Fragment) ChildClip(s *Style, origin Point, parent Rect) Rect {
	b, bars := s.BorderWidth, f.ScrollbarSize()
	clip := parent
	if s.OverflowX != OverflowVisible {
		clip.Origin.X = origin.X + b.Left
		clip.Size.Width = max(0, f.Size.Width-b.Left-b.Right-bars.Width)
	}
	if s.OverflowY != OverflowVisible {
		clip.Origin.Y = origin.Y + b.Top
		clip.Size.Height = max(0, f.Size.Height-b.Top-b.Bottom-bars.Height)
	}
	return parent.Intersect(clip)
}

// ChildViewport returns the scrolled origin and clip for a fragment's children.
func (f *Fragment) ChildViewport(origin Point, currentClip Rect) (Point, Rect) {
	return f.childViewport(origin, currentClip, 1)
}

// ChildViewportAtScale is ChildViewport for ports whose layout quanta are a
// fixed multiple of logical scroll units (scale = quanta per logical unit).
func (f *Fragment) ChildViewportAtScale(origin Point, currentClip Rect, scale float32) (Point, Rect) {
	return f.childViewport(origin, currentClip, scale)
}

func (f *Fragment) childViewport(origin Point, currentClip Rect, scale float32) (Point, Rect) {
	newClip := currentClip
	var scrollX, scrollY Unit

	if f.Node != nil && f.Node.LayoutStyle() != nil {
		s := f.Node.LayoutStyle()
		clipX := s.OverflowX != OverflowVisible
		clipY := s.OverflowY != OverflowVisible

		if clipX || clipY {
			newClip = f.ChildClip(s, origin, currentClip)
		}

		// 3. Compute scroll translation if this is a scroll container.
		// overflow:clip is included: it creates a clip boundary and supports
		// programmatic scroll offsets even without scrollbars.
		isScrollX := s.OverflowX == OverflowScroll || s.OverflowX == OverflowAuto || s.OverflowX == OverflowHidden || s.OverflowX == OverflowClip
		isScrollY := s.OverflowY == OverflowScroll || s.OverflowY == OverflowAuto || s.OverflowY == OverflowHidden || s.OverflowY == OverflowClip

		if (isScrollX || isScrollY) && f.Node.LogicalNode() != nil {
			if el, ok := f.Node.LogicalNode().(scrollableElement); ok {
				rawX, rawY := el.Scroll()
				maxSX, maxSY := MaxScroll(f)
				scrollX = Unit(max(0, min(rawX*scale, float32(maxSX))))
				scrollY = Unit(max(0, min(rawY*scale, float32(maxSY))))
			}
		}
	}

	origin.X -= scrollX
	origin.Y -= scrollY
	return origin, newClip
}

// MaxScroll calculates the maximum horizontal and vertical scroll offsets
// for a fragment, clamped to its content extent.
func MaxScroll(frag *Fragment) (x, y Unit) {
	if frag == nil || frag.Node == nil || frag.Node.LayoutStyle() == nil {
		return 0, 0
	}

	decor := frag.layoutMetrics().ResolveDecorations(frag.Node, frag.HasScrollbarX, frag.HasScrollbarY)
	viewport := decor.ViewportSize(frag.Size)

	// Content extent (union of child fragments).
	var extentW, extentH Unit
	for _, childLink := range frag.Children {
		extentW = max(extentW, childLink.Offset.X+childLink.Fragment.Size.Width-decor.Insets.Left)
		extentH = max(extentH, childLink.Offset.Y+childLink.Fragment.Size.Height-decor.Insets.Top)
	}

	maxSX := max(0, extentW-viewport.Width)
	maxSY := max(0, extentH-viewport.Height)

	// Inputs and TextAreas (elements providing a cursor) need 1 extra cell of
	// horizontal scroll so the caret can sit after the last character.
	// We only add this if we are already overflowing or if the content
	// exactly fits, to avoid "loose" scrolling when content is smaller than viewport.
	isCursorProvider := false
	if ln := frag.Node.LogicalNode(); ln != nil {
		if el, ok := ln.(interface{ ProvidesCursor() bool }); ok {
			isCursorProvider = el.ProvidesCursor()
		}
	}
	if isCursorProvider && extentW >= viewport.Width {
		canWrap := false
		if comp := frag.Node.LayoutStyle(); comp != nil {
			canWrap = comp.WhiteSpace == WhiteSpaceNormal || comp.WhiteSpace == WhiteSpacePreWrap
		}
		if !canWrap || extentW > viewport.Width {
			maxSX += frag.layoutMetrics().CaretWidth
		}
	}

	return maxSX, maxSY
}

func (f *Fragment) layoutMetrics() LayoutMetrics {
	return f.Metrics
}

type ProbeCache interface {
	CachedProbe(ConstraintSpace) *Fragment
	SetCachedProbe(ConstraintSpace, *Fragment)
}

func (c *Context) cachedLayout(node Node, space ConstraintSpace) *Fragment {
	if c != nil && c.probing {
		if cache, ok := node.(ProbeCache); ok {
			if frag := cache.CachedProbe(space); frag != nil && frag.Metrics == c.metrics() {
				return frag
			}
		}
	}
	if frag := node.CachedLayout(space); frag != nil && frag.Metrics == c.metrics() {
		return frag
	}
	return nil
}

func (c *Context) storeLayout(node Node, space ConstraintSpace, frag *Fragment) {
	frag.Metrics = c.metrics()
	if c != nil && c.probing {
		if cache, ok := node.(ProbeCache); ok {
			cache.SetCachedProbe(space, frag)
		}
		return
	}
	node.SetCachedLayout(space, frag)
}

func (f *Fragment) ScrollbarSize() Size {
	if !f.HasScrollbarY && !f.HasScrollbarX {
		return Size{}
	}
	metrics := f.layoutMetrics()
	var s *Style
	if f.Node != nil {
		s = f.Node.LayoutStyle()
	}
	var size Size
	if f.HasScrollbarY {
		w := metrics.ScrollbarWidth
		if s != nil && s.ScrollbarWidth > 0 {
			w = s.ScrollbarWidth
		}
		size.Width = w
	}
	if f.HasScrollbarX {
		h := metrics.ScrollbarHeight
		if s != nil && s.ScrollbarHeight > 0 {
			h = s.ScrollbarHeight
		}
		size.Height = h
	}
	return size
}
