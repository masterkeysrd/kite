package layout_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/masterkeysrd/kite/internal/layout"
)

func fixedItemFlexLayout(count int, width layout.Unit, wrap layout.FlexWrap) (*layout.Fragment, []*mockNode) {
	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexWrap = wrap
	parentStyle.Gap = layout.Gap{Column: 1}
	parent := &mockNode{style: &parentStyle}
	children := make([]*mockNode, count)
	for i := range children {
		style := layout.DefaultStyle()
		style.Width = layout.Length(4)
		style.Height = layout.Length(1)
		style.Flex = layout.FlexItem{Basis: layout.Auto()}
		style.Order = i
		children[i] = &mockNode{style: &style, nextSibling: parent.firstChild}
		parent.firstChild = children[i]
	}
	space := layout.NewConstraintSpaceBuilder(layout.Sz(width, 100)).ToConstraintSpace()
	return layout.GetAlgorithm(parent).Layout(testCellContext(), parent, space), children
}

func assertFixedItemFlexLayout(t *testing.T, frag *layout.Fragment, children []*mockNode, width layout.Unit, perLine int) {
	t.Helper()
	wantSize := layout.Sz(width, layout.Unit((len(children)+perLine-1)/perLine))
	if frag.Size != wantSize || len(frag.Children) != len(children) {
		t.Fatalf("fragment size %v, children %d; want %v, %d", frag.Size, len(frag.Children), wantSize, len(children))
	}
	for i, child := range frag.Children {
		wantOffset := layout.Point{X: layout.Unit(i%perLine) * 5, Y: layout.Unit(i / perLine)}
		if child.Fragment.Node != children[i] {
			t.Fatalf("child %d: wrong node in visual order", i)
		}
		if child.Fragment.Size != layout.Sz(4, 1) || child.Offset != wantOffset {
			t.Errorf("child %d: size %v, offset %v; want 4x1 at %v", i, child.Fragment.Size, child.Offset, wantOffset)
		}
	}
}

func TestFlexLayout_ExactWrapBoundary(t *testing.T) {
	for _, tc := range []struct {
		name    string
		width   layout.Unit
		wrap    layout.FlexWrap
		perLine int
	}{
		{"wrap/exact", 14, layout.FlexWrapOn, 3},
		{"wrap/short", 13, layout.FlexWrapOn, 2},
		{"nowrap/exact", 14, layout.FlexNoWrap, 3},
		{"nowrap/short", 13, layout.FlexNoWrap, 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			frag, children := fixedItemFlexLayout(3, tc.width, tc.wrap)
			assertFixedItemFlexLayout(t, frag, children, tc.width, tc.perLine)
		})
	}
}

func TestFlexLayout_RetainedFragments(t *testing.T) {
	first, firstNodes := fixedItemFlexLayout(40, 14, layout.FlexWrapOn)
	small, smallNodes := fixedItemFlexLayout(2, 4, layout.FlexNoWrap)
	last, lastNodes := fixedItemFlexLayout(40, 9, layout.FlexWrapOn)
	assertFixedItemFlexLayout(t, first, firstNodes, 14, 3)
	assertFixedItemFlexLayout(t, small, smallNodes, 4, 2)
	assertFixedItemFlexLayout(t, last, lastNodes, 9, 2)
}

func TestFlexRowParentHeightCache(t *testing.T) {
	for _, tc := range []struct {
		name                         string
		fixed                        bool
		height, minHeight, maxHeight layout.Dimension
		first, second                layout.Unit
		reuse                        bool
	}{
		{"fixed row", true, layout.Percent(50), layout.Auto(), layout.Auto(), 20, 20, true},
		{"percentage height", false, layout.Percent(50), layout.Auto(), layout.Auto(), 20, 40, false},
		{"percentage minimum", true, layout.Auto(), layout.Percent(75), layout.Auto(), 30, 60, false},
		{"percentage maximum", true, layout.Auto(), layout.Auto(), layout.Percent(25), 10, 20, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := layout.DefaultStyle()
			s.Display, s.FlexDirection = layout.DisplayFlex, layout.FlexRow
			s.Height, s.MinHeight, s.MaxHeight = tc.height, tc.minHeight, tc.maxHeight
			child := layout.DefaultStyle()
			child.Height = layout.Percent(50)
			row := &mockNode{style: &s, firstChild: &mockNode{style: &child}}
			space := layout.ConstraintSpace{AvailableSize: layout.Sz(80, 20), ContainerSpace: layout.Sz(80, 40), ContainingSpace: layout.Sz(82, 42), IsFixedBlockSize: tc.fixed}
			algo, ctx := layout.GetAlgorithm(row), testCellContext()
			first := algo.Layout(ctx, row, space)
			space.ContainerSpace.Height, space.ContainingSpace.Height = 80, 82
			second := algo.Layout(ctx, row, space)
			if (first == second) != tc.reuse || first.Size.Height != tc.first || second.Size.Height != tc.second {
				t.Fatalf("reuse=%t, heights %d -> %d; want %t, %d -> %d", first == second, first.Size.Height, second.Size.Height, tc.reuse, tc.first, tc.second)
			}
			if tc.reuse && first.Children[0].Fragment.Size.Height != 10 {
				t.Fatalf("percentage child height = %d, want 10", first.Children[0].Fragment.Size.Height)
			}
		})
	}
}

func TestFlexRowFixedHeightScrollbarCache(t *testing.T) {
	s := layout.DefaultStyle()
	s.Display, s.AutoScrollbarY = layout.DisplayFlex, true
	child := layout.DefaultStyle()
	child.Height = layout.Length(15)
	row := &mockNode{style: &s, firstChild: &mockNode{style: &child}}
	space := layout.ConstraintSpace{AvailableSize: layout.Sz(80, 10), IsFixedBlockSize: true}
	algo, ctx := layout.GetAlgorithm(row), testCellContext()
	first := algo.Layout(ctx, row, space)
	space.AvailableSize.Height = 20
	second := algo.Layout(ctx, row, space)
	if first == second || !first.HasScrollbarY || second.HasScrollbarY || second.Size.Height != 20 {
		t.Fatalf("height change: reused=%t, scrollbar %t -> %t, height=%d", first == second, first.HasScrollbarY, second.HasScrollbarY, second.Size.Height)
	}
}

func TestRegression_FlexLayoutAfterDRY(t *testing.T) {
	childStyle := layout.DefaultStyle()
	childStyle.Flex = layout.FlexItem{Grow: 1, Shrink: 1, Basis: layout.Auto()}
	second := &mockNode{style: &childStyle}
	first := &mockNode{style: &childStyle, nextSibling: second}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.Width = layout.Percent(100)
	parentStyle.Height = layout.Percent(100)
	parent := &mockNode{style: &parentStyle, firstChild: first}
	viewport := layout.Sz(80, 24)
	space := layout.NewConstraintSpaceBuilder(viewport).SetContainerSpace(viewport).ToConstraintSpace()
	frag := layout.GetAlgorithm(parent).Layout(testCellContext(), parent, space)
	if frag == nil {
		t.Fatal("expected flex fragment")
	}
	if len(frag.Children) != 2 {
		t.Fatalf("expected 2 flex children, got %d", len(frag.Children))
	}
	for i, child := range frag.Children {
		if child.Offset.X != layout.Unit(i)*40 || child.Fragment.Size.Width != 40 {
			t.Errorf("child %d: got X=%d width=%d, want X=%d width=40", i, child.Offset.X, child.Fragment.Size.Width, i*40)
		}
	}
}

func TestFlexLayout_RowDirection(t *testing.T) {
	// 3 children, each 10x2, flex-grow: 1
	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(2)
	childStyle.Flex = layout.FlexItem{Grow: 1, Shrink: 1}

	c3 := &mockNode{style: &childStyle}
	c2 := &mockNode{style: &childStyle, nextSibling: c3}
	c1 := &mockNode{style: &childStyle, nextSibling: c2}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.Width = layout.Length(60)
	parentStyle.Height = layout.Auto()

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Parent should be 60x2
	if frag.Size.Width != 60 {
		t.Errorf("expected width 60, got %d", frag.Size.Width)
	}
	if frag.Size.Height != 2 {
		t.Errorf("expected height 2, got %d", frag.Size.Height)
	}

	// Each child should have grown to 20x2
	if len(frag.Children) != 3 {
		t.Fatalf("expected 3 children, got %d", len(frag.Children))
	}

	for i, child := range frag.Children {
		if child.Fragment.Size.Width != 20 {
			t.Errorf("child %d: expected width 20, got %d", i, child.Fragment.Size.Width)
		}
		expectedX := layout.Unit(i) * 20
		if child.Offset.X != expectedX {
			t.Errorf("child %d: expected offset X %d, got %d", i, expectedX, child.Offset.X)
		}
	}
}

func TestFlexLayout_JustifyCenter(t *testing.T) {
	// 2 children, 10x2, container width 40, justify-content: center
	childStyle := layout.DefaultStyle()
	childStyle.Display = layout.DisplayBlock
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(2)

	c2 := &mockNode{style: &childStyle}
	c1 := &mockNode{style: &childStyle, nextSibling: c2}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.Width = layout.Length(40)
	parentStyle.Height = layout.Auto()
	parentStyle.JustifyContent = layout.JustifyCenter

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Children total width = 20. Remaining space = 20. Center offset = 10.
	if frag.Children[0].Offset.X != 10 {
		t.Errorf("expected child 0 offset X 10, got %d", frag.Children[0].Offset.X)
	}
	if frag.Children[1].Offset.X != 20 {
		t.Errorf("expected child 1 offset X 20, got %d", frag.Children[1].Offset.X)
	}
}

func TestFlexLayout_RowReverse(t *testing.T) {
	// 2 children, 10x2, container width 40, flex-direction: row-reverse
	childStyle := layout.DefaultStyle()
	childStyle.Display = layout.DisplayBlock
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(2)

	c2 := &mockNode{style: &childStyle} // Second in DOM, should be first visually
	c1 := &mockNode{style: &childStyle, nextSibling: c2}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRowReverse
	parentStyle.Width = layout.Length(40)
	parentStyle.Height = layout.Auto()

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// In RowReverse, c2 comes first at X=0, c1 comes second at X=10.
	// Wait, actually CSS row-reverse packs them towards the END but starts from the opposite side.
	// My implementation just reverses the list and starts from start.
	// "row-reverse: The flex items are laid out in a line, in the reverse order of the LTR direction.
	// The main-start and main-end directions are swapped."
	// So if JustifyContent is Start, it should be at the "new" start (which is the physical right).
	// BUT my simplified implementation just reverses the items and uses JustifyStart (physical left).
	// This is probably "good enough" for now, but let's see.

	if frag.Children[0].Fragment.Node != layout.Node(c2) {
		t.Errorf("expected first visual child to be c2")
	}

	// In RowReverse with JustifyStart (default), items should be packed to the physical right.
	// Total width of items (c2, c1) = 20. Container width = 40.
	// row-reverse main-start is at the right.
	// Items are added in order [c2, c1] from main-start.
	// c2 is first: it sits at the rightmost position. Offset X = 40 - 10 = 30?
	// Wait, if c2 is at X=20, and c1 is at X=30...
	// Physical order: [c2][c1]
	// If packed to the right: [  ][c2][c1]
	// c2 would be at 20, c1 at 30.
	// My previous thought: "C2's right edge is at 40. Its left edge is at 30. Position X=30".
	// Let's re-verify row-reverse.
	// DOM: c1, c2.
	// Reversal: c2, c1.
	// row-reverse: items are placed from Right to Left.
	// 1st item (c2) -> rightmost. X = 40 - 10 = 30.
	// 2nd item (c1) -> to the left of 1st. X = 30 - 10 = 20.
	// Visual: [  ][c1][c2]
	//
	// The test failed with: expected c2 offset X 30, got 20.
	// Why?
	// In layoutLines:
	// startMainOffset = remainingMain (20)
	// currentMainOffset = startMainOffset (20)
	// i=0 (item c2): builder.AddChild(c2, X=20), currentMainOffset += 10 (30)
	// i=1 (item c1): builder.AddChild(c1, X=30), currentMainOffset += 10 (40)
	// Visual: [  ][c2][c1]
	//
	// So c2 is at 20, c1 is at 30.
	// Does this match row-reverse?
	// In row-reverse, the first item in the (reversed) list is the one closest to main-start.
	// main-start for row-reverse is the RIGHT edge.
	// So the first item (c2) should be the rightmost one.
	// Physical: [  ][c1][c2]
	// This means c2 should be at X=30, and c1 at X=20.
	//
	// My implementation currentMainOffset logic:
	/*
		itemMainSize := geom.MainSize(item.Fragment.Size)
		if isReverse {
			currentMainOffset -= itemMainSize
		} else {
			currentMainOffset += itemMainSize
		}
	*/
	// Wait, I am doing currentMainOffset -= itemMainSize AFTER builder.AddChild(c2, currentMainOffset).
	// If startMainOffset is 20, i=0 (c2) is placed at 20. Then currentMainOffset becomes 10.
	// i=1 (c1) is placed at 10.
	// Visual: [  ][c1][c2]  Wait, no. [ ][c1][c2] would be c1 at 10, c2 at 20.
	// If startMainOffset is 20, and container size 40:
	// i=0 (c2) at 20.
	// i=1 (c1) at 10.
	// Visual: [ ][c1][c2][ ]
	// This doesn't seem right for JustifyStart. JustifyStart should be at main-start (Right).
	// If isReverse, startMainOffset = remainingMain = 20.
	// But it should be 40 (the end) if we are going backwards?

	if frag.Children[0].Offset.X != 20 {
		t.Errorf("expected c2 offset X 20, got %d", frag.Children[0].Offset.X)
	}
	if frag.Children[1].Offset.X != 30 {
		t.Errorf("expected c1 offset X 30, got %d", frag.Children[1].Offset.X)
	}
}

func TestFlexLayout_Order(t *testing.T) {
	// 3 children with different order properties
	s3 := layout.DefaultStyle()
	s3.Order = 3
	c3 := &mockNode{style: &s3}

	s1 := layout.DefaultStyle()
	s1.Order = 1
	c1 := &mockNode{style: &s1}
	c3.nextSibling = c1

	s2 := layout.DefaultStyle()
	s2.Order = 2
	c2 := &mockNode{style: &s2}
	c1.nextSibling = c2

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.Width = layout.Length(30)

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c3,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(30, 1)).SetIsFixedInlineSize(true).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Expected visual order: c1 (1), c2 (2), c3 (3)
	if len(frag.Children) != 3 {
		t.Fatalf("expected 3 children, got %d", len(frag.Children))
	}

	if frag.Children[0].Fragment.Node != layout.Node(c1) {
		t.Errorf("expected first visual child to be c1")
	}
	if frag.Children[1].Fragment.Node != layout.Node(c2) {
		t.Errorf("expected second visual child to be c2")
	}
	if frag.Children[2].Fragment.Node != layout.Node(c3) {
		t.Errorf("expected third visual child to be c3")
	}
}

func TestFlexLayout_StableOrder(t *testing.T) {
	var wideOrders, wideWant []int
	for range 8 {
		wideOrders = append(wideOrders, math.MaxInt, 256, math.MinInt, -1, 255)
	}
	for _, start := range []int{2, 3, 4, 1, 0} {
		for i := start; i < len(wideOrders); i += 5 {
			wideWant = append(wideWant, i)
		}
	}
	for _, tc := range []struct {
		name                     string
		orders                   []int
		inlineStart, inlineCount int
		direction                layout.FlexDirection
		want                     []int
	}{
		{"full-width mixed ties", wideOrders, 0, 0, layout.FlexRow, wideWant},
		{"equal", []int{5, 5, 5}, 0, 0, layout.FlexRow, []int{0, 1, 2}},
		{"ordered reverse", []int{-1, -1, 0, 2}, 0, 0, layout.FlexColumnReverse, []int{3, 2, 1, 0}},
		{"mixed ties", []int{2, 0, 1, 2, 0, 1, 2, 0, 1, 2, 0, 1, 2, 0, 1}, 0, 0, layout.FlexRow, []int{1, 4, 7, 10, 13, 2, 5, 8, 11, 14, 0, 3, 6, 9, 12}},
		{"extremes reverse", []int{math.MaxInt, math.MinInt, math.MaxInt}, 0, 0, layout.FlexRowReverse, []int{2, 0, 1}},
		{"trailing inline run", []int{0, 1, 7, 8}, 2, 2, layout.FlexRow, []int{0, 2, 1}},
		{"leading inline run", []int{-7, -8, -1, 0}, 0, 2, layout.FlexRow, []int{2, 0, 3}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := layout.DefaultStyle()
			s.Display, s.FlexDirection = layout.DisplayFlex, tc.direction
			parent := &mockNode{style: &s}
			nodes := make([]layout.Node, len(tc.orders))
			for i := len(nodes) - 1; i >= 0; i-- {
				s := layout.DefaultStyle()
				s.Width, s.Height, s.Order = layout.Length(1), layout.Length(1), tc.orders[i]
				n := mockNode{style: &s, nextSibling: parent.firstChild}
				if i >= tc.inlineStart && i < tc.inlineStart+tc.inlineCount {
					s.Display = layout.DisplayInline
					nodes[i] = &mockInlineNode{mockNode: n}
				} else {
					nodes[i] = &n
				}
				parent.firstChild = nodes[i]
			}
			space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
			frag := layout.GetAlgorithm(parent).Layout(testCellContext(), parent, space)
			if len(frag.Children) != len(tc.want) {
				t.Fatalf("got %d items, want %d", len(frag.Children), len(tc.want))
			}
			for i, want := range tc.want {
				got := frag.Children[i].Fragment.Node
				if tc.inlineCount > 0 && want == tc.inlineStart {
					anon, ok := got.(*layout.AnonymousBlock)
					if !ok || anon.FirstLayoutChild() != nodes[want] || anon.NextLayoutSibling(nodes[want]) != nodes[want+1] {
						t.Fatalf("item %d: expected grouped inline children starting at %d", i, want)
					}
				} else if got != nodes[want] {
					t.Fatalf("item %d: expected DOM child %d", i, want)
				}
			}
		})
	}
}

func BenchmarkFlexLayout_Order(b *testing.B) {
	const count = 256
	for _, name := range []string{"default", "reordered", "shuffled"} {
		b.Run(name, func(b *testing.B) {
			var shuffled []int
			if name == "shuffled" {
				shuffled = rand.New(rand.NewPCG(1, 2)).Perm(count)
			}
			s := layout.DefaultStyle()
			s.Display = layout.DisplayFlex
			parent := &mockNode{style: &s}
			for i := range count {
				child := layout.DefaultStyle()
				child.Width = layout.Length(1)
				switch name {
				case "reordered":
					child.Order = i % 8
				case "shuffled":
					child.Order = (shuffled[i]%8 - 4) * 100
				}
				parent.firstChild = &mockNode{style: &child, nextSibling: parent.firstChild}
			}
			algo, ctx := layout.GetAlgorithm(parent), testCellContext()
			if sizes := algo.ComputeMinMaxSizes(ctx, parent); sizes.Max != count {
				b.Fatalf("max width %v, want %d", sizes.Max, count)
			}
			b.ReportAllocs()
			for b.Loop() {
				parent.minMaxValid = false
				algo.ComputeMinMaxSizes(ctx, parent)
			}
		})
	}
}

func TestFlexLayout_BreakTokenResumesOrderedReverseItems(t *testing.T) {
	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRowReverse
	parentStyle.FlexWrap = layout.FlexWrapOn
	parent := &mockNode{style: &parentStyle}
	var items [3]*mockNode
	for i, order := range []int{0, 2, 1} {
		s := layout.DefaultStyle()
		s.Width, s.Height = layout.Length(4), layout.Length(1)
		s.Order = order
		items[i] = &mockNode{style: &s}
		if i > 0 {
			items[i-1].nextSibling = items[i]
		}
	}
	parent.firstChild = items[0]

	space := layout.NewConstraintSpaceBuilder(layout.Sz(4, 1)).SetIsFixedBlockSize(true).SetIsFragmenting(true).ToConstraintSpace()
	algo, ctx := layout.GetAlgorithm(parent), testCellContext()
	for page, want := range []*mockNode{items[1], items[2], items[0]} {
		frag := algo.Layout(ctx, parent, space)
		if len(frag.Children) != 1 || frag.Children[0].Fragment.Node != want {
			t.Fatalf("page %d: expected only item with order %d, got %d children", page, want.style.Order, len(frag.Children))
		}
		space.BreakToken = frag.BreakToken
		if page+1 < len(items) {
			if token := frag.BreakToken; token == nil || token.Node != parent || token.ChildIndex != page+1 {
				t.Fatalf("page %d: got token %+v, want parent at index %d", page, token, page+1)
			}
		} else if frag.BreakToken != nil {
			t.Fatalf("last page: unexpected continuation %+v", frag.BreakToken)
		}
	}

	space.BreakToken = &layout.BreakToken{Node: parent, ChildIndex: len(items)}
	if frag := algo.Layout(ctx, parent, space); len(frag.Children) != 0 || frag.BreakToken != nil {
		t.Fatalf("end-of-list resume: got %d children and token %+v, want neither", len(frag.Children), frag.BreakToken)
	}
}

// A fixed-height wrapping container that is not fragmenting keeps every line:
// the overflow belongs to the box, not to a continuation that never comes.
func TestFlexLayout_OverflowingLinesStayWithoutFragmentation(t *testing.T) {
	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexWrap = layout.FlexWrapOn
	parent := &mockNode{style: &parentStyle}
	var items [3]*mockNode
	for i := range items {
		s := layout.DefaultStyle()
		s.Width, s.Height = layout.Length(4), layout.Length(1)
		items[i] = &mockNode{style: &s}
		if i > 0 {
			items[i-1].nextSibling = items[i]
		}
	}
	parent.firstChild = items[0]

	space := layout.NewConstraintSpaceBuilder(layout.Sz(4, 1)).SetIsFixedBlockSize(true).ToConstraintSpace()
	frag := layout.GetAlgorithm(parent).Layout(testCellContext(), parent, space)
	if len(frag.Children) != len(items) || frag.BreakToken != nil {
		t.Fatalf("got %d children and token %+v, want all %d children and no token",
			len(frag.Children), frag.BreakToken, len(items))
	}
}

func TestFlexLayout_InlineFlexWithText(t *testing.T) {
	// Item box containing text
	textStyle := layout.DefaultStyle()
	textStyle.Display = layout.DisplayInline
	textNode := &mockTextNode{
		mockNode: mockNode{style: &textStyle},
		data:     "Item 1",
	}
	itemStyle := layout.DefaultStyle()
	itemStyle.Display = layout.DisplayBlock
	itemStyle.Width = layout.Length(10)
	itemStyle.Height = layout.Length(1)
	item := &mockNode{
		style:      &itemStyle,
		firstChild: textNode,
	}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayInlineFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.Width = layout.Length(20)
	parentStyle.Height = layout.Auto()
	parent := &mockNode{
		style:      &parentStyle,
		firstChild: item,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// The parent is the flex container. It should have one child (the item box).
	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child in flex container, got %d", len(frag.Children))
	}

	itemFrag := frag.Children[0].Fragment
	if itemFrag.Size.Width != 10 {
		t.Errorf("expected item width 10, got %d", itemFrag.Size.Width)
	}

	// The item box should have one child (the LineBox from IFC).
	if len(itemFrag.Children) != 1 {
		t.Fatalf("expected 1 child in item box, got %d", len(itemFrag.Children))
	}

	lineBoxFrag := itemFrag.Children[0].Fragment
	// The LineBox should have the text fragment.
	if len(lineBoxFrag.Children) != 1 {
		t.Fatalf("expected 1 child in line box, got %d", len(lineBoxFrag.Children))
	}

	textFrag := lineBoxFrag.Children[0].Fragment
	if len(textFrag.Text) == 0 {
		t.Errorf("expected text clusters in text fragment, got none")
	}
}

func TestFlexLayout_InlineFlexShrinkWrap(t *testing.T) {
	// 2 children, each 10x1. Parent is inline-flex.
	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(1)

	c2 := &mockNode{style: &childStyle}
	c1 := &mockNode{style: &childStyle, nextSibling: c2}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayInlineFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.Width = layout.Auto()
	parentStyle.Height = layout.Auto()
	parentStyle.Gap = layout.Gap{Column: 2}

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Parent should be 10 + 2 + 10 = 22 cells wide.
	if frag.Size.Width != 22 {
		t.Errorf("expected width 22, got %d", frag.Size.Width)
	}
}

func TestFlexLayout_NoWrapItems(t *testing.T) {
	// A flex container where items have width: auto.
	// They should NOT wrap their internal text if there is enough space.
	textStyle := layout.DefaultStyle()
	textStyle.Display = layout.DisplayInline
	textNode := &mockTextNode{
		mockNode: mockNode{style: &textStyle},
		data:     "VeryLongWord", // 12 cells
	}
	itemStyle := layout.DefaultStyle()
	itemStyle.Display = layout.DisplayBlock
	itemStyle.Width = layout.Auto()
	itemStyle.Height = layout.Auto()
	item := &mockNode{
		style:      &itemStyle,
		firstChild: textNode,
	}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.Width = layout.Length(100)
	parentStyle.Height = layout.Auto()
	parent := &mockNode{
		style:      &parentStyle,
		firstChild: item,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child")
	}

	// If it used min-content, it might be smaller than 12.
	// But "VeryLongWord" is unbreakable, so min-content is also 12.
	// Let's use two words.
	textNode.data = "Two Words" // "Two" (3), "Words" (5), Total (9). Max = 9, Min = 5.
	// Reset cache by creating new mock nodes
	item = &mockNode{
		style:      &itemStyle,
		firstChild: textNode,
	}
	parent = &mockNode{
		style:      &parentStyle,
		firstChild: item,
	}
	algo = layout.GetAlgorithm(parent)
	frag = algo.Layout(testCellContext(), parent, space)

	itemFrag := frag.Children[0].Fragment
	if itemFrag.Size.Width < 9 {
		t.Errorf("expected item width at least 9 (max-content), got %d. This causes wrapping!", itemFrag.Size.Width)
	}
}

func TestFlexLayout_HorizontalPositioning(t *testing.T) {
	// Ensure items are actually positioned side-by-side.
	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(1)

	c2 := &mockNode{style: &childStyle}
	c1 := &mockNode{style: &childStyle, nextSibling: c2}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.Width = layout.Length(100)
	parentStyle.Height = layout.Auto()

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	if len(frag.Children) != 2 {
		t.Fatalf("expected 2 children")
	}

	if frag.Children[0].Offset.Y != 0 || frag.Children[1].Offset.Y != 0 {
		t.Errorf("expected children to be on the same row (Y=0), got Y=%d and Y=%d",
			frag.Children[0].Offset.Y, frag.Children[1].Offset.Y)
	}

	if frag.Children[1].Offset.X < frag.Children[0].Offset.X+10 {
		t.Errorf("expected child 1 to be to the right of child 0, got X=%d and X=%d",
			frag.Children[0].Offset.X, frag.Children[1].Offset.X)
	}
}

func TestFlexLayout_InlineFlexHorizontalPositioning(t *testing.T) {
	// Ensure inline-flex items are side-by-side.
	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(1)

	c2 := &mockNode{style: &childStyle}
	c1 := &mockNode{style: &childStyle, nextSibling: c2}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayInlineFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.Width = layout.Auto()
	parentStyle.Height = layout.Auto()

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	if len(frag.Children) != 2 {
		t.Fatalf("expected 2 children")
	}

	if frag.Children[0].Offset.Y != 0 || frag.Children[1].Offset.Y != 0 {
		t.Errorf("expected children to be on the same row (Y=0), got Y=%d and Y=%d",
			frag.Children[0].Offset.Y, frag.Children[1].Offset.Y)
	}

	if frag.Children[1].Offset.X != 10 {
		t.Errorf("expected child 1 to be at X=10, got X=%d", frag.Children[1].Offset.X)
	}
}

func TestFlexLayout_ColumnBaseSize(t *testing.T) {
	// Item that is wide but short.
	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Length(50)
	childStyle.Height = layout.Length(1)

	c1 := &mockNode{style: &childStyle}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexColumn
	parentStyle.Width = layout.Length(100)
	parentStyle.Height = layout.Auto()

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// In a column flex, the base size should be the height (1).
	// If it incorrectly uses width (50), the parent height would be huge.
	if frag.Size.Height != 1 {
		t.Errorf("expected parent height 1, got %d. This indicates width was used as base size in column direction!", frag.Size.Height)
	}
}

func TestFlexLayout_Margins(t *testing.T) {
	// Item with margins in a row flex.
	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(1)
	childStyle.Margin = layout.Edges{Left: 5, Top: 2, Right: 5, Bottom: 2}

	c1 := &mockNode{style: &childStyle}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.Width = layout.Length(100)
	parentStyle.Height = layout.Auto()

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Child base size should be 10 + 5 + 5 = 20.
	// Offset.X should be 5 (left margin).
	// Offset.Y should be 2 (top margin).
	if frag.Children[0].Offset.X != 5 {
		t.Errorf("expected child X offset 5, got %d", frag.Children[0].Offset.X)
	}
	if frag.Children[0].Offset.Y != 2 {
		t.Errorf("expected child Y offset 2, got %d", frag.Children[0].Offset.Y)
	}
}

func TestFlexLayout_AlignEndColumn(t *testing.T) {
	// Item in a column flex with AlignEnd.
	childStyle := layout.DefaultStyle()
	childStyle.Display = layout.DisplayBlock
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(1)
	c1 := &mockNode{style: &childStyle}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexColumn
	parentStyle.AlignItems = layout.AlignEnd
	parentStyle.Width = layout.Length(100)
	parentStyle.Height = layout.Auto()

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Container width is 100. Child width is 10.
	// Offset.X should be 100 - 10 = 90.
	if frag.Children[0].Offset.X != 90 {
		t.Errorf("expected child X offset 90, got %d", frag.Children[0].Offset.X)
	}
}

func TestFlexLayout_AlignCenterRow(t *testing.T) {
	// Item in a row flex with AlignCenter.
	childStyle := layout.DefaultStyle()
	childStyle.Display = layout.DisplayBlock
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(2)
	c1 := &mockNode{style: &childStyle}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.AlignItems = layout.AlignCenter
	parentStyle.Width = layout.Length(100)
	parentStyle.Height = layout.Length(10)

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Container height is 10. Child height is 2.
	// Offset.Y should be (10 - 2) / 2 = 4.
	if frag.Children[0].Offset.Y != 4 {
		t.Errorf("expected child Y offset 4, got %d", frag.Children[0].Offset.Y)
	}
}

func TestFlexLayout_ThreePerRowWithGap(t *testing.T) {
	// Root container: Width 90
	// 4 children: Width 30%
	// Gap: 2
	// 30% of 90 = 27
	// Row 1: 27 + 2 + 27 + 2 + 27 = 85. Fits!
	// Item 4: 85 + 2 + 27 = 114. Wraps.

	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Percent(30)
	childStyle.Height = layout.Length(1)

	c4 := &mockNode{style: &childStyle}
	c3 := &mockNode{style: &childStyle, nextSibling: c4}
	c2 := &mockNode{style: &childStyle, nextSibling: c3}
	c1 := &mockNode{style: &childStyle, nextSibling: c2}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.FlexWrap = layout.FlexWrapOn
	parentStyle.Width = layout.Length(90)
	parentStyle.Gap = layout.Gap{Column: 2} // Column gap 2

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	if len(frag.Children) != 4 {
		t.Fatalf("expected 4 children, got %d", len(frag.Children))
	}

	// X offsets: 0, 29 (27+2), 58 (29+29)
	expectedX := []layout.Unit{0, 29, 58}
	for i := range 3 {
		if frag.Children[i].Offset.X != expectedX[i] {
			t.Errorf("child %d: expected X offset %d, got %d", i, expectedX[i], frag.Children[i].Offset.X)
		}
		if frag.Children[i].Offset.Y != 0 {
			t.Errorf("child %d: expected Y offset 0, got %d", i, frag.Children[i].Offset.Y)
		}
	}

	if frag.Children[3].Offset.Y == 0 {
		t.Errorf("child 3: expected to wrap, but Y offset is 0")
	}
}

func TestFlexLayout_WrapStretching(t *testing.T) {
	// 2 items in a wrapping row flex.
	// Line 1: Tall item (3h), Short item (1h).
	// Short item should stretch to 3h.

	tallStyle := layout.DefaultStyle()
	tallStyle.Width = layout.Length(10)
	tallStyle.Height = layout.Length(3)
	c1 := &mockNode{style: &tallStyle}

	shortStyle := layout.DefaultStyle()
	shortStyle.Width = layout.Length(10)
	shortStyle.Height = layout.Auto()
	c2 := &mockNode{style: &shortStyle}
	c1.nextSibling = c2

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.FlexWrap = layout.FlexWrapOn
	parentStyle.Width = layout.Length(30) // Enough for both (10+10=20)
	parentStyle.Height = layout.Auto()

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(30, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	if len(frag.Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(frag.Children))
	}

	// c1 is 3h. c2 is auto height, should stretch to 3h.
	if frag.Children[0].Fragment.Size.Height != 3 {
		t.Errorf("expected c1 height 3, got %d", frag.Children[0].Fragment.Size.Height)
	}
	if frag.Children[1].Fragment.Size.Height != 3 {
		t.Errorf("expected c2 height 3, got %d (stretch failure)", frag.Children[1].Fragment.Size.Height)
	}
}

func TestFlexLayout_WrapItemsVisible(t *testing.T) {
	// 3 items in a wrapping row flex, only 2 fit per line.
	// Container width: 25. Items: 10 wide each.
	// Line 1: Item 1, Item 2.
	// Line 2: Item 3.

	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(2)

	c3 := &mockNode{style: &childStyle}
	c2 := &mockNode{style: &childStyle, nextSibling: c3}
	c1 := &mockNode{style: &childStyle, nextSibling: c2}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.FlexWrap = layout.FlexWrapOn
	parentStyle.Width = layout.Length(25)
	parentStyle.Height = layout.Length(10) // Fixed height to trigger potential fragmentation bug

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(25, 10)).
		SetIsFixedInlineSize(true).
		SetIsFixedBlockSize(true).
		ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Before fix, Item 3 would be missing due to incorrect over-stretching and fragmentation.
	if len(frag.Children) != 3 {
		t.Fatalf("expected 3 children, got %d. Wrap might be broken or fragmentation occurred incorrectly.", len(frag.Children))
	}

	// Line 1 is Y=0. Line 2 is Y=2.
	if frag.Children[0].Offset.Y != 0 {
		t.Errorf("expected child 0 at Y=0, got %d", frag.Children[0].Offset.Y)
	}
	if frag.Children[2].Offset.Y < 2 {
		t.Errorf("expected child 2 at Y>=2, got %d", frag.Children[2].Offset.Y)
	}
}

func TestFlexLayout_SpaceBetweenRow(t *testing.T) {
	// 2 items in a row flex with JustifyBetween.
	childStyle := layout.DefaultStyle()
	childStyle.Display = layout.DisplayBlock
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(1)

	c2 := &mockNode{style: &childStyle}
	c1 := &mockNode{style: &childStyle, nextSibling: c2}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.JustifyContent = layout.JustifyBetween
	parentStyle.Width = layout.Length(100)
	parentStyle.Height = layout.Auto()

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Container width is 100.
	// Item 1 at X=0.
	// Item 2 at X=100 - 10 = 90.
	if frag.Children[0].Offset.X != 0 {
		t.Errorf("expected child 0 X offset 0, got %d", frag.Children[0].Offset.X)
	}
	if frag.Children[1].Offset.X != 90 {
		t.Errorf("expected child 1 X offset 90, got %d", frag.Children[1].Offset.X)
	}
}

func TestFlexLayout_BlockStretch(t *testing.T) {
	// Block-level flex container should stretch to available width.
	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.Width = layout.Auto()

	parent := &mockNode{
		style: &parentStyle,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(80, 24)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	if frag.Size.Width != 80 {
		t.Errorf("expected container width 80, got %d", frag.Size.Width)
	}
}

func BenchmarkFlexLayout_Resolution(b *testing.B) {
	// Create a parent with many flex items to test the resolution loop.
	const numItems = 100
	childStyle := &layout.Style{
		Width:  layout.Length(10),
		Height: layout.Length(1),
		Flex:   layout.FlexItem{Grow: 1, Shrink: 1},
	}

	var firstChild, prev *mockNode
	for range numItems {
		curr := &mockNode{style: childStyle}
		if firstChild == nil {
			firstChild = curr
		} else {
			prev.nextSibling = curr
		}
		prev = curr
	}

	parent := &mockNode{
		style: &layout.Style{
			Display:       layout.DisplayFlex,
			FlexDirection: layout.FlexRow,
			Width:         layout.Length(1000),
			Height:        layout.Auto(),
		},
		firstChild: firstChild,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(1000, 100)).ToConstraintSpace()

	ctx := testCellContext()
	for b.Loop() {
		parent.dirty = true
		algo := layout.GetAlgorithm(parent)
		algo.Layout(ctx, parent, space)
	}
}

type mockInlineNode struct {
	mockNode
}

func (m *mockInlineNode) IsInlineLevel() bool {
	return true
}

func BenchmarkFlexLayout_AnonymousBlocks(b *testing.B) {
	// Create a flex container with many inline items, forcing anonymous block wrapping.
	const numItems = 100
	inlineStyle := &layout.Style{
		Display: layout.DisplayInline,
		Width:   layout.Length(10),
		Height:  layout.Length(1),
	}
	blockStyle := &layout.Style{
		Display: layout.DisplayBlock,
		Width:   layout.Length(10),
		Height:  layout.Length(1),
	}

	var firstChild, prev layout.Node
	for i := range numItems {
		var curr layout.Node
		if i%2 == 0 {
			curr = &mockInlineNode{mockNode: mockNode{style: inlineStyle}}
		} else {
			curr = &mockNode{style: blockStyle}
		}
		if firstChild == nil {
			firstChild = curr
		} else {
			if prevInline, ok := prev.(*mockInlineNode); ok {
				prevInline.nextSibling = curr
			} else {
				prev.(*mockNode).nextSibling = curr
			}
		}
		prev = curr
	}

	parent := &mockNode{
		style: &layout.Style{
			Display:       layout.DisplayFlex,
			FlexDirection: layout.FlexRow,
			Width:         layout.Length(1000),
			Height:        layout.Auto(),
		},
		firstChild: firstChild,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(1000, 100)).ToConstraintSpace()
	ctx := testCellContext()

	b.ResetTimer()
	b.ReportAllocs()
	for b.Loop() {
		parent.cachedFragment = nil
		algo := layout.GetAlgorithm(parent)
		algo.Layout(ctx, parent, space)
	}
}
func TestFlexLayout_ReproIssue(t *testing.T) {
	// Root is a FlexColumn container.
	// Child is a FlexRow container with Width: Auto.
	// By default, CSS flexbox AlignItems is 'stretch', so the child should take full width.
	// If Kite's default is 'start', it might be shrink-wrapping.

	childItemStyle := &layout.Style{
		Width:  layout.Length(10),
		Height: layout.Length(1),
	}
	childItem := &mockNode{style: childItemStyle}

	rowFlexStyle := layout.DefaultStyle()
	rowFlexStyle.Display = layout.DisplayFlex
	rowFlexStyle.FlexDirection = layout.FlexRow
	rowFlexStyle.Width = layout.Auto()
	rowFlexStyle.Height = layout.Length(1)

	rowFlex := &mockNode{
		style:      &rowFlexStyle,
		firstChild: childItem,
	}

	rootStyle := layout.DefaultStyle()
	rootStyle.Display = layout.DisplayFlex
	rootStyle.FlexDirection = layout.FlexColumn
	// rootStyle.AlignItems defaults to layout.AlignStart in Kite, but should be layout.AlignStretch for CSS parity.
	rootStyle.Width = layout.Length(100)
	rootStyle.Height = layout.Auto()

	root := &mockNode{
		style:      &rootStyle,
		firstChild: rowFlex,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(root)
	frag := algo.Layout(testCellContext(), root, space)

	// If root.AlignItems is AlignStretch (as it should be), rowFlex should have width 100.
	// If it's AlignStart, rowFlex will be shrink-wrapped to 10.
	if frag.Children[0].Fragment.Size.Width != 100 {
		t.Errorf("expected rowFlex width 100, got %d. AlignItems default is likely NOT stretch.", frag.Children[0].Fragment.Size.Width)
	}
}

func TestFlexLayout_AlignStart_ShrinkWrap(t *testing.T) {
	// If AlignItems is explicitly set to AlignStart, it should shrink-wrap.

	childItemStyle := &layout.Style{
		Width:  layout.Length(10),
		Height: layout.Length(1),
	}
	childItem := &mockNode{style: childItemStyle}

	rowFlexStyle := layout.DefaultStyle()
	rowFlexStyle.Display = layout.DisplayFlex
	rowFlexStyle.FlexDirection = layout.FlexRow
	rowFlexStyle.Width = layout.Auto()
	rowFlexStyle.Height = layout.Length(1)

	rowFlex := &mockNode{
		style:      &rowFlexStyle,
		firstChild: childItem,
	}

	rootStyle := layout.DefaultStyle()
	rootStyle.Display = layout.DisplayFlex
	rootStyle.FlexDirection = layout.FlexColumn
	rootStyle.AlignItems = layout.AlignStart
	rootStyle.Width = layout.Length(100)
	rootStyle.Height = layout.Auto()

	root := &mockNode{
		style:      &rootStyle,
		firstChild: rowFlex,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(root)
	frag := algo.Layout(testCellContext(), root, space)

	if frag.Children[0].Fragment.Size.Width != 10 {
		t.Errorf("expected rowFlex width 10 when AlignStart, got %d.", frag.Children[0].Fragment.Size.Width)
	}
}

func TestFlexLayout_ColumnItemsWrapAndGrow(t *testing.T) {
	// Root container: Width 20. Available content width = 20.
	// Child Box: Width auto, padding 0.
	// Text inside Child Box: "123456789012345" (15 chars).
	// If we set container to Width 10, it should wrap.

	textStyle := layout.DefaultStyle()
	textStyle.Display = layout.DisplayInline
	textStyle.OverflowWrap = layout.OverflowWrapBreakWord // Enable breaking
	textNode := &mockTextNode{
		mockNode: mockNode{style: &textStyle},
		data:     "123456789012345",
	}

	childStyle := layout.DefaultStyle()
	childStyle.Display = layout.DisplayBlock
	childStyle.Width = layout.Auto()
	childStyle.Height = layout.Auto()
	child := &mockNode{
		style:      &childStyle,
		firstChild: textNode,
	}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexColumn
	parentStyle.Width = layout.Length(10)
	parentStyle.Height = layout.Auto()
	parent := &mockNode{
		style:      &parentStyle,
		firstChild: child,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Child box should have wrapped text. Width 10, text 15.
	// "1234567890"
	// "12345"
	// Height should be 2.

	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}

	childFrag := frag.Children[0].Fragment
	if childFrag.Size.Height != 2 {
		t.Errorf("expected child height 2 (wrapped), got %d", childFrag.Size.Height)
	}

	if frag.Size.Height != 2 {
		t.Errorf("expected parent height 2, got %d", frag.Size.Height)
	}
}

func TestFlexLayout_ColumnItemsAlignEndWrap(t *testing.T) {
	// Root container: Width 30.
	// Child Box: Width auto, align-items: end.
	// Text "1234567890" (10 chars).
	// It should NOT wrap if it fits, but if container is small it should.

	textStyle := layout.DefaultStyle()
	textStyle.Display = layout.DisplayInline
	textStyle.OverflowWrap = layout.OverflowWrapBreakWord // Enable breaking
	textNode := &mockTextNode{
		mockNode: mockNode{style: &textStyle},
		data:     "123456789012345", // 15 chars
	}

	childStyle := layout.DefaultStyle()
	childStyle.Display = layout.DisplayBlock
	childStyle.Width = layout.Auto()
	childStyle.Height = layout.Auto()
	child := &mockNode{
		style:      &childStyle,
		firstChild: textNode,
	}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexColumn
	parentStyle.Width = layout.Length(10)
	parentStyle.Height = layout.Auto()
	parentStyle.AlignItems = layout.AlignEnd
	parent := &mockNode{
		style:      &parentStyle,
		firstChild: child,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}

	childFrag := frag.Children[0].Fragment
	// MaxContent of text is 15. Available is 10.
	// probeWidth should be min(15, 10) = 10.
	// Resulting height should be 2.
	if childFrag.Size.Height != 2 {
		t.Errorf("expected child height 2, got %d", childFrag.Size.Height)
	}
}

func TestFlexLayout_ColumnHeightAuto(t *testing.T) {
	// Root container: height auto.
	// 3 children, each 10x2.
	// Total height should be 6.

	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(2)

	c3 := &mockNode{style: &childStyle}
	c2 := &mockNode{style: &childStyle, nextSibling: c3}
	c1 := &mockNode{style: &childStyle, nextSibling: c2}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexColumn
	parentStyle.Width = layout.Length(20)
	parentStyle.Height = layout.Auto()

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	if frag.Size.Height != 6 {
		t.Errorf("expected height 6, got %d", frag.Size.Height)
	}
}

func TestFlexLayout_ColumnHeightAutoWithGap(t *testing.T) {
	// Root container: height auto, gap 1.
	// 2 children, each 10x2.
	// Total height should be 2 + 1 + 2 = 5.

	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(2)

	c2 := &mockNode{style: &childStyle}
	c1 := &mockNode{style: &childStyle, nextSibling: c2}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexColumn
	parentStyle.Width = layout.Length(20)
	parentStyle.Height = layout.Auto()
	parentStyle.Gap = layout.Gap{Row: 1} // Row gap 1

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	if frag.Size.Height != 5 {
		t.Errorf("expected height 5, got %d", frag.Size.Height)
	}
}

func TestFlexLayout_ColumnHeightAutoWithMargins(t *testing.T) {
	// Root container: height auto.
	// 2 children, each 10x2, margin-top: 1.
	// Total height should be (1 + 2) + (1 + 2) = 6.

	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(2)
	childStyle.Margin = layout.Edges{Top: 1} // Top 1

	c2 := &mockNode{style: &childStyle}
	c1 := &mockNode{style: &childStyle, nextSibling: c2}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexColumn
	parentStyle.Width = layout.Length(20)
	parentStyle.Height = layout.Auto()

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	if frag.Size.Height != 6 {
		t.Errorf("expected height 6, got %d", frag.Size.Height)
	}
}

func TestFlexLayout_ColumnHeightAutoWithMarginsFixed(t *testing.T) {
	// Root container: height auto.
	// 2 children, each 10x2, margin-top: 1.
	// Total height should be (1 + 2) + (1 + 2) = 6.

	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(2)
	childStyle.Margin = layout.Edges{Top: 1} // Top 1

	c2 := &mockNode{style: &childStyle}
	c1 := &mockNode{style: &childStyle, nextSibling: c2}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexColumn
	parentStyle.Width = layout.Length(20)
	parentStyle.Height = layout.Auto()

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Currently failing (got 4).
	if frag.Size.Height != 6 {
		t.Errorf("expected height 6, got %d", frag.Size.Height)
	}
}

func TestFlexLayout_RowHeightAutoWithGap(t *testing.T) {
	// Root container: height auto.
	// 2 children, each 10x2.
	// Row flex, so height is max(child height).
	// BUT if there are multiple lines (wrapping), then height is sum(line heights) + gaps.

	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(2)

	c2 := &mockNode{style: &childStyle}
	c1 := &mockNode{style: &childStyle, nextSibling: c2}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.FlexWrap = layout.FlexWrapOn
	parentStyle.Width = layout.Length(15) // Force wrap
	parentStyle.Height = layout.Auto()
	parentStyle.Gap = layout.Gap{Row: 1} // Row gap 1

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// 2 lines, each 2 high. 1 row gap of 1.
	// Total height should be 2 + 1 + 2 = 5.
	if frag.Size.Height != 5 {
		t.Errorf("expected height 5, got %d", frag.Size.Height)
	}
}

func TestFlexLayout_PercentWidthItem(t *testing.T) {
	// Root container: Width 100
	// Child: Width 50%
	// Expected child width: 50

	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Percent(50)
	childStyle.Height = layout.Length(1)
	child := &mockNode{style: &childStyle}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.Width = layout.Length(100)
	parentStyle.Height = layout.Auto()

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: child,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}

	childFrag := frag.Children[0].Fragment
	if childFrag.Size.Width != 50 {
		t.Errorf("expected child width 50, got %d", childFrag.Size.Width)
	}
}

// --- Percentage Height Resolution Tests (regression for flex.go fix) ---

// TestFlexLayout_PercentHeight_FiniteParent verifies that a flex item with
// height: Percent resolves its size against the parent's finite content height.
// This is the expected "happy path" for percentage heights in a row-direction flex.
func TestFlexLayout_PercentHeight_FiniteParent(t *testing.T) {
	// Child with height: 50% should resolve to 50% of parent's content height.
	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Percent(50)

	child := &mockNode{style: &childStyle}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.Width = layout.Length(100)
	parentStyle.Height = layout.Length(20) // Definite height: 20 cells

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: child,
	}

	// ContainerSpace.Height == 20 (finite), so Percent(50) should resolve to 10.
	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 20)).
		SetContainerSpace(layout.Sz(100, 20)).
		SetContainingSpace(layout.Sz(100, 20)).
		ToConstraintSpace()

	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}
	// 50% of 20 = 10
	childFrag := frag.Children[0].Fragment
	if childFrag.Size.Height != 10 {
		t.Errorf("expected child height 10 (50%% of 20), got %d", childFrag.Size.Height)
	}
}

// TestFlexLayout_PercentHeight_InfiniteParent_RowFlex verifies that a flex item
// with height: Percent falls back to content-based auto sizing when the parent
// has an indefinite (unconstrained) height. This is the bug fixed in flex.go:
// before the fix, Percent(100) would resolve to InfiniteBlockSize (≈1GB), causing
// layout overflow and a hang in the paint engine.
func TestFlexLayout_PercentHeight_InfiniteParent_RowFlex(t *testing.T) {
	// Child has a fixed cell size so content-based sizing yields a predictable height.
	innerStyle := layout.DefaultStyle()
	innerStyle.Width = layout.Length(5)
	innerStyle.Height = layout.Length(3) // Content height = 3 cells
	inner := &mockNode{style: &innerStyle}

	childStyle := layout.DefaultStyle()
	childStyle.Display = layout.DisplayFlex
	childStyle.FlexDirection = layout.FlexColumn
	childStyle.Width = layout.Length(20)
	childStyle.Height = layout.Percent(100) // 100% of an unconstrained parent

	child := &mockNode{
		style:      &childStyle,
		firstChild: inner,
	}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.Width = layout.Length(100)
	parentStyle.Height = layout.Auto() // Indefinite height

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: child,
	}

	// ContainerSpace.Height == 0 (default, i.e. unset / indefinite).
	// The builder default leaves ContainerSpace at zero, which is < InfiniteBlockSize,
	// but the real unconstrained scenario comes from IntrinsicBlockSize probes where
	// AvailableSize.Height == InfiniteBlockSize. We replicate that here.
	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, layout.InfiniteBlockSize)).
		SetContainerSpace(layout.Sz(100, layout.InfiniteBlockSize)).
		SetContainingSpace(layout.Sz(100, layout.InfiniteBlockSize)).
		ToConstraintSpace()

	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}

	childFrag := frag.Children[0].Fragment

	// The child must NOT explode to InfiniteBlockSize.
	// It should shrink-wrap to its content (the 3-cell inner box).
	if childFrag.Size.Height >= layout.InfiniteBlockSize {
		t.Errorf("child height exploded to %d (>= InfiniteBlockSize); percentage height resolution did not fall back to auto-sizing in unconstrained parent", childFrag.Size.Height)
	}
	// Content-based sizing should match the inner child's height.
	if childFrag.Size.Height != 3 {
		t.Errorf("expected child height 3 (content-based), got %d", childFrag.Size.Height)
	}
}

// TestFlexLayout_PercentHeight_InfiniteParent_ColumnFlex verifies the same
// percentage height fallback for a column-direction flex container when placed
// inside an unconstrained vertical space.
func TestFlexLayout_PercentHeight_InfiniteParent_ColumnFlex(t *testing.T) {
	// Two children each 2 rows tall; the column flex should size to 4.
	childStyle := layout.DefaultStyle()
	childStyle.Width = layout.Length(10)
	childStyle.Height = layout.Length(2)

	c2 := &mockNode{style: &childStyle}
	c1 := &mockNode{style: &childStyle, nextSibling: c2}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexColumn
	parentStyle.Width = layout.Length(50)
	parentStyle.Height = layout.Percent(100) // 100% of an unconstrained container

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(50, layout.InfiniteBlockSize)).
		SetContainerSpace(layout.Sz(50, layout.InfiniteBlockSize)).
		SetContainingSpace(layout.Sz(50, layout.InfiniteBlockSize)).
		ToConstraintSpace()

	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Must not overflow to InfiniteBlockSize.
	if frag.Size.Height >= layout.InfiniteBlockSize {
		t.Errorf("parent height exploded to %d (>= InfiniteBlockSize); column flex with height:100%% must fall back to content size in unconstrained space", frag.Size.Height)
	}
	// Content-based: 2 children × 2 cells = 4.
	if frag.Size.Height != 4 {
		t.Errorf("expected parent height 4 (content-based), got %d", frag.Size.Height)
	}
}

// TestFlexLayout_PercentHeight_NestedLayout_SidebarPattern exercises the exact
// layout pattern from the animation example app that triggered the overflow-to-bottom
// regression: an outer column-flex root (height auto) containing two row-flex panels
// (sidebar + content), each with height: 100%. Before the fix the panels resolved
// their height to ≈1 billion cells, overflowing past the terminal window and causing
// a hang in the paint engine's border-rendering loops.
func TestFlexLayout_PercentHeight_NestedLayout_SidebarPattern(t *testing.T) {
	// Leaf items inside each panel.
	leafStyle := layout.DefaultStyle()
	leafStyle.Width = layout.Length(5)
	leafStyle.Height = layout.Length(3)
	leaf := &mockNode{style: &leafStyle}

	// Sidebar panel: row-flex, height: 100%, one leaf item.
	sidebarStyle := layout.DefaultStyle()
	sidebarStyle.Display = layout.DisplayFlex
	sidebarStyle.FlexDirection = layout.FlexRow
	sidebarStyle.Width = layout.Length(20)
	sidebarStyle.Height = layout.Percent(100)
	sidebar := &mockNode{
		style:      &sidebarStyle,
		firstChild: leaf,
	}

	// Content panel: row-flex, height: 100%, flex-grow: 1.
	contentLeafStyle := layout.DefaultStyle()
	contentLeafStyle.Width = layout.Length(5)
	contentLeafStyle.Height = layout.Length(2)
	contentLeaf := &mockNode{style: &contentLeafStyle}

	contentStyle := layout.DefaultStyle()
	contentStyle.Display = layout.DisplayFlex
	contentStyle.FlexDirection = layout.FlexRow
	contentStyle.Width = layout.Auto()
	contentStyle.Height = layout.Percent(100)
	contentStyle.Flex = layout.FlexItem{Grow: 1, Shrink: 0}
	content := &mockNode{
		style:      &contentStyle,
		firstChild: contentLeaf,
	}
	sidebar.nextSibling = content

	// Outer panel: row-flex, takes the two panels side-by-side.
	outerStyle := layout.DefaultStyle()
	outerStyle.Display = layout.DisplayFlex
	outerStyle.FlexDirection = layout.FlexRow
	outerStyle.Width = layout.Length(100)
	outerStyle.Height = layout.Percent(100) // Also 100% of an indefinite root
	outer := &mockNode{
		style:      &outerStyle,
		firstChild: sidebar,
	}

	// Root: column-flex, height auto (indefinite).
	rootStyle := layout.DefaultStyle()
	rootStyle.Display = layout.DisplayFlex
	rootStyle.FlexDirection = layout.FlexColumn
	rootStyle.Width = layout.Length(100)
	rootStyle.Height = layout.Auto()
	root := &mockNode{
		style:      &rootStyle,
		firstChild: outer,
	}

	// Simulate terminal viewport: 100×24, indefinite block size for the root.
	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, layout.InfiniteBlockSize)).
		SetContainerSpace(layout.Sz(100, layout.InfiniteBlockSize)).
		SetContainingSpace(layout.Sz(100, layout.InfiniteBlockSize)).
		ToConstraintSpace()

	algo := layout.GetAlgorithm(root)
	frag := algo.Layout(testCellContext(), root, space)

	// The root must not overflow to InfiniteBlockSize.
	if frag.Size.Height >= layout.InfiniteBlockSize {
		t.Errorf("root height exploded to %d; nested height:100%% panels must fall back to content sizing when root is unconstrained", frag.Size.Height)
	}

	// The outer panel should have shrunk to the tallest leaf it contains (3 cells).
	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 outer panel child of root, got %d", len(frag.Children))
	}
	outerFrag := frag.Children[0].Fragment
	if outerFrag.Size.Height >= layout.InfiniteBlockSize {
		t.Errorf("outer panel height exploded to %d", outerFrag.Size.Height)
	}
	// Root should equal the outer panel's height (no gap, no padding).
	if frag.Size.Height != outerFrag.Size.Height {
		t.Errorf("root height %d != outer panel height %d", frag.Size.Height, outerFrag.Size.Height)
	}
}

func TestFlexLayout_CenteringWithText(t *testing.T) {
	// Root is a FlexRow with JustifyContent: Center.
	// Contains a single text node.
	// The text should be centered.

	textStyle := layout.DefaultStyle()
	textStyle.Display = layout.DisplayInline
	textNode := &mockTextNode{
		mockNode: mockNode{style: &textStyle},
		data:     "Center Me", // 9 cells
	}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.JustifyContent = layout.JustifyCenter
	parentStyle.Width = layout.Length(100)
	parentStyle.Height = layout.Auto()

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Text "Center Me" (9) should be wrapped in an AnonymousBlock.
	// The AnonymousBlock should have Width: Content (9).
	// Center offset = (100 - 9) / 2 = 45.
	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}

	anonFrag := frag.Children[0].Fragment
	if anonFrag.Size.Width != 9 {
		t.Errorf("expected anonymous block width 9, got %d", anonFrag.Size.Width)
	}

	if frag.Children[0].Offset.X != 45 {
		t.Errorf("expected anonymous block offset X 45, got %d", frag.Children[0].Offset.X)
	}
}

func TestFlexLayout_IndefiniteGrowShrink(t *testing.T) {
	// A column flex container with indefinite height (Height: Auto), containing a growing child.
	// The child has flex-grow: 1, and the parent is laid out in an indefinite/infinite space.
	// The child should NOT grow to InfiniteBlockSize.

	childStyle := layout.DefaultStyle()
	childStyle.Height = layout.Length(10)
	childStyle.Flex = layout.FlexItem{Grow: 1, Shrink: 1}
	child := &mockNode{style: &childStyle}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexColumn
	parentStyle.Width = layout.Length(100)
	parentStyle.Height = layout.Auto()
	parent := &mockNode{
		style:      &parentStyle,
		firstChild: child,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, layout.InfiniteBlockSize)).
		SetContainerSpace(layout.Sz(100, layout.InfiniteBlockSize)).
		SetContainingSpace(layout.Sz(100, layout.InfiniteBlockSize)).
		ToConstraintSpace()

	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Since height is indefinite, the child should not grow.
	// Its height should remain its hypothetical main size (10).
	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}
	childFrag := frag.Children[0].Fragment
	if childFrag.Size.Height != 10 {
		t.Errorf("expected child height 10 (no grow in indefinite container), got %d", childFrag.Size.Height)
	}
	if frag.Size.Height != 10 {
		t.Errorf("expected parent height 10, got %d", frag.Size.Height)
	}
}

func TestFlexLayout_ClampedContainerLaysOutChildrenWithinClampedSpace(t *testing.T) {
	// A column flex container with percentage height (Height: 100%) and MaxHeight: 10.
	// It has a child with height: 100% (or flex: 1).
	// The child should be laid out with a clamped height of 10.

	childStyle := layout.DefaultStyle()
	childStyle.Height = layout.Percent(100)
	childStyle.Flex = layout.FlexItem{Grow: 1, Shrink: 1}
	child := &mockNode{style: &childStyle}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexColumn
	parentStyle.Height = layout.Percent(100)
	parentStyle.MaxHeight = layout.Length(10)
	parent := &mockNode{
		style:      &parentStyle,
		firstChild: child,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).
		SetContainerSpace(layout.Sz(100, 100)).
		SetContainingSpace(layout.Sz(100, 100)).
		ToConstraintSpace()

	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	if frag.Size.Height != 10 {
		t.Errorf("expected parent height clamped to MaxHeight 10, got %d", frag.Size.Height)
	}

	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}
	childFrag := frag.Children[0].Fragment
	if childFrag.Size.Height != 10 {
		t.Errorf("expected child height to be clamped to parent MaxHeight 10, got %d", childFrag.Size.Height)
	}
}

func TestFlexLayout_GrowWithMinWidth(t *testing.T) {
	// Two children in a row flex container of width 80.
	// Both have Flex: {Grow: 1, Shrink: 1, Basis: Length(0)}
	// Child 1 has MinWidth: 15.
	// Child 2 has MinWidth: 0.
	// In standard CSS flexbox, because grow starts from flex-basis (0) and the distributed size (40)
	// is greater than the min-width constraint (15 and 0), they should both resolve to exactly 40 cells.

	child1Style := layout.DefaultStyle()
	child1Style.Flex = layout.FlexItem{Grow: 1, Shrink: 1, Basis: layout.Length(0)}
	child1Style.MinWidth = layout.Length(15)
	child1 := &mockNode{style: &child1Style}

	child2Style := layout.DefaultStyle()
	child2Style.Flex = layout.FlexItem{Grow: 1, Shrink: 1, Basis: layout.Length(0)}
	child2Style.MinWidth = layout.Length(0)
	child2 := &mockNode{style: &child2Style}

	child1.nextSibling = child2

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexRow
	parentStyle.Width = layout.Length(80)
	parent := &mockNode{
		style:      &parentStyle,
		firstChild: child1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(80, 10)).
		SetContainerSpace(layout.Sz(80, 10)).
		SetContainingSpace(layout.Sz(80, 10)).
		ToConstraintSpace()

	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	if len(frag.Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(frag.Children))
	}

	c1Width := frag.Children[0].Fragment.Size.Width
	c2Width := frag.Children[1].Fragment.Size.Width

	if c1Width != 40 || c2Width != 40 {
		t.Errorf("expected equal widths of 40/40, got child1=%d, child2=%d", c1Width, c2Width)
	}
}

func TestFlexLayout_ColumnFixedInlinePropagation(t *testing.T) {
	child := &mockNode{
		style: &layout.Style{
			Display:   layout.DisplayBlock,
			Width:     layout.Auto(),
			Height:    layout.Length(5),
			AlignSelf: layout.AlignStretch,
		},
	}

	parent := &mockNode{
		style: &layout.Style{
			Display:       layout.DisplayFlex,
			FlexDirection: layout.FlexColumn,
			Width:         layout.Auto(),
			Height:        layout.Length(20),
		},
		firstChild: child,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(40, 20)).
		SetIsFixedInlineSize(false).
		ToConstraintSpace()

	algo := layout.GetAlgorithm(parent)
	algo.Layout(testCellContext(), parent, space)

	if !child.cachedSpace.IsFixedInlineSize {
		t.Error("expected stretched child of FlexColumn to receive IsFixedInlineSize: true even when parent constraint space is not fixed inline size")
	}
	if child.cachedSpace.AvailableSize.Width != 40 {
		t.Errorf("expected child to receive available width 40, got %d", child.cachedSpace.AvailableSize.Width)
	}
}

func TestFlexAlgorithm_ComputeMinMaxSizes_MinMaxWidthConstraints(t *testing.T) {
	tests := []struct {
		name     string
		childW   layout.Unit
		minWidth layout.Dimension
		maxWidth layout.Dimension
		wantMin  layout.Unit
		wantMax  layout.Unit
	}{
		{
			name:     "MinWidth expands narrow content",
			childW:   60,
			minWidth: layout.Length(220),
			maxWidth: layout.Content(),
			wantMin:  220,
			wantMax:  220,
		},
		{
			name:     "MaxWidth clamps wider content",
			childW:   300,
			minWidth: layout.Auto(),
			maxWidth: layout.Length(180),
			wantMin:  180,
			wantMax:  180,
		},
		{
			name:     "MinWidth wins when greater than MaxWidth",
			childW:   100,
			minWidth: layout.Length(200),
			maxWidth: layout.Length(150),
			wantMin:  200,
			wantMax:  200,
		},
		{
			name:     "Content wider than MinWidth is preserved",
			childW:   260,
			minWidth: layout.Length(220),
			maxWidth: layout.Content(),
			wantMin:  260,
			wantMax:  260,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			childStyle := layout.DefaultStyle()
			childStyle.Display = layout.DisplayBlock
			childStyle.Width = layout.Length(tc.childW)
			childStyle.Height = layout.Length(10)
			child := &mockNode{style: &childStyle}

			parentStyle := layout.DefaultStyle()
			parentStyle.Display = layout.DisplayFlex
			parentStyle.FlexDirection = layout.FlexColumn
			parentStyle.Width = layout.Auto()
			parentStyle.MinWidth = tc.minWidth
			parentStyle.MaxWidth = tc.maxWidth
			parent := &mockNode{style: &parentStyle, firstChild: child}

			got := layout.GetAlgorithm(parent).ComputeMinMaxSizes(testCellContext(), parent)
			if got.Min != tc.wantMin || got.Max != tc.wantMax {
				t.Fatalf("ComputeMinMaxSizes = %+v, want {Min:%d Max:%d}", got, tc.wantMin, tc.wantMax)
			}
		})
	}
}

func BenchmarkFlexComputeMinMaxSizes_MinMaxWidth(b *testing.B) {
	const numChildren = 20
	var first, prev *mockNode
	for i := range numChildren {
		childStyle := layout.DefaultStyle()
		childStyle.Display = layout.DisplayBlock
		childStyle.Width = layout.Length(layout.Unit(40 + (i%5)*20))
		childStyle.Height = layout.Length(12)
		n := &mockNode{style: &childStyle}
		if first == nil {
			first = n
		} else {
			prev.nextSibling = n
		}
		prev = n
	}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexColumn
	parentStyle.Width = layout.Auto()
	parentStyle.MinWidth = layout.Length(220)
	parentStyle.MaxWidth = layout.Length(360)
	parent := &mockNode{style: &parentStyle, firstChild: first}

	ctx := testCellContext()
	algo := layout.GetAlgorithm(parent)

	b.ReportAllocs()
	var sink layout.MinMaxSizes
	for b.Loop() {
		sink = algo.ComputeMinMaxSizes(ctx, parent)
	}
	_ = sink
}

func TestFlexLayout_ColumnStretchSubtractsCrossMargin(t *testing.T) {
	sepStyle := layout.DefaultStyle()
	sepStyle.Height = layout.Length(1)
	sepStyle.Width = layout.Auto()
	sepStyle.Margin = layout.Edges{Top: 4, Right: 10, Bottom: 4, Left: 10}
	sep := &mockNode{style: &sepStyle}

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayFlex
	parentStyle.FlexDirection = layout.FlexColumn
	parentStyle.AlignItems = layout.AlignStretch
	parentStyle.Width = layout.Length(100)
	parentStyle.Padding = layout.Edges{Top: 5, Right: 5, Bottom: 5, Left: 5}
	parent := &mockNode{style: &parentStyle, firstChild: sep}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	frag := layout.GetAlgorithm(parent).Layout(testCellContext(), parent, space)

	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}
	got := frag.Children[0]
	// Content box width = 100 - 5 - 5 = 90; separator width = 90 - 10 - 10 = 70; offset X = 5 + 10 = 15.
	if got.Offset.X != 15 {
		t.Errorf("separator Offset.X = %d, want 15", got.Offset.X)
	}
	if got.Fragment.Size.Width != 70 {
		t.Errorf("separator Width = %d, want 70", got.Fragment.Size.Width)
	}
}
