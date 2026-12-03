package layout_test

import (
	"fmt"
	"testing"

	"github.com/masterkeysrd/kite/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/layout/text"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/style"
)

func TestListLayout_MarkerSynthesis(t *testing.T) {
	tests := []struct {
		name       string
		styleType  style.ListStyleType
		expected   string
		expectFrag bool
	}{
		{"None", style.ListStyleNone, "", false},
		{"Disc", style.ListStyleDisc, "• ", true},
		{"Circle", style.ListStyleCircle, "○ ", true},
		{"Square", style.ListStyleSquare, "■ ", true},
		{"Decimal", style.ListStyleDecimal, "1. ", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			node := render.NewBox(nil, nil)
			node.SetComputedStyle(&style.Computed{
				Display:       style.DisplayListItem,
				ListStyleType: tt.styleType,
			})

			space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
			algo := &layout.ListAlgorithm{}
			frag := algo.Layout(nil, node, space)

			if !tt.expectFrag {
				// Search for text fragment in children
				found := false
				for _, child := range frag.Children {
					if len(child.Fragment.Text) > 0 {
						found = true
						break
					}
				}
				if found {
					t.Error("expected no marker fragment, but found one")
				}
				return
			}

			// The marker should be the first child
			if len(frag.Children) == 0 {
				t.Fatal("expected at least one child (the marker)")
			}

			markerFrag := frag.Children[0].Fragment
			if len(markerFrag.Text) == 0 {
				t.Fatal("first child should be a text fragment (the marker)")
			}

			// Reconstruct string from shaped clusters
			got := ""
			for _, cluster := range markerFrag.Text {
				got += string(cluster.Bytes)
			}

			if got != tt.expected {
				t.Errorf("expected marker %q, got %q", tt.expected, got)
			}
		})
	}
}

func TestListLayout_OrdinalCalculation(t *testing.T) {
	doc := dom.NewDocument()

	// Create a list of 5 items
	var nodes []layout.Node
	var domNodes []dom.Node

	for i := range 5 {
		el := doc.CreateElement("li", nil)
		ro := render.NewBox(el, el)
		ro.SetComputedStyle(&style.Computed{
			Display:       style.DisplayListItem,
			ListStyleType: style.ListStyleDecimal,
		})

		if i > 0 {
			domNodes[i-1].Parent().AppendChild(el)
		} else {
			parent := doc.CreateElement("ul", nil)
			parent.AppendChild(el)
		}

		nodes = append(nodes, ro)
		domNodes = append(domNodes, el)
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()

	for i, node := range nodes {
		algo := &layout.ListAlgorithm{}
		frag := algo.Layout(nil, node, space)

		expectedMarker := fmt.Sprintf("%d. ", i+1)
		markerFrag := frag.Children[0].Fragment

		got := ""
		for _, cluster := range markerFrag.Text {
			got += string(cluster.Bytes)
		}

		if got != expectedMarker {
			t.Errorf("item %d: expected marker %q, got %q", i, expectedMarker, got)
		}
	}
}

type mockListView struct {
	dom.View
	doc    dom.Document
	styles []*style.Computed
}

func (v *mockListView) GetComputedStyle(n dom.Node) *style.Computed {
	// Simple lookup based on child index in the <ul>
	parent := v.doc.Body()
	if parent == nil {
		// Try to find the <ul>
		for child := range v.doc.ChildNodes() {
			if el, ok := child.(dom.Element); ok && el.TagName() == "ul" {
				parent = el
				break
			}
		}
	}
	if parent == nil {
		return nil
	}

	idx := 0
	for child := range parent.ChildNodes() {
		if child == n {
			if idx < len(v.styles) {
				return v.styles[idx]
			}
		}
		idx++
	}
	return nil
}

func TestListLayout_InterruptedOrdinal(t *testing.T) {
	doc := dom.NewDocument()
	parent := doc.CreateElement("ul", nil)
	doc.AppendChild(parent)

	// Set a mock view so computeOrdinal can check styles.
	view := &mockListView{doc: doc}
	doc.(*internaldom.Document).SetDefaultView(view)

	createItem := func(isListItem bool) (dom.Node, layout.Node) {
		el := doc.CreateElement("li", nil)
		ro := render.NewBox(el, el)
		display := style.DisplayBlock
		if isListItem {
			display = style.DisplayListItem
		}
		ro.SetComputedStyle(&style.Computed{
			Display:       display,
			ListStyleType: style.ListStyleDecimal,
		})
		parent.AppendChild(el)
		view.styles = append(view.styles, ro.ComputedStyle())
		return el, ro
	}

	_, i1 := createItem(true)
	_, i2 := createItem(true)
	createItem(false) // Interrupter
	_, i3 := createItem(true)

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()

	check := func(node layout.Node, expected string) {
		algo := &layout.ListAlgorithm{}
		frag := algo.Layout(nil, node, space)
		markerFrag := frag.Children[0].Fragment
		got := ""
		for _, cluster := range markerFrag.Text {
			got += string(cluster.Bytes)
		}
		if got != expected {
			t.Errorf("expected marker %q, got %q", expected, got)
		}
	}

	check(i1, "1. ")
	check(i2, "2. ")
	check(i3, "1. ") // Reset because of interruption
}

func TestListLayout_MultiLineWrapping(t *testing.T) {
	// A list item with long text that should wrap
	node := render.NewBox(nil, nil)
	node.SetComputedStyle(&style.Computed{
		Display:       style.DisplayListItem,
		ListStyleType: style.ListStyleDisc, // "• " (width 2)
	})

	// Add a text child
	textNode := dom.NewDocument().CreateTextNode("this is a long text that should wrap", nil)
	renderText := render.NewText(textNode, nil)
	renderText.SetComputedStyle(&style.Computed{
		Display:      style.DisplayInline,
		OverflowWrap: style.OverflowWrapBreakWord, // Enable breaking
	})
	node.InsertChild(renderText, nil)

	// Available width 10. Marker is 2. Content width is 8.
	space := layout.NewConstraintSpaceBuilder(layout.Sz(10, 100)).ToConstraintSpace()
	algo := &layout.ListAlgorithm{}
	frag := algo.Layout(nil, node, space)

	// Marker should be at (0,0)
	if frag.Children[0].Offset != (layout.Pt(0, 0)) {
		t.Errorf("expected marker at (0,0), got %v", frag.Children[0].Offset)
	}

	// Content lines should be at X=2
	for i := 1; i < len(frag.Children); i++ {
		if frag.Children[i].Offset.X != 2 {
			t.Errorf("line %d: expected X=2, got %v", i, frag.Children[i].Offset.X)
		}
		if frag.Children[i].Fragment.Size.Width > 8 {
			t.Errorf("line %d: expected width <= 8, got %d", i, frag.Children[i].Fragment.Size.Width)
		}
	}
}

func BenchmarkListAlgorithm_Ordinal(b *testing.B) {
	count := 100
	var nodes []layout.Node

	for range count {
		li := &mockNode{
			style: &style.Computed{
				Display:       style.DisplayListItem,
				ListStyleType: style.ListStyleDecimal,
			},
		}
		nodes = append(nodes, li)
	}

	// Link siblings to allow ordinal computation via previous siblings
	var prev *mockNode
	for _, n := range nodes {
		curr := n.(*mockNode)
		if prev != nil {
			prev.nextSibling = curr
		}
		prev = curr
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 1000)).ToConstraintSpace()
	ctx := &layout.Context{}

	for b.Loop() {
		lastNode := nodes[count-1].(*mockNode)
		lastNode.cachedFragment = nil
		algo := layout.GetAlgorithm(lastNode)
		_ = algo.Layout(ctx, lastNode, space)
	}
}

func BenchmarkListAlgorithm_FullList(b *testing.B) {
	count := 100
	var nodes []layout.Node

	for range count {
		li := &mockNode{
			style: &style.Computed{
				Display:       style.DisplayListItem,
				ListStyleType: style.ListStyleDecimal,
			},
		}
		nodes = append(nodes, li)
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 1000)).ToConstraintSpace()
	ctx := &layout.Context{}

	for b.Loop() {
		for _, node := range nodes {
			mn := node.(*mockNode)
			mn.cachedFragment = nil
			algo := layout.GetAlgorithm(node)
			_ = algo.Layout(ctx, node, space)
		}
	}
}

func BenchmarkListAlgorithm_InlineChildren(b *testing.B) {
	const count = 100
	inlineStyle := &style.Computed{
		Display: style.DisplayInline,
		Width:   style.Cells(10),
		Height:  style.Cells(1),
	}

	var nodes []layout.Node
	for range count {
		// Each list item has one inline child
		child := &mockInlineNode{mockNode: mockNode{style: inlineStyle}}
		li := &mockNode{
			style: &style.Computed{
				Display:       style.DisplayListItem,
				ListStyleType: style.ListStyleDecimal,
			},
			firstChild: child,
		}
		nodes = append(nodes, li)
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 1000)).ToConstraintSpace()
	ctx := &layout.Context{}

	b.ReportAllocs()
	for b.Loop() {
		for _, node := range nodes {
			mn := node.(*mockNode)
			mn.cachedFragment = nil
			algo := layout.GetAlgorithm(node)
			_ = algo.Layout(ctx, node, space)
		}
	}
}

func TestListCacheFollowsMarkerGap(t *testing.T) {
	metrics := layout.DefaultTUIMetrics()
	ctx := layout.Context{Metrics: &metrics}
	item := scaleBox(style.DisplayListItem)
	item.style.ListStyleType = style.ListStyleDisc
	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	for _, tc := range []struct {
		name string
		gap  layout.Unit
	}{{"initial gap", 1}, {"wider gap", 12}, {"no gap", 0}} {
		t.Run(tc.name, func(t *testing.T) {
			metrics.ListMarkerGap = tc.gap
			frag := layout.GetAlgorithm(item).Layout(&ctx, item, space)
			if len(frag.Children) != 1 {
				t.Fatal("expected a marker fragment")
			}
			want := layout.Unit(text.NewShaper(0).MeasureRun("•")) + tc.gap
			if got := frag.Children[0].Fragment.Size.Width; got != want {
				t.Errorf("marker column width = %d; want %d", got, want)
			}
			if got := layout.IntrinsicMinMaxSizes(&ctx, item).Min; got != want {
				t.Errorf("intrinsic width = %d; want %d", got, want)
			}
		})
	}
}
