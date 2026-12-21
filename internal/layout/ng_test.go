package layout_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"

	"github.com/masterkeysrd/kite/internal/layout"
)

type mockCursorNode struct {
	mockNode
}

func (m *mockCursorNode) ProvidesCursor() bool  { return true }
func (m *mockCursorNode) LogicalNode() dom.Node { return m }

func TestMaxScroll_CursorProvider(t *testing.T) {
	// Viewport 10x1.
	// Content fits exactly (10x1).
	// Cursor provider should NOT get the extra 1-cell scroll if it fits exactly.
	// (Actually, the logic says 'extentW >= viewport.Width', so it WILL get it if it fits exactly).
	// Let's re-verify the intended behavior.
	// If content is 10 and viewport is 10, maxSX should be 1 so the cursor can sit at index 10.

	node := &mockCursorNode{
		mockNode: mockNode{
			style: &layout.Style{
				Width:      layout.Length(10),
				Height:     layout.Length(1),
				WhiteSpace: layout.WhiteSpacePre,
			},
		},
	}

	// Create a text fragment of width 10
	textFrag := &layout.Fragment{
		Size: layout.Sz(10, 1),
		Node: node,
	}

	metrics := testCellMetrics()
	frag := &layout.Fragment{
		Metrics: metrics,
		Size:    layout.Sz(10, 1),
		Node:    node,
		Children: []layout.FragmentLink{
			{Offset: layout.Pt(0, 0), Fragment: textFrag},
		},
	}

	maxSX, _ := layout.MaxScroll(frag)
	if maxSX != 1 {
		t.Errorf("expected maxSX 1 for cursor provider fitting exactly, got %d", maxSX)
	}

	// Content is smaller (5x1).
	// Should NOT get extra scroll.
	textFragSmall := &layout.Fragment{
		Size: layout.Sz(5, 1),
		Node: node,
	}
	fragSmall := &layout.Fragment{
		Metrics: metrics,
		Size:    layout.Sz(10, 1),
		Node:    node,
		Children: []layout.FragmentLink{
			{Offset: layout.Pt(0, 0), Fragment: textFragSmall},
		},
	}

	maxSXSmall, _ := layout.MaxScroll(fragSmall)
	if maxSXSmall != 0 {
		t.Errorf("expected maxSX 0 for cursor provider smaller than viewport, got %d", maxSXSmall)
	}
}

func TestResolveDecorations(t *testing.T) {
	node := &mockNode{
		style: &layout.Style{
			BorderWidth: uniformEdges(1),
			Padding:     uniformEdges(1),
		},
	}

	// 1. No scrollbars
	decor := testCellMetrics().ResolveDecorations(node, false, false)
	// Insets = Border(1) + Padding(1) = 2 all sides
	expected := layout.Edges{Top: 2, Right: 2, Bottom: 2, Left: 2}
	if decor.Insets != expected {
		t.Errorf("expected insets %v, got %v", expected, decor.Insets)
	}

	// 2. Vertical scrollbar
	decorY := testCellMetrics().ResolveDecorations(node, false, true)
	// Insets.Right should increment by 1
	if decorY.Insets.Right != 3 {
		t.Errorf("expected right inset 3 with scrollbarY, got %d", decorY.Insets.Right)
	}

	// 3. Horizontal scrollbar
	decorX := testCellMetrics().ResolveDecorations(node, true, false)
	// Insets.Bottom should increment by 1
	if decorX.Insets.Bottom != 3 {
		t.Errorf("expected bottom inset 3 with scrollbarX, got %d", decorX.Insets.Bottom)
	}

	// 4. Both scrollbars
	decorXY := testCellMetrics().ResolveDecorations(node, true, true)
	if decorXY.Insets.Right != 3 || decorXY.Insets.Bottom != 3 {
		t.Errorf("expected insets {R:3, B:3} with both scrollbars, got %v", decorXY.Insets)
	}

	// Viewport size check
	outer := layout.Sz(20, 10)
	// decorXY insets: T:2, R:3, B:3, L:2
	// width = 20 - 2 - 3 = 15
	// height = 10 - 2 - 3 = 5
	vp := decorXY.ViewportSize(outer)
	if vp.Width != 15 || vp.Height != 5 {
		t.Errorf("expected viewport 15x5, got %dx%d", vp.Width, vp.Height)
	}

	// 5. Custom per-element scrollbar width/height overrides metrics.
	customNode := &mockNode{
		style: &layout.Style{
			BorderWidth:     uniformEdges(1),
			Padding:         uniformEdges(1),
			ScrollbarWidth:  3,
			ScrollbarHeight: 2,
		},
	}
	customDecor := testCellMetrics().ResolveDecorations(customNode, true, true)
	if customDecor.Insets.Right != 5 || customDecor.Insets.Bottom != 4 {
		t.Errorf("expected custom insets {R:5, B:4}, got %+v", customDecor.Insets)
	}
	frag := &layout.Fragment{
		Metrics:       testCellMetrics(),
		Node:          customNode,
		HasScrollbarX: true,
		HasScrollbarY: true,
	}
	if sbSize := frag.ScrollbarSize(); sbSize.Width != 3 || sbSize.Height != 2 {
		t.Errorf("ScrollbarSize() = %+v, want {3, 2}", sbSize)
	}
}

func BenchmarkResolveDecorations(b *testing.B) {
	node := &mockNode{
		style: &layout.Style{
			BorderWidth:     uniformEdges(1),
			Padding:         uniformEdges(2),
			ScrollbarWidth:  10,
			ScrollbarHeight: 10,
		},
	}
	m := testCellMetrics()
	b.ReportAllocs()
	for b.Loop() {
		_ = m.ResolveDecorations(node, true, true)
	}
}

func TestChildViewportPadding(t *testing.T) {
	parent := layout.Rect{Size: layout.Sz(40, 30)}
	for _, tc := range []struct {
		name string
		y    layout.Overflow
		want layout.Rect
	}{
		{"horizontal", layout.OverflowVisible, layout.Rect{
			Origin: layout.Pt(1, 0), Size: layout.Sz(9, 30),
		}},
		{"both", layout.OverflowAuto, layout.Rect{
			Origin: layout.Pt(1, 1), Size: layout.Sz(9, 5),
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &layout.Fragment{
				Node: &mockNode{style: &layout.Style{
					BorderWidth: uniformEdges(1), Padding: uniformEdges(2),
					OverflowX: layout.OverflowAuto, OverflowY: tc.y,
				}},
				Size: layout.Sz(12, 8), Metrics: testCellMetrics(),
				HasScrollbarX: true, HasScrollbarY: true,
				Children: []layout.FragmentLink{{
					Offset: layout.Pt(3, 3), Fragment: &layout.Fragment{Size: layout.Sz(10, 8)},
				}},
			}
			if _, clip := f.ChildViewport(layout.Point{}, parent); clip != tc.want {
				t.Errorf("clip = %v, want %v", clip, tc.want)
			}
			if x, y := layout.MaxScroll(f); x != 5 || y != 7 {
				t.Errorf("maximum scroll = (%d,%d), want (5,7)", x, y)
			}
		})
	}
}

func BenchmarkChildViewport(b *testing.B) {
	frag := &layout.Fragment{
		Node: &mockNode{style: &layout.Style{OverflowX: layout.OverflowClip}},
		Size: layout.Sz(80, 24),
	}
	clip := layout.InfiniteRect()

	for b.Loop() {
		frag.ChildViewport(layout.Point{}, clip)
	}
}

func BenchmarkScrolledAbsoluteBounds_Baseline(b *testing.B) {
	target := &mockNode{}

	var buildTree func(depth int, isTargetBranch bool) *layout.Fragment
	buildTree = func(depth int, isTargetBranch bool) *layout.Fragment {
		if depth == 10 {
			var node layout.Node = &mockNode{}
			if isTargetBranch {
				node = target
			}
			return &layout.Fragment{
				Node: node,
				Size: layout.Sz(10, 10),
			}
		}

		children := make([]layout.FragmentLink, 3)
		for i := range 3 {
			childFrag := buildTree(depth+1, isTargetBranch && (i == 2))
			children[i] = layout.FragmentLink{
				Fragment: childFrag,
				Offset:   layout.Pt(layout.Unit(i)*10, 0),
			}
		}

		return &layout.Fragment{
			Node:     &mockNode{},
			Size:     layout.Sz(100, 100),
			Children: children,
		}
	}

	rootFrag := buildTree(1, true)

	b.ReportAllocs()
	for b.Loop() {
		_, _, _ = layout.ScrolledAbsoluteBounds(rootFrag, target)
	}
}

func BenchmarkScrolledAbsoluteBounds_Path(b *testing.B) {
	target := &mockNode{}

	var buildTree func(depth int, currentPath []layout.Node, isTargetBranch bool) (*layout.Fragment, []layout.Node)
	buildTree = func(depth int, currentPath []layout.Node, isTargetBranch bool) (*layout.Fragment, []layout.Node) {
		node := &mockNode{
			style: &layout.Style{
				OverflowX: layout.OverflowVisible,
				OverflowY: layout.OverflowVisible,
			},
		}
		var newPath []layout.Node
		if isTargetBranch {
			newPath = append(currentPath, node)
		}
		if depth == 10 {
			if isTargetBranch {
				newPath[len(newPath)-1] = target
				return &layout.Fragment{
					Node: target,
					Size: layout.Sz(10, 10),
				}, newPath
			}
			return &layout.Fragment{
				Node: &mockNode{},
				Size: layout.Sz(10, 10),
			}, nil
		}

		children := make([]layout.FragmentLink, 3)
		var targetPath []layout.Node
		for i := range 3 {
			var childFrag *layout.Fragment
			if i == 2 && isTargetBranch {
				childFrag, targetPath = buildTree(depth+1, newPath, true)
			} else {
				childFrag, _ = buildTree(depth+1, nil, false)
			}
			children[i] = layout.FragmentLink{
				Fragment: childFrag,
				Offset:   layout.Pt(layout.Unit(i)*10, 0),
			}
		}

		return &layout.Fragment{
			Node:     node,
			Size:     layout.Sz(100, 100),
			Children: children,
		}, targetPath
	}

	rootFrag, targetPath := buildTree(1, nil, true)

	b.ReportAllocs()
	for b.Loop() {
		_, _, _ = layout.ScrolledAbsoluteBoundsPath(rootFrag, target, targetPath)
	}
}

// TestIntrinsicBlockSize_PercentWidthChild guards the fix for the kite-dump.json
// regression: a flex column item with width:100% was probed by IntrinsicBlockSize
// with ContainerSpace={0,0}, causing the IFC to place each character on its own
// line and return a vastly inflated height (e.g. 7 instead of 1).
func TestIntrinsicBlockSize_PercentWidthChild(t *testing.T) {
	// A plain box with width:100% and a single line of text.
	// IntrinsicBlockSize(node, 30) should return 1 — one line of text.
	node := &mockNode{
		style: &layout.Style{
			Width:  layout.Percent(100),
			Height: layout.Auto(),
		},
		firstChild: &mockTextNode{
			mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline}},
			data:     "Sign In",
		},
	}

	h := layout.IntrinsicBlockSize(testCellContext(), node, 30)
	if h != 1 {
		t.Errorf("expected IntrinsicBlockSize=1 for single-line percent-width node, got %d "+
			"(ContainerSpace not propagated in probe?)", h)
	}
}

const (
	autoViewportWidth  = layout.Unit(120)
	autoViewportHeight = layout.Unit(40)
	autoTurnHeight     = layout.Unit(2)
	autoTurnCount      = 60
)

// countingNode wraps mockNode so a test can see how often a node was laid
// out and make a dirty node miss its layout cache like a render object does.
type countingNode struct {
	*mockNode
	layouts int
}

func (n *countingNode) CachedLayout(space layout.ConstraintSpace) *layout.Fragment {
	if n.dirty {
		return nil
	}

	return n.mockNode.CachedLayout(space)
}

func (n *countingNode) SetCachedLayout(space layout.ConstraintSpace, frag *layout.Fragment) {
	n.layouts++
	n.mockNode.SetCachedLayout(space, frag)
}

// autoScrollFixture is an OverflowAuto container holding fixed-height turns.
type autoScrollFixture struct {
	root     *countingNode
	turns    []*countingNode
	space    layout.ConstraintSpace
	algo     layout.Algorithm
	ctx      *layout.Context
	turnSize layout.Unit
}

func newAutoScrollFixture(
	display layout.Display,
	turns int,
	configure func(*layout.Style),
) *autoScrollFixture {
	rootStyle := layout.DefaultStyle()
	rootStyle.Display = display
	rootStyle.FlexDirection = layout.FlexColumn
	rootStyle.OverflowX, rootStyle.OverflowY = layout.OverflowAuto, layout.OverflowAuto
	rootStyle.AutoScrollbarX, rootStyle.AutoScrollbarY = true, true
	rootStyle.Width = layout.Length(autoViewportWidth)
	rootStyle.Height = layout.Length(autoViewportHeight)
	if configure != nil {
		configure(&rootStyle)
	}

	root := &countingNode{mockNode: &mockNode{style: &rootStyle}}
	root.self = root

	f := &autoScrollFixture{root: root, turnSize: autoTurnHeight}
	for range turns {
		f.appendTurn()
	}

	viewport := layout.Sz(autoViewportWidth, autoViewportHeight)
	f.space = layout.NewConstraintSpaceBuilder(viewport).
		SetIsFixedInlineSize(true).
		SetContainerSpace(viewport).
		ToConstraintSpace()
	f.algo = layout.GetAlgorithm(root)
	f.ctx = testCellContext()

	return f
}

func (f *autoScrollFixture) appendTurn() {
	style := layout.DefaultStyle()
	style.Width = layout.Percent(100)
	style.Height = layout.Length(f.turnSize)
	style.Flex = layout.FlexItem{Basis: layout.Auto()}

	turn := &countingNode{mockNode: &mockNode{style: &style}}
	turn.self = turn
	if len(f.turns) == 0 {
		f.root.firstChild = turn
	} else {
		f.turns[len(f.turns)-1].nextSibling = turn
	}
	f.turns = append(f.turns, turn)
}

func (f *autoScrollFixture) removeTurns(count int) {
	f.turns = f.turns[:len(f.turns)-count]
	if len(f.turns) == 0 {
		f.root.firstChild = nil

		return
	}
	f.turns[len(f.turns)-1].nextSibling = nil
}

// frame dirties the container and the last turn, then lays out.
func (f *autoScrollFixture) frame() *layout.Fragment {
	f.root.dirty = true
	if len(f.turns) > 0 {
		f.turns[len(f.turns)-1].dirty = true
	}
	for _, turn := range f.turns {
		turn.layouts = 0
	}

	return f.algo.Layout(f.ctx, f.root, f.space)
}

// unchangedLayouts counts layouts of every turn except the dirty last one.
func (f *autoScrollFixture) unchangedLayouts() int {
	total := 0
	for _, turn := range f.turns[:len(f.turns)-1] {
		total += turn.layouts
	}

	return total
}

var autoScrollDisplays = []struct {
	name    string
	display layout.Display
}{
	{"Block", layout.DisplayBlock},
	{"Flex", layout.DisplayFlex},
}

func BenchmarkOverflowAutoStreaming(b *testing.B) {
	for _, tc := range autoScrollDisplays {
		b.Run(tc.name, func(b *testing.B) {
			f := newAutoScrollFixture(tc.display, autoTurnCount, nil)
			f.frame()
			layouts := 0

			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				f.frame()
				layouts += f.unchangedLayouts()
			}
			b.ReportMetric(float64(layouts)/float64(b.N), "stale-layouts/op")
		})
	}
}

func TestOverflowAuto_SteadyStateLaysOutUnchangedChildrenOnce(t *testing.T) {
	for _, tc := range autoScrollDisplays {
		t.Run(tc.name, func(t *testing.T) {
			f := newAutoScrollFixture(tc.display, autoTurnCount, nil)
			f.frame()

			for i := range 3 {
				frag := f.frame()
				if !frag.HasScrollbarY {
					t.Fatalf("frame %d: want vertical scrollbar", i)
				}
				if got := f.unchangedLayouts(); got != 0 {
					t.Errorf("frame %d: %d unchanged turns re-laid out, want 0", i, got)
				}
				if got := f.turns[len(f.turns)-1].layouts; got != 1 {
					t.Errorf("frame %d: dirty turn laid out %d times, want 1", i, got)
				}
			}
		})
	}
}

func TestOverflowAuto_ShrinkingContentDropsScrollbar(t *testing.T) {
	for _, tc := range autoScrollDisplays {
		t.Run(tc.name, func(t *testing.T) {
			f := newAutoScrollFixture(tc.display, autoTurnCount, nil)
			if !f.frame().HasScrollbarY {
				t.Fatal("setup: want vertical scrollbar")
			}

			f.removeTurns(autoTurnCount - 5)
			frag := f.frame()

			if frag.HasScrollbarY || frag.ScrollbarSize() != (layout.Size{}) {
				t.Errorf("scrollbar = %v, want none", frag.ScrollbarSize())
			}
			for i, child := range frag.Children {
				if got := child.Fragment.Size.Width; got != autoViewportWidth {
					t.Errorf("turn %d width = %d, want %d", i, got, autoViewportWidth)
				}
			}
		})
	}
}

func TestOverflowAuto_GrowingContentAddsScrollbarThenStaysSinglePass(t *testing.T) {
	for _, tc := range autoScrollDisplays {
		t.Run(tc.name, func(t *testing.T) {
			f := newAutoScrollFixture(tc.display, 5, nil)
			if f.frame().HasScrollbarY {
				t.Fatal("setup: want no scrollbar while content fits")
			}

			for range autoTurnCount {
				f.appendTurn()
			}
			frag := f.frame()
			if !frag.HasScrollbarY || frag.ScrollbarSize().Width == 0 {
				t.Fatalf("scrollbar = %v, want vertical scrollbar", frag.ScrollbarSize())
			}

			f.frame()
			if got := f.unchangedLayouts(); got != 0 {
				t.Errorf("%d unchanged turns re-laid out after growth, want 0", got)
			}
		})
	}
}

func TestOverflowAuto_HorizontalScrollbarBehavesTheSame(t *testing.T) {
	wide := func(style *layout.Style) {
		style.Height = layout.Length(autoViewportHeight)
	}
	for _, tc := range autoScrollDisplays {
		t.Run(tc.name, func(t *testing.T) {
			f := newAutoScrollFixture(tc.display, 3, wide)
			for _, turn := range f.turns {
				turn.style.Width = layout.Length(autoViewportWidth + 20)
				turn.style.Height = layout.Length(2)
				turn.style.Flex = layout.FlexItem{Basis: layout.Auto()}
			}

			if !f.frame().HasScrollbarX {
				t.Fatal("want horizontal scrollbar for wide content")
			}
			f.frame()
			frag := f.frame()
			if !frag.HasScrollbarX {
				t.Fatal("steady state: want horizontal scrollbar")
			}
			if got := f.unchangedLayouts(); got != 0 {
				t.Errorf("%d unchanged turns re-laid out, want 0", got)
			}

			for _, turn := range f.turns {
				turn.style.Width = layout.Length(10)
				turn.dirty = true
			}
			if frag = f.frame(); frag.HasScrollbarX {
				t.Errorf("scrollbar = %v after shrinking, want none", frag.ScrollbarSize())
			}
		})
	}
}
