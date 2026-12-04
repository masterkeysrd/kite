package layout_test

import (
	"iter"
	"testing"

	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/style"
)

type mockNode struct {
	style             *style.Computed
	firstChild        layout.Node
	nextSibling       layout.Node
	dirty             bool
	cachedSpace       layout.ConstraintSpace
	cachedFragment    *layout.Fragment
	cachedMinMax      layout.MinMaxSizes
	minMaxMetrics     layout.LayoutMetrics
	blockMetrics      layout.LayoutMetrics
	minMaxValid       bool
	cachedBlockWidth  layout.Unit
	cachedBlockHeight layout.Unit
	blockSizeValid    bool
	self              dom.Node
}

func (m *mockNode) Style() *style.Computed { return m.style }
func (m *mockNode) FirstLayoutChild() layout.Node {
	return m.firstChild
}

func (m *mockNode) NextLayoutSibling(child layout.Node) layout.Node {
	return child.(interface{ next() layout.Node }).next()
}

func (m *mockNode) next() layout.Node { return m.nextSibling }

func (m *mockNode) LogicalNode() dom.Node {
	if m.self != nil {
		return m.self
	}
	return m
}

func (m *mockNode) IsDirtyLayout() bool        { return m.dirty }
func (m *mockNode) IsDirtyPaint() bool         { return m.dirty }
func (m *mockNode) HasChildNeedsPaint() bool   { return m.dirty }
func (m *mockNode) ClearDirtyLayout()          { m.dirty = false }
func (m *mockNode) Fragment() *layout.Fragment { return m.cachedFragment }
func (m *mockNode) CachedLayout(space layout.ConstraintSpace) *layout.Fragment {
	if m.cachedFragment != nil && m.cachedSpace == space {
		return m.cachedFragment
	}
	return nil
}
func (m *mockNode) SetCachedLayout(space layout.ConstraintSpace, frag *layout.Fragment) {
	m.cachedSpace = space
	m.cachedFragment = frag
	m.dirty = false
}

func (m *mockNode) CachedMinMaxSizes(metrics layout.LayoutMetrics) (layout.MinMaxSizes, bool) {
	if m.dirty {
		return layout.MinMaxSizes{}, false
	}
	return m.cachedMinMax, m.minMaxValid && m.minMaxMetrics == metrics
}

func (m *mockNode) SetCachedMinMaxSizes(metrics layout.LayoutMetrics, sizes layout.MinMaxSizes) {
	m.minMaxMetrics = metrics
	m.cachedMinMax = sizes
	m.minMaxValid = true
}

func (m *mockNode) CachedBlockSize(metrics layout.LayoutMetrics, width layout.Unit) (layout.Unit, bool) {
	if m.dirty {
		return 0, false
	}
	if m.blockSizeValid && m.blockMetrics == metrics && m.cachedBlockWidth == width {
		return m.cachedBlockHeight, true
	}
	return 0, false
}

func (m *mockNode) SetCachedBlockSize(metrics layout.LayoutMetrics, width, height layout.Unit) {
	m.blockMetrics = metrics
	m.cachedBlockWidth = width
	m.cachedBlockHeight = height
	m.blockSizeValid = true
}

func (m *mockNode) SetOffset(layout.Point) {}

func (m *mockNode) IsAnonymous() bool { return false }

func (m *mockNode) NextSibling() dom.Node {
	if m.nextSibling == nil {
		return nil
	}
	return m.nextSibling.LogicalNode()
}

// --- dom.Node stubs for mockNode ---
func (m *mockNode) Kind() dom.Kind                           { return dom.KindElement }
func (m *mockNode) NodeName() string                         { return "mock" }
func (m *mockNode) Parent() dom.Node                         { return nil }
func (m *mockNode) ParentElement() dom.Element               { return nil }
func (m *mockNode) PreviousSibling() dom.Node                { return nil }
func (m *mockNode) OwnerDocument() dom.Document              { return nil }
func (m *mockNode) IsConnected() bool                        { return true }
func (m *mockNode) AppendChild(dom.Node) dom.Node            { return nil }
func (m *mockNode) InsertBefore(dom.Node, dom.Node) dom.Node { return nil }
func (m *mockNode) RemoveChild(dom.Node) dom.Node            { return nil }
func (m *mockNode) ReplaceChild(dom.Node, dom.Node) dom.Node { return nil }
func (m *mockNode) FirstChild() dom.Node {
	if m.firstChild == nil {
		return nil
	}
	return m.firstChild.LogicalNode()
}

func (m *mockNode) LastChild() dom.Node    { return nil }
func (m *mockNode) HasChildNodes() bool    { return m.firstChild != nil }
func (m *mockNode) Contains(dom.Node) bool { return false }
func (m *mockNode) ChildNodes() iter.Seq[dom.Node] {
	return func(yield func(dom.Node) bool) {
		for curr := m.firstChild; curr != nil; curr = curr.(*mockNode).nextSibling {
			if !yield(curr.LogicalNode()) {
				return
			}
		}
	}
}
func (m *mockNode) Unwrap() dom.Node               { return nil }
func (m *mockNode) TextContent() string            { return "" }
func (m *mockNode) CloneNode(bool) dom.Node        { return nil }
func (m *mockNode) NeedsSync() bool                { return false }
func (m *mockNode) ChildNeedsSync() bool           { return false }
func (m *mockNode) MarkNeedsSync()                 {}
func (m *mockNode) ClearSyncFlags()                {}
func (m *mockNode) EventTarget() event.EventTarget { return nil }
func (m *mockNode) AddEventListener(event.EventType, event.Listener, ...event.Option) event.Subscription {
	return nil
}
func (m *mockNode) DispatchTo(event.Event)       {}
func (m *mockNode) DispatchToTarget(event.Event) {}
func (m *mockNode) RemoveRegistration(uint64)    {}

type mockTextNode struct {
	mockNode
	data string
}

func (m *mockTextNode) Data() string          { return m.data }
func (m *mockTextNode) LogicalNode() dom.Node { return m }
func (m *mockTextNode) Kind() dom.Kind {
	return dom.KindText
}
func (m *mockTextNode) IsInlineLevel() bool { return true }

func TestBlockLayout_VerticalStacking(t *testing.T) {
	// Create a parent with 3 children, each 10x2
	childStyle := &style.Computed{
		Width:  style.Cells(10),
		Height: style.Cells(2),
	}
	c3 := &mockNode{style: childStyle}
	c2 := &mockNode{style: childStyle, nextSibling: c3}
	c1 := &mockNode{style: childStyle, nextSibling: c2}

	parent := &mockNode{
		style: &style.Computed{
			Width:  style.Auto,
			Height: style.Auto,
		},
		firstChild: c1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Size{
		Width:  100,
		Height: 100,
	}).ToConstraintSpace()

	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)
	parent.SetCachedLayout(space, frag)

	// Parent should be 100x6 (stretched to available width)
	if frag.Size.Width != 100 {
		t.Errorf("expected width 100, got %d", frag.Size.Width)
	}
	if frag.Size.Height != 6 {
		t.Errorf("expected height 6, got %d", frag.Size.Height)
	}

	// Check child positions
	if len(frag.Children) != 3 {
		t.Fatalf("expected 3 children, got %d", len(frag.Children))
	}

	expectedOffsets := []layout.Point{
		{X: 0, Y: 0},
		{X: 0, Y: 2},
		{X: 0, Y: 4},
	}

	for i, child := range frag.Children {
		if child.Offset != expectedOffsets[i] {
			t.Errorf("child %d: expected offset %v, got %v", i, expectedOffsets[i], child.Offset)
		}
	}
}

func TestBlockLayout_PaddingAndBorder(t *testing.T) {
	parent := &mockNode{
		style: &style.Computed{
			Width:   style.Auto,
			Height:  style.Auto,
			Padding: style.EdgeValues[int]{Top: 1, Bottom: 1, Left: 2, Right: 2},
			Border:  style.SingleBorder(),
		},
		firstChild: &mockNode{
			style: &style.Computed{
				Width:  style.Cells(10),
				Height: style.Cells(2),
			},
		},
	}

	space := layout.NewConstraintSpaceBuilder(
		layout.Sz(100, 100),
	).ToConstraintSpace()

	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)
	parent.SetCachedLayout(space, frag)

	// Total width: stretches to available width (100)
	if frag.Size.Width != 100 {
		t.Errorf("expected width 100, got %d", frag.Size.Width)
	}
	if frag.Size.Height != 6 {
		t.Errorf("expected height 6, got %d", frag.Size.Height)
	}

	// Child position should be (3, 2)
	if frag.Children[0].Offset != (layout.Pt(3, 2)) {
		t.Errorf("expected child offset {3, 2}, got %v", frag.Children[0].Offset)
	}
}

func TestBlockLayout_VerticalScrollbar(t *testing.T) {
	cases := []struct {
		name          string
		overflow      style.Overflow
		childHeight   int
		wantScrollbar bool
		wantWidth     layout.Unit
	}{
		{
			name:          "ForcedReservesSpace",
			overflow:      style.OverflowScroll,
			childHeight:   1,
			wantScrollbar: true,
			wantWidth:     9,
		},
		{
			name:        "AutoHiddenWhenContentFits",
			overflow:    style.OverflowAuto,
			childHeight: 5,
			wantWidth:   10,
		},
	}
	viewport := layout.Sz(10, 10)
	space := layout.NewConstraintSpaceBuilder(viewport).
		SetIsFixedInlineSize(true).
		SetContainerSpace(viewport).
		ToConstraintSpace()

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rootStyle := style.S().
				Width(style.Cells(10)).
				Height(style.Cells(10)).
				OverflowX(style.OverflowAuto).
				OverflowY(tc.overflow).
				ScrollbarY(true).
				Apply(style.DefaultStyle())

			childStyle := style.DefaultStyle()
			childStyle.Width = style.Percent(100)
			childStyle.Height = style.Cells(tc.childHeight)
			root := &mockNode{
				style:      &rootStyle,
				firstChild: &mockNode{style: &childStyle},
			}

			frag := layout.GetAlgorithm(root).Layout(testCellContext(), root, space)
			if frag.HasScrollbarY != tc.wantScrollbar {
				t.Errorf("HasScrollbarY = %t, want %t",
					frag.HasScrollbarY, tc.wantScrollbar)
			}
			if len(frag.Children) == 0 {
				t.Fatal("missing child fragment")
			}
			if w := frag.Children[0].Fragment.Size.Width; w != tc.wantWidth {
				t.Errorf("child width = %d, want %d", w, tc.wantWidth)
			}
		})
	}
}

func TestBlockLayout_Margins(t *testing.T) {
	child := &mockNode{
		style: &style.Computed{
			Width:  style.Cells(10),
			Height: style.Cells(2),
			Margin: style.EdgeValues[int]{Top: 1, Bottom: 2, Left: 3, Right: 4},
		},
	}
	parent := &mockNode{
		style: &style.Computed{
			Width:  style.Auto,
			Height: style.Auto,
		},
		firstChild: child,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()

	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)
	parent.SetCachedLayout(space, frag)

	// Parent width: stretches to available width (100)
	if frag.Size.Width != 100 {
		t.Errorf("expected width 100, got %d", frag.Size.Width)
	}
	if frag.Size.Height != 5 {
		t.Errorf("expected height 5, got %d", frag.Size.Height)
	}

	// Child position should be (3, 1)
	if frag.Children[0].Offset != (layout.Pt(3, 1)) {
		t.Errorf("expected child offset {3, 1}, got %v", frag.Children[0].Offset)
	}
}

func TestBlockLayout_FixedHeightRespected(t *testing.T) {
	child := &mockNode{
		style: &style.Computed{
			Width:  style.Cells(10),
			Height: style.Cells(10),
		},
	}
	parent := &mockNode{
		style: &style.Computed{
			Width:  style.Cells(20),
			Height: style.Cells(5),
		},
		firstChild: child,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()

	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Parent height should be exactly 5, despite child wanting 10
	if frag.Size.Height != 5 {
		t.Errorf("expected height 5, got %d", frag.Size.Height)
	}
}

func TestBlockLayout_MinMaxDimensionsClamped(t *testing.T) {
	nodeStyle := style.DefaultStyle()
	nodeStyle.Width = style.Cells(100)
	nodeStyle.Height = style.Cells(100)
	nodeStyle.MinWidth = style.Cells(20)
	nodeStyle.MaxWidth = style.Cells(80)
	nodeStyle.MinHeight = style.Cells(30)
	nodeStyle.MaxHeight = style.Cells(80)

	node := &mockNode{
		style: &nodeStyle,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(200, 200)).ToConstraintSpace()
	algo := layout.GetAlgorithm(node)
	frag := algo.Layout(testCellContext(), node, space)

	if frag.Size.Width != 80 {
		t.Errorf("expected width clamped to MaxWidth 80, got %d", frag.Size.Width)
	}
	if frag.Size.Height != 80 {
		t.Errorf("expected height clamped to MaxHeight 80, got %d", frag.Size.Height)
	}

	// Test Min constraints
	nodeStyle2 := style.DefaultStyle()
	nodeStyle2.Width = style.Cells(10)
	nodeStyle2.Height = style.Cells(10)
	nodeStyle2.MinWidth = style.Cells(25)
	nodeStyle2.MaxWidth = style.Content
	nodeStyle2.MinHeight = style.Cells(35)
	nodeStyle2.MaxHeight = style.Content

	node2 := &mockNode{
		style: &nodeStyle2,
	}

	frag2 := algo.Layout(testCellContext(), node2, space)
	if frag2.Size.Width != 25 {
		t.Errorf("expected width clamped to MinWidth 25, got %d", frag2.Size.Width)
	}
	if frag2.Size.Height != 35 {
		t.Errorf("expected height clamped to MinHeight 35, got %d", frag2.Size.Height)
	}
}

func TestBlockLayout_IntrinsicSizeCaching(t *testing.T) {
	child := &mockNode{
		style: &style.Computed{
			Width:  style.Cells(10),
			Height: style.Cells(2),
		},
	}
	parent := &mockNode{
		style: &style.Computed{
			Width:  style.Auto,
			Height: style.Auto,
		},
		firstChild: child,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)

	// First layout should compute intrinsic size.
	algo.Layout(testCellContext(), parent, space)
	if !parent.minMaxValid {
		t.Error("expected intrinsic sizes to be cached after first layout")
	}
	cachedSizes := parent.cachedMinMax

	// Second layout with different available size but same node (not dirty)
	// should reuse cached intrinsic size.
	space2 := layout.NewConstraintSpaceBuilder(layout.Sz(200, 100)).ToConstraintSpace()
	algo2 := layout.GetAlgorithm(parent)

	algo2.Layout(testCellContext(), parent, space2)
	if !parent.minMaxValid {
		t.Error("expected intrinsic sizes to remain valid")
	}
	if parent.cachedMinMax != cachedSizes {
		t.Error("intrinsic sizes should not have changed")
	}
}

func BenchmarkBlockLayout_DeepTree(b *testing.B) {
	childStyle := &style.Computed{
		Width:  style.Cells(10),
		Height: style.Cells(1),
	}

	// Create a tree of depth 100
	var root *mockNode
	current := &mockNode{style: childStyle, dirty: true}
	root = current
	for range 100 {
		next := &mockNode{style: childStyle, dirty: true}
		current.firstChild = next
		current = next
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 1000)).ToConstraintSpace()

	ctx := testCellContext()
	for b.Loop() {
		// Mark everything dirty to force full re-layout
		curr := root
		for curr != nil {
			curr.dirty = true
			if curr.firstChild != nil {
				curr = curr.firstChild.(*mockNode)
			} else {
				curr = nil
			}
		}

		algo := layout.GetAlgorithm(root)
		algo.Layout(ctx, root, space)
	}
}

func TestBlockLayout_PercentageResolution(t *testing.T) {
	// Root (80x24) -> Child (50%) -> Grandchild (50%)
	grandchild := &mockNode{
		style: &style.Computed{
			Width:  style.Percent(50),
			Height: style.Cells(2),
		},
	}
	child := &mockNode{
		style: &style.Computed{
			Width:  style.Percent(50),
			Height: style.Auto,
		},
		firstChild: grandchild,
	}
	root := &mockNode{
		style: &style.Computed{
			Width:  style.Percent(100),
			Height: style.Percent(100),
		},
		firstChild: child,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(80, 24)).
		SetIsFixedInlineSize(true).
		SetIsFixedBlockSize(true).
		ToConstraintSpace()

	algo := layout.GetAlgorithm(root)
	frag := algo.Layout(testCellContext(), root, space)

	// Root should be 80x24
	if frag.Size.Width != 80 || frag.Size.Height != 24 {
		t.Errorf("expected root 80x24, got %dx%d", frag.Size.Width, frag.Size.Height)
	}

	// Child should be 50% of 80 = 40
	childFrag := frag.Children[0].Fragment
	if childFrag.Size.Width != 40 {
		t.Errorf("expected child width 40, got %d", childFrag.Size.Width)
	}

	// Grandchild should be 50% of 40 = 20
	grandchildFrag := childFrag.Children[0].Fragment
	if grandchildFrag.Size.Width != 20 {
		t.Errorf("expected grandchild width 20, got %d", grandchildFrag.Size.Width)
	}
}

func TestBlockLayout_AutoStretch(t *testing.T) {
	// Root (80x24) -> Child (Width: Auto)
	// Even if child has no content, it should stretch to 80
	child := &mockNode{
		style: &style.Computed{
			Width:  style.Auto,
			Height: style.Cells(1),
		},
	}
	root := &mockNode{
		style: &style.Computed{
			Width:  style.Cells(80),
			Height: style.Cells(24),
		},
		firstChild: child,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(80, 24)).
		SetIsFixedInlineSize(true).
		SetIsFixedBlockSize(true).
		ToConstraintSpace()

	algo := layout.GetAlgorithm(root)
	frag := algo.Layout(testCellContext(), root, space)

	childFrag := frag.Children[0].Fragment
	if childFrag.Size.Width != 80 {
		t.Errorf("expected auto child to stretch to 80, got %d", childFrag.Size.Width)
	}
}

func TestBlockLayout_FixedBlockSizePercentage(t *testing.T) {
	// If parent has fixed block size, children should resolve percentage height
	child := &mockNode{
		style: &style.Computed{
			Width:  style.Cells(10),
			Height: style.Percent(50),
		},
	}
	root := &mockNode{
		style: &style.Computed{
			Width:  style.Cells(80),
			Height: style.Cells(20),
		},
		firstChild: child,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(80, 20)).
		SetIsFixedInlineSize(true).
		SetIsFixedBlockSize(true).
		ToConstraintSpace()

	algo := layout.GetAlgorithm(root)
	frag := algo.Layout(testCellContext(), root, space)

	childFrag := frag.Children[0].Fragment
	if childFrag.Size.Height != 10 {
		t.Errorf("expected child height 10 (50%% of 20), got %d", childFrag.Size.Height)
	}
}

// TestBlockLayout_EmptyIFC_MinimumLineHeight verifies that a block element
// whose only child is an inline text node with empty data (no visible text)
// still occupies exactly 1 content row. This mirrors the browser rule that an
// IFC always reserves at least one line-box height, preventing the element
// from collapsing to zero content height.
func TestBlockLayout_EmptyIFC_MinimumLineHeight(t *testing.T) {
	// A text node that produces no clusters — simulates an empty <input> buffer.
	emptyText := &mockTextNode{
		mockNode: mockNode{
			style: &style.Computed{Display: style.DisplayInline},
		},
		data: "",
	}
	parent := &mockNode{
		style: &style.Computed{
			Display: style.DisplayBlock,
			Width:   style.Cells(20),
			Height:  style.Auto,
		},
		firstChild: emptyText,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// The block must be exactly 1 row tall (content only, no border/padding).
	if frag.Size.Height != 1 {
		t.Errorf("empty IFC: height = %d, want 1 (minimum line-box reserve)", frag.Size.Height)
	}
	// A phantom child fragment IS added for the empty IFC for cursor tracking.
	if len(frag.Children) != 1 {
		t.Errorf("empty IFC: Children count = %d, want 1", len(frag.Children))
	}
}

// TestBlockLayout_EmptyIFC_WithBorder verifies the compound case that most
// directly caused the visual bug: a bordered single-line input widget with no
// content must produce height = border.Top(1) + content(1) + border.Bottom(1)
// = 3 rows, not 2. Without the minimum-line-box reserve the content row was
// missing, rendering two border lines back-to-back with no gap between them.
func TestBlockLayout_EmptyIFC_WithBorder(t *testing.T) {
	emptyText := &mockTextNode{
		mockNode: mockNode{
			style: &style.Computed{Display: style.DisplayInline},
		},
		data: "",
	}
	// Bordered inline-block, 20 cells wide — mirrors the InputElement default style.
	parent := &mockNode{
		style: &style.Computed{
			Display: style.DisplayInlineBlock,
			Width:   style.Cells(20),
			Height:  style.Auto,
			Border:  style.SingleBorder(),
		},
		firstChild: emptyText,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// border.Top(1) + content(1) + border.Bottom(1) = 3.
	// Before the fix this was 2 (border.Top + border.Bottom only).
	const wantHeight = 3
	if frag.Size.Height != wantHeight {
		t.Errorf("empty IFC with border: height = %d, want %d (top-border + content + bottom-border)",
			frag.Size.Height, wantHeight)
	}
	if frag.Size.Width != 20 {
		t.Errorf("empty IFC with border: width = %d, want 20", frag.Size.Width)
	}
}

func TestPercentResolvesAgainstContentBox(t *testing.T) {
	// Parent: width=20, border=1 each side, padding=2 each side → content-box=14.
	// Child: width=50% → resolves against content-box (14), giving 7.
	parentStyle := &style.Computed{
		Width:   style.Cells(20),
		Height:  style.Auto,
		Border:  style.SingleBorder(),
		Padding: style.EdgeValues[int]{Left: 2, Right: 2, Top: 2, Bottom: 2},
	}
	childStyle := &style.Computed{
		Width:  style.Percent(50),
		Height: style.Cells(1),
	}

	child := &mockNode{style: childStyle}
	parent := &mockNode{style: parentStyle, firstChild: child}

	space := layout.ConstraintSpace{
		AvailableSize:   layout.Sz(100, 100),
		ContainingSpace: layout.Sz(100, 100),
		ContainerSpace:  layout.Sz(100, 100),
	}

	frag := layout.GetAlgorithm(parent).Layout(testCellContext(), parent, space)

	// Parent content-box = 20 - 2(border) - 4(padding) = 14. Child = 50% of 14 = 7.
	if len(frag.Children) == 0 {
		t.Fatal("expected at least one child fragment")
	}
	childFrag := frag.Children[0].Fragment
	if childFrag.Size.Width != 7 {
		t.Errorf("expected child width=7 (50%% of content-box 14), got %d", childFrag.Size.Width)
	}
}

func TestContainerSpaceFlowsToGrandchild(t *testing.T) {
	// Three-level tree: viewport(W:100) → parent(W:50, padding:5each) → grandchild(W:50%).
	// parent content-box = 50 - 10 = 40.
	// grandchild 50% must resolve against parent's content-box (40), not its border-box (50)
	// and not the viewport (100).
	parentStyle := &style.Computed{
		Width:   style.Cells(50),
		Height:  style.Auto,
		Padding: style.EdgeValues[int]{Left: 5, Right: 5, Top: 0, Bottom: 0},
	}
	grandchildStyle := &style.Computed{
		Width:  style.Percent(50),
		Height: style.Cells(1),
	}
	grandchild := &mockNode{style: grandchildStyle}
	parent := &mockNode{style: parentStyle, firstChild: grandchild}
	root := &mockNode{
		style:      &style.Computed{Width: style.Cells(100), Height: style.Auto},
		firstChild: parent,
	}

	space := layout.ConstraintSpace{
		AvailableSize:   layout.Sz(100, 100),
		ContainingSpace: layout.Sz(100, 100),
		ContainerSpace:  layout.Sz(100, 100),
	}

	rootFrag := layout.GetAlgorithm(root).Layout(testCellContext(), root, space)

	if len(rootFrag.Children) == 0 {
		t.Fatal("root has no children")
	}
	parentFrag := rootFrag.Children[0].Fragment
	if len(parentFrag.Children) == 0 {
		t.Fatal("parent has no children")
	}
	gcFrag := parentFrag.Children[0].Fragment

	// grandchild = 50% of parent content-box (40) = 20
	if gcFrag.Size.Width != 20 {
		t.Errorf("expected grandchild width=20 (50%% of content-box 40), got %d", gcFrag.Size.Width)
	}
}

func TestBlockChildUsesContainerSpace(t *testing.T) {
	// Parent: W=40, border=1 each side, padding=2 each side.
	// Child: W=auto, margin=3 each side.
	// childAvailWidth = 40 - 2 (border) - 4 (padding) - 6 (margin) = 28.
	parentStyle := &style.Computed{
		Width:   style.Cells(40),
		Height:  style.Auto,
		Border:  style.SingleBorder(),
		Padding: style.EdgeValues[int]{Left: 2, Right: 2, Top: 0, Bottom: 0},
	}
	childStyle := &style.Computed{
		Width:  style.Auto,
		Height: style.Cells(1),
		Margin: style.EdgeValues[int]{Left: 3, Right: 3},
	}
	child := &mockNode{style: childStyle}
	parent := &mockNode{style: parentStyle, firstChild: child}

	// Do NOT fix inline size so parent resolves its own KindCells width=40.
	space := layout.ConstraintSpace{
		AvailableSize:   layout.Sz(100, 100),
		ContainingSpace: layout.Sz(100, 100),
		ContainerSpace:  layout.Sz(100, 100),
	}

	frag := layout.GetAlgorithm(parent).Layout(testCellContext(), parent, space)

	if len(frag.Children) == 0 {
		t.Fatal("expected child fragment")
	}
	childFrag := frag.Children[0].Fragment

	// 40 - 1(L) - 1(R) - 2(PL) - 2(PR) - 3(ML) - 3(MR) = 28
	if childFrag.Size.Width != 28 {
		t.Errorf("expected child width=28, got %d", childFrag.Size.Width)
	}
}

func BenchmarkLayoutWithContainerSpace(b *testing.B) {
	// Build a 50-node tree with mixed block and inline children.
	makeChild := func(w, h int) *mockNode {
		n := &mockNode{style: &style.Computed{
			Width:  style.Cells(w),
			Height: style.Cells(h),
		}}
		return n
	}

	// Link 50 siblings.
	first := makeChild(10, 1)
	prev := first
	for i := 1; i < 50; i++ {
		n := makeChild(10, 1)
		prev.nextSibling = n
		prev = n
	}

	root := &mockNode{
		style: &style.Computed{
			Display: style.DisplayBlock,
			Width:   style.Cells(100),
			Height:  style.Auto,
		},
		firstChild: first,
	}

	space := layout.ConstraintSpace{
		AvailableSize:     layout.Sz(100, 1000),
		ContainingSpace:   layout.Sz(100, 1000),
		ContainerSpace:    layout.Sz(100, 1000),
		IsFixedInlineSize: true,
	}

	ctx := testCellContext()
	for b.Loop() {
		root.cachedFragment = nil
		// Invalidate children caches too.
		for n := root.firstChild; n != nil; {
			mn := n.(*mockNode)
			mn.cachedFragment = nil
			n = mn.nextSibling
		}
		_ = layout.GetAlgorithm(root).Layout(ctx, root, space)
	}
}
