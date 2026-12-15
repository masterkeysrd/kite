package layout

import (
	"slices"
	"sync"
)

// ConstraintSpaceBuilder is a helper to construct a ConstraintSpace.
type ConstraintSpaceBuilder struct {
	space ConstraintSpace
}

// NewConstraintSpaceBuilder creates a new builder initialized with the available size.
// ContainingSpace and ContainerSpace default to zero and must be set explicitly by the caller.
func NewConstraintSpaceBuilder(availableSize Size) *ConstraintSpaceBuilder {
	return &ConstraintSpaceBuilder{
		space: ConstraintSpace{
			AvailableSize: availableSize,
		},
	}
}

// SetContainingSpace sets the parent's border-box size (ADR-018).
// KindPercent resolution uses ContainerSpace (content-box), not this field.
func (b *ConstraintSpaceBuilder) SetContainingSpace(size Size) *ConstraintSpaceBuilder {
	b.space.ContainingSpace = size
	return b
}

// SetContainerSpace sets the parent's content-box size (the available space for children
// before per-child margins are subtracted) (ADR-018).
func (b *ConstraintSpaceBuilder) SetContainerSpace(size Size) *ConstraintSpaceBuilder {
	b.space.ContainerSpace = size
	return b
}

// SetIsFixedInlineSize sets whether the inline size is fixed.
func (b *ConstraintSpaceBuilder) SetIsFixedInlineSize(fixed bool) *ConstraintSpaceBuilder {
	b.space.IsFixedInlineSize = fixed
	return b
}

// SetIsFixedBlockSize sets whether the block size is fixed.
func (b *ConstraintSpaceBuilder) SetIsFixedBlockSize(fixed bool) *ConstraintSpaceBuilder {
	b.space.IsFixedBlockSize = fixed
	return b
}

// SetIsFragmenting sets whether the node is laid out into a fragmentainer that
// continues in the next one.
func (b *ConstraintSpaceBuilder) SetIsFragmenting(fragmenting bool) *ConstraintSpaceBuilder {
	b.space.IsFragmenting = fragmenting
	return b
}

// ToConstraintSpace returns the constructed ConstraintSpace.
func (b *ConstraintSpaceBuilder) ToConstraintSpace() ConstraintSpace {
	return b.space
}

// BoxFragmentBuilder manages the state of a box fragment being built.
type BoxFragmentBuilder struct {
	node               Node
	space              ConstraintSpace
	size               Size
	children           []FragmentLink
	currentBlockOffset Unit
	breakToken         *BreakToken
	hasScrollbarX      bool
	hasScrollbarY      bool
	suppressedBorders  EdgeMask
}

var boxBuilderPool = sync.Pool{
	New: func() any {
		return &BoxFragmentBuilder{
			children: make([]FragmentLink, 0, 16),
		}
	},
}

// AcquireBoxFragmentBuilder gets a builder from the pool and initializes it.
func AcquireBoxFragmentBuilder(node Node, space ConstraintSpace) *BoxFragmentBuilder {
	comp := node.LayoutStyle()
	b := boxBuilderPool.Get().(*BoxFragmentBuilder)
	b.node = node
	b.space = space
	b.size = Size{}
	b.children = b.children[:0]
	b.currentBlockOffset = comp.BorderWidth.Top + comp.Padding.Top
	b.breakToken = nil
	b.hasScrollbarX = false
	b.hasScrollbarY = false
	b.suppressedBorders = space.SuppressedBorders
	return b
}

// NewBoxFragmentBuilder creates a new builder for the given node and constraint space.
func NewBoxFragmentBuilder(node Node, space ConstraintSpace) *BoxFragmentBuilder {
	return AcquireBoxFragmentBuilder(node, space)
}

// SetBreakToken sets the break token for the fragment.
func (b *BoxFragmentBuilder) SetBreakToken(token *BreakToken) {
	b.breakToken = token
}

// SetInlineSize sets the final inline size (width) of the fragment.
func (b *BoxFragmentBuilder) SetInlineSize(width Unit) {
	b.size.Width = b.clampInlineSize(width)
}

// SetBlockSize sets the final block size (height) of the fragment.
func (b *BoxFragmentBuilder) SetBlockSize(height Unit) {
	b.size.Height = b.clampBlockSize(height)
}

func isAnonymous(node Node) bool {
	if node == nil {
		return false
	}
	switch node.(type) {
	case *AnonymousBlock, *anonymousTableSection, *anonymousTableRow:
		return true
	default:
		return false
	}
}

func (b *BoxFragmentBuilder) clampInlineSize(width Unit) Unit {
	if b.node == nil || isAnonymous(b.node) {
		return width
	}
	comp := b.node.LayoutStyle()
	if comp == nil {
		return width
	}
	return ClampWidth(b.node, width, b.space)
}

func (b *BoxFragmentBuilder) clampBlockSize(height Unit) Unit {
	if b.node == nil || isAnonymous(b.node) {
		return height
	}
	comp := b.node.LayoutStyle()
	if comp == nil {
		return height
	}
	return ClampHeight(b.node, height, b.space)
}

// SetHasScrollbarX sets whether the fragment has a horizontal scrollbar.
func (b *BoxFragmentBuilder) SetHasScrollbarX(v bool) {
	b.hasScrollbarX = v
}

// SetHasScrollbarY sets whether the fragment has a vertical scrollbar.
func (b *BoxFragmentBuilder) SetHasScrollbarY(v bool) {
	b.hasScrollbarY = v
}

// SetSuppressedBorders records which border edges are suppressed by border-collapse.
func (b *BoxFragmentBuilder) SetSuppressedBorders(mask EdgeMask) {
	b.suppressedBorders = mask
}

// CurrentBlockOffset returns the current block-direction offset (Y).
func (b *BoxFragmentBuilder) CurrentBlockOffset() Unit {
	return b.currentBlockOffset
}

// SetBlockOffset sets the current block-direction offset (Y).
func (b *BoxFragmentBuilder) SetBlockOffset(offset Unit) {
	b.currentBlockOffset = offset
}

// AdvanceBlockOffset increases the block-direction offset (Y).
func (b *BoxFragmentBuilder) AdvanceBlockOffset(delta Unit) {
	b.currentBlockOffset += delta
}

// AddChild adds a child fragment at the specified offset.
func (b *BoxFragmentBuilder) AddChild(frag *Fragment, offset Point) {
	b.children = append(b.children, FragmentLink{
		Offset:   offset,
		Fragment: frag,
	})
}

// fragmentWithOneLink owns a fragment and its only child link for the same lifetime.
type fragmentWithOneLink struct {
	fragment Fragment
	links    [1]FragmentLink
}

// fragmentWithTwoLinks keeps both child links independent of the pooled builder.
type fragmentWithTwoLinks struct {
	fragment Fragment
	links    [2]FragmentLink
}

// ToFragment finalizes the builder and returns an immutable Fragment.
// It also returns the builder to the pool.
func (b *BoxFragmentBuilder) ToFragment() *Fragment {
	var frag *Fragment
	var children []FragmentLink
	switch len(b.children) {
	case 1:
		box := new(fragmentWithOneLink)
		box.links[0] = b.children[0]
		frag, children = &box.fragment, box.links[:]
	case 2:
		box := new(fragmentWithTwoLinks)
		copy(box.links[:], b.children)
		frag, children = &box.fragment, box.links[:]
	default:
		frag = new(Fragment)
		if len(b.children) > 0 {
			children = slices.Clone(b.children)
		}
	}
	*frag = Fragment{
		Node:              b.node,
		Size:              b.size,
		Children:          children,
		BreakToken:        b.breakToken,
		HasScrollbarX:     b.hasScrollbarX,
		HasScrollbarY:     b.hasScrollbarY,
		SuppressedBorders: b.suppressedBorders,
		TablePerimeter:    b.space.TablePerimeter,
	}
	b.node = nil
	b.breakToken = nil
	for i := range b.children {
		b.children[i] = FragmentLink{}
	}
	boxBuilderPool.Put(b)
	return frag
}
