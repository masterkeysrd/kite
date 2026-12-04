package layout_test

import (
	"testing"

	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/geom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/style"
)

type mockCursorNode struct {
	mockNode
}

func (m *mockCursorNode) ProvidesCursor() bool                     { return true }
func (m *mockCursorNode) LogicalNode() dom.Node                    { return m }
func (m *mockCursorNode) TagName() string                          { return "input" }
func (m *mockCursorNode) ID() string                               { return "" }
func (m *mockCursorNode) SetID(string)                             {}
func (m *mockCursorNode) Class() string                            { return "" }
func (m *mockCursorNode) SetClass(string)                          {}
func (m *mockCursorNode) Attribute(string) (string, bool)          { return "", false }
func (m *mockCursorNode) SetAttribute(string, string)              {}
func (m *mockCursorNode) RemoveAttribute(string)                   {}
func (m *mockCursorNode) HasAttribute(string) bool                 { return false }
func (m *mockCursorNode) EachAttribute(func(string, string) bool)  {}
func (m *mockCursorNode) QuerySelector(string) dom.Element         { return nil }
func (m *mockCursorNode) ReplaceWith(...dom.Node) dom.Element      { return m }
func (m *mockCursorNode) RawStyle() style.Style                    { return style.S() }
func (m *mockCursorNode) DefaultStyle() style.Style                { return style.S() }
func (m *mockCursorNode) IntrinsicStyle() style.Style              { return style.S() }
func (m *mockCursorNode) AttachUARoot(dom.Node)                    {}
func (m *mockCursorNode) Scroll() (int, int)                       { return 0, 0 }
func (m *mockCursorNode) ScrollTo(int, int)                        {}
func (m *mockCursorNode) ScrollBy(int, int)                        {}
func (m *mockCursorNode) ScrollCursorIntoView()                    {}
func (m *mockCursorNode) GetBoundingClientRect() (geom.Rect, bool) { return geom.Rect{}, false }
func (m *mockCursorNode) TabIndex() int                            { return 0 }
func (m *mockCursorNode) SetTabIndex(int)                          {}
func (m *mockCursorNode) Focus()                                   {}
func (m *mockCursorNode) Blur()                                    {}
func (m *mockCursorNode) IsFocusable() bool                        { return true }

var _ dom.Element = (*mockCursorNode)(nil)

func TestMaxScroll_CursorProvider(t *testing.T) {
	// Viewport 10x1.
	// Content fits exactly (10x1).
	// Cursor provider should NOT get the extra 1-cell scroll if it fits exactly.
	// (Actually, the logic says 'extentW >= viewport.Width', so it WILL get it if it fits exactly).
	// Let's re-verify the intended behavior.
	// If content is 10 and viewport is 10, maxSX should be 1 so the cursor can sit at index 10.

	node := &mockCursorNode{
		mockNode: mockNode{
			style: &style.Computed{
				Width:      style.Cells(10),
				Height:     style.Cells(1),
				WhiteSpace: style.WhiteSpacePre,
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
		style: &style.Computed{
			Border:  style.SingleBorder(),
			Padding: style.Edges(1),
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
}

func BenchmarkChildViewport(b *testing.B) {
	frag := &layout.Fragment{
		Node: &mockNode{style: &style.Computed{OverflowX: style.OverflowClip}},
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
			style: &style.Computed{
				OverflowX: style.OverflowVisible,
				OverflowY: style.OverflowVisible,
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
		style: &style.Computed{
			Width:  style.Percent(100),
			Height: style.Auto,
		},
		firstChild: &mockTextNode{
			mockNode: mockNode{style: &style.Computed{Display: style.DisplayInline}},
			data:     "Sign In",
		},
	}

	h := layout.IntrinsicBlockSize(testCellContext(), node, 30)
	if h != 1 {
		t.Errorf("expected IntrinsicBlockSize=1 for single-line percent-width node, got %d "+
			"(ContainerSpace not propagated in probe?)", h)
	}
}
