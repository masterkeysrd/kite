package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/tui"

	"github.com/masterkeysrd/kite/core/dom"

	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/ports/tui/style"
)

type mockNode struct {
	layout.Node
	style    *style.Computed
	children []layout.Node
}

func (m *mockNode) LayoutStyle() *layout.Style {
	projected := tui.LayoutStyle(m.style)
	return &projected
}

func (m *mockNode) FirstLayoutChild() layout.Node {
	if len(m.children) == 0 {
		return nil
	}
	return m.children[0]
}

func (m *mockNode) NextLayoutSibling(child layout.Node) layout.Node {
	for i, c := range m.children {
		if c == child {
			if i+1 < len(m.children) {
				return m.children[i+1]
			}
			break
		}
	}
	return nil
}

func (m *mockNode) LogicalNode() dom.Node                                               { return nil }
func (m *mockNode) IsDirtyLayout() bool                                                 { return false }
func (m *mockNode) ClearDirtyLayout()                                                   {}
func (m *mockNode) Fragment() *layout.Fragment                                          { return nil }
func (m *mockNode) CachedLayout(space layout.ConstraintSpace) *layout.Fragment          { return nil }
func (m *mockNode) SetCachedLayout(space layout.ConstraintSpace, frag *layout.Fragment) {}
func (m *mockNode) CachedMinMaxSizes(metrics layout.LayoutMetrics) (layout.MinMaxSizes, bool) {
	return layout.MinMaxSizes{}, false
}
func (m *mockNode) SetCachedMinMaxSizes(metrics layout.LayoutMetrics, sizes layout.MinMaxSizes) {}
func (m *mockNode) CachedBlockSize(metrics layout.LayoutMetrics, width layout.Unit) (layout.Unit, bool) {
	return 0, false
}
func (m *mockNode) SetCachedBlockSize(metrics layout.LayoutMetrics, width, height layout.Unit) {}
func (m *mockNode) SetOffset(p layout.Point)                                                   {}

func TestFlexGapInColumn(t *testing.T) {
	// Create a column flex container with 2 children and a gap.
	// Container height should be sum of children heights + gap.

	child1 := &mockNode{
		style: &style.Computed{
			Display: style.DisplayBlock,
			Height:  style.Cells(1),
			Width:   style.Cells(10),
			Flex:    style.FlexItemValue{Grow: 0, Shrink: 1, Basis: style.Auto},
		},
	}
	child2 := &mockNode{
		style: &style.Computed{
			Display: style.DisplayBlock,
			Height:  style.Cells(1),
			Width:   style.Cells(10),
			Flex:    style.FlexItemValue{Grow: 0, Shrink: 1, Basis: style.Auto},
		},
	}

	container := &mockNode{
		style: &style.Computed{
			Display:       style.DisplayFlex,
			FlexDirection: style.FlexColumn,
			Gap:           style.Gap(1, 0), // Row gap 1, Column gap 0
			Height:        style.Auto,
			Width:         style.Cells(20),
		},
		children: []layout.Node{child1, child2},
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(container)
	frag := algo.Layout(nil, container, space)

	// Expected height: 1 (child1) + 1 (gap) + 1 (child2) = 3
	if frag.Size.Height != 3 {
		t.Errorf("Expected height 3, got %d", frag.Size.Height)
	}

	// Check child offsets
	if len(frag.Children) != 2 {
		t.Fatalf("Expected 2 children fragments, got %d", len(frag.Children))
	}

	if frag.Children[0].Offset.Y != 0 {
		t.Errorf("Child 1 offset.Y should be 0, got %d", frag.Children[0].Offset.Y)
	}
	if frag.Children[1].Offset.Y != 2 {
		t.Errorf("Child 2 offset.Y should be 2 (1 child + 1 gap), got %d", frag.Children[1].Offset.Y)
	}
}

func TestFlexJustifyBetweenNegativeSpace(t *testing.T) {
	// Create a row flex container with 2 children and NO space left.
	// JustifyBetween should fallback to JustifyStart and use minimum gaps.

	child1 := &mockNode{
		style: &style.Computed{
			Display: style.DisplayBlock,
			Height:  style.Cells(1),
			Width:   style.Cells(10),
			Flex:    style.FlexItemValue{Grow: 0, Shrink: 0, Basis: style.Auto},
		},
	}
	child2 := &mockNode{
		style: &style.Computed{
			Display: style.DisplayBlock,
			Height:  style.Cells(1),
			Width:   style.Cells(10),
			Flex:    style.FlexItemValue{Grow: 0, Shrink: 0, Basis: style.Auto},
		},
	}

	container := &mockNode{
		style: &style.Computed{
			Display:        style.DisplayFlex,
			FlexDirection:  style.FlexRow,
			Gap:            style.Gap(0, 2), // Row gap 0, Column gap 2
			Height:         style.Cells(1),
			Width:          style.Cells(15), // Total needed: 10 + 2 + 10 = 22. Overflow!
			JustifyContent: style.JustifyBetween,
		},
		children: []layout.Node{child1, child2},
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(15, 1)).ToConstraintSpace()
	algo := layout.GetAlgorithm(container)
	frag := algo.Layout(nil, container, space)

	// Check child offsets
	if len(frag.Children) != 2 {
		t.Fatalf("Expected 2 children fragments, got %d", len(frag.Children))
	}

	if frag.Children[0].Offset.X != 0 {
		t.Errorf("Child 1 offset.X should be 0, got %d", frag.Children[0].Offset.X)
	}
	// Expected offset for Child 2: 10 (Child 1) + 2 (Gap) = 12.
	if frag.Children[1].Offset.X != 12 {
		t.Errorf("Child 2 offset.X should be 12 (10 child + 2 gap), got %d", frag.Children[1].Offset.X)
	}
}

func TestFlexSqueezedHeight(t *testing.T) {
	// Create a row flex container with 1 item of height 1.
	// Container is squeezed to height 0.
	// It should NOT fragment and return empty, but instead return the item (overflowing).

	child := &mockNode{
		style: &style.Computed{
			Display: style.DisplayBlock,
			Height:  style.Cells(1),
			Width:   style.Cells(10),
			Flex:    style.FlexItemValue{Grow: 0, Shrink: 1, Basis: style.Auto},
		},
	}

	container := &mockNode{
		style: &style.Computed{
			Display:       style.DisplayFlex,
			FlexDirection: style.FlexRow,
			Height:        style.Auto,
			Width:         style.Cells(10),
		},
		children: []layout.Node{child},
	}

	// Squeezed height = 0
	space := layout.NewConstraintSpaceBuilder(layout.Sz(10, 0)).
		SetIsFixedBlockSize(true).
		ToConstraintSpace()

	algo := layout.GetAlgorithm(container)
	frag := algo.Layout(nil, container, space)

	// Check if child is present
	if len(frag.Children) == 0 {
		t.Fatalf("Expected at least one child fragment even when squeezed, got 0")
	}
}

func TestFlexColumnGap(t *testing.T) {
	// Create a column flex container with 3 items and a gap of 1.
	// Each item is 2 high.
	// Total height should be 2*3 + 1*2 = 8.

	child1 := &mockNode{
		style: &style.Computed{
			Display: style.DisplayBlock,
			Height:  style.Cells(2),
			Width:   style.Cells(10),
			Flex:    style.FlexItemValue{Grow: 0, Shrink: 0, Basis: style.Auto},
		},
	}
	child2 := &mockNode{
		style: &style.Computed{
			Display: style.DisplayBlock,
			Height:  style.Cells(2),
			Width:   style.Cells(10),
			Flex:    style.FlexItemValue{Grow: 0, Shrink: 0, Basis: style.Auto},
		},
	}
	child3 := &mockNode{
		style: &style.Computed{
			Display: style.DisplayBlock,
			Height:  style.Cells(2),
			Width:   style.Cells(10),
			Flex:    style.FlexItemValue{Grow: 0, Shrink: 0, Basis: style.Auto},
		},
	}

	container := &mockNode{
		style: &style.Computed{
			Display:       style.DisplayFlex,
			FlexDirection: style.FlexColumn,
			Gap:           style.Gap(1, 0), // Row gap 1
			Height:        style.Auto,
			Width:         style.Cells(10),
		},
		children: []layout.Node{child1, child2, child3},
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(10, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(container)
	frag := algo.Layout(nil, container, space)

	if frag.Size.Height != 8 {
		t.Errorf("Expected height 8, got %d", frag.Size.Height)
	}

	if len(frag.Children) != 3 {
		t.Fatalf("Expected 3 children, got %d", len(frag.Children))
	}

	// Item 1: Y=0
	// Item 2: Y=3 (2+1)
	// Item 3: Y=6 (3+2+1)
	if frag.Children[1].Offset.Y != 3 {
		t.Errorf("Child 2 offset.Y should be 3, got %d", frag.Children[1].Offset.Y)
	}
	if frag.Children[2].Offset.Y != 6 {
		t.Errorf("Child 3 offset.Y should be 6, got %d", frag.Children[2].Offset.Y)
	}
}

func TestFlexNestedHeight(t *testing.T) {
	// Create a column flex container with an inner column flex container.
	// Inner container has 2 items of height 1 and gap 1. Height should be 3.
	// Outer container should see the inner one as 3 high.

	child1 := &mockNode{
		style: &style.Computed{
			Display: style.DisplayBlock,
			Height:  style.Cells(1),
			Width:   style.Cells(10),
			Flex:    style.FlexItemValue{Grow: 0, Shrink: 0, Basis: style.Auto},
		},
	}
	child2 := &mockNode{
		style: &style.Computed{
			Display: style.DisplayBlock,
			Height:  style.Cells(1),
			Width:   style.Cells(10),
			Flex:    style.FlexItemValue{Grow: 0, Shrink: 0, Basis: style.Auto},
		},
	}

	inner := &mockNode{
		style: &style.Computed{
			Display:       style.DisplayFlex,
			FlexDirection: style.FlexColumn,
			Gap:           style.Gap(1, 0), // Row gap 1
			Height:        style.Auto,
			Width:         style.Cells(10),
			Flex:          style.FlexItemValue{Grow: 0, Shrink: 0, Basis: style.Auto},
		},
		children: []layout.Node{child1, child2},
	}

	outer := &mockNode{
		style: &style.Computed{
			Display:       style.DisplayFlex,
			FlexDirection: style.FlexColumn,
			Height:        style.Auto,
			Width:         style.Cells(20),
		},
		children: []layout.Node{inner},
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(outer)
	frag := algo.Layout(nil, outer, space)

	// Inner should be 3 high. Outer should be 3 high.
	if frag.Size.Height != 3 {
		t.Errorf("Expected outer height 3, got %d", frag.Size.Height)
	}

	if len(frag.Children) != 1 {
		t.Fatalf("Expected 1 child in outer, got %d", len(frag.Children))
	}

	innerFrag := frag.Children[0].Fragment
	if innerFrag.Size.Height != 3 {
		t.Errorf("Expected inner height 3, got %d", innerFrag.Size.Height)
	}
}
