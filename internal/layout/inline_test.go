package layout_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/layout"
)

// TestSingleRunLineOwnership compares packed lines with a trailing zero-width break.
func TestSingleRunLineOwnership(t *testing.T) {
	ctx := testCellContext()
	text := newTextNode("title")
	atomic := scaleBox(layout.DisplayInlineBlock)
	atomic.style.Width = layout.Length(5)
	atomic.style.Height = layout.Length(2)
	for _, tc := range []struct {
		name string
		item layout.InlineItem
	}{
		{"text", layout.InlineItem{
			Type: layout.InlineText, Node: text, Text: ctx.Shaper.ShapeRun("title", text).Clusters,
		}},
		{"atomic", layout.InlineItem{Type: layout.InlineAtomic, Node: atomic}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			build := func(items ...layout.InlineItem) *layout.Fragment {
				t.Helper()
				breaker := layout.AcquireLineBreaker(
					items, 20, layout.TextAlignRight, layout.AlignStart, layout.TextOverflowClip,
				)
				defer layout.ReleaseLineBreaker(breaker)
				line, ok := breaker.NextLine(ctx)
				if !ok {
					t.Fatal("missing line")
				}
				return line.ToFragment()
			}
			got := build(tc.item)
			if len(got.Children) != 1 {
				t.Fatalf("got %d children, want one", len(got.Children))
			}
			child := got.Children[0].Fragment
			if tc.item.Type == layout.InlineAtomic && child != atomic.Fragment() {
				t.Fatal("atomic child lost its independent identity")
			}
			br := layout.InlineItem{Type: layout.InlineBr}
			build(br)
			want := *build(tc.item, br)
			if len(want.Children) != 2 {
				t.Fatal("expected general path with break")
			}
			want.Children = want.Children[:1]
			if !reflect.DeepEqual(got, &want) {
				t.Errorf("packed line differs after reuse: %+v, want %+v", got, want)
			}
		})
	}
}

func TestInlineLayout_BasicText(t *testing.T) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display: layout.DisplayInline,
			},
		},
		data: "Hello World",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(20),
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Should have one child (the LineBox fragment)
	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}

	lineBoxFrag := frag.Children[0].Fragment
	if lineBoxFrag.Size.Width != 11 { // "Hello World" length
		t.Errorf("expected LineBox width 11, got %d", lineBoxFrag.Size.Width)
	}

	// LineBox should have one child (the text fragment)
	if len(lineBoxFrag.Children) != 1 {
		t.Fatalf("expected 1 child in LineBox, got %d", len(lineBoxFrag.Children))
	}

	textFrag := lineBoxFrag.Children[0].Fragment
	if string(textFrag.Text[0].Bytes) != "H" {
		t.Errorf("expected first cluster to be 'H', got %s", string(textFrag.Text[0].Bytes))
	}
}

// inlineTextStyle returns a minimal DisplayInline style.
func inlineTextStyle() *layout.Style {
	return &layout.Style{Display: layout.DisplayInline}
}

// blockStyleW returns a DisplayBlock style with the given cell width.
func blockStyleW(w int) *layout.Style {
	return &layout.Style{Display: layout.DisplayBlock, Width: layout.Length(layout.Unit(w))}
}

func buildItemsFromBlock(blockNode layout.Node) []layout.InlineItem {
	b := layout.NewInlineItemsBuilder(testCellShaper{}, blockNode)
	return b.Build(blockNode)
}

// textItemsOnly filters an item list to InlineText entries.
func textItemsOnly(items []layout.InlineItem) []layout.InlineItem {
	var out []layout.InlineItem
	for _, it := range items {
		if it.Type == layout.InlineText {
			out = append(out, it)
		}
	}
	return out
}

// chainTextNodes links a sequence of mockTextNode values into a sibling list
// (each node's mockNode.nextSibling points to the next) and returns the first
// node as the head Node.
func chainTextNodes(nodes ...*mockTextNode) layout.Node {
	for i := 0; i < len(nodes)-1; i++ {
		nodes[i].nextSibling = nodes[i+1]
	}
	return nodes[0]
}

// runIFCLayout builds a block parent with the given inline children (connected via
// chainTextNodes) and runs the full block layout algorithm at the given width.
func runIFCLayout(t *testing.T, width layout.Unit, nodes ...*mockTextNode) *layout.Fragment {
	t.Helper()
	head := chainTextNodes(nodes...)
	parent := &mockNode{
		style:      blockStyleW(int(width)),
		firstChild: head,
	}
	space := layout.NewConstraintSpaceBuilder(layout.Sz(width, 1000)).
		SetIsFixedInlineSize(true).
		ToConstraintSpace()
	return layout.GetAlgorithm(parent).Layout(testCellContext(), parent, space)
}

// newTextNode creates a mockTextNode with DisplayInline style and the given text.
func newTextNode(data string) *mockTextNode {
	return &mockTextNode{
		mockNode: mockNode{style: inlineTextStyle()},
		data:     data,
	}
}

// newTextNodeWS creates a mockTextNode with a specific WhiteSpace style.
func newTextNodeWS(data string, ws layout.WhiteSpace) *mockTextNode {
	return &mockTextNode{
		mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline, WhiteSpace: ws}},
		data:     data,
	}
}

type cachedCellRuns map[string]layout.ShapedRun

var _ layout.TextShaper = (*cachedCellRuns)(nil)

func (runs *cachedCellRuns) ShapeRun(source string, _ layout.Node) layout.ShapedRun {
	return (*runs)[source]
}

func TestInlineItemsBuilder_FirstItemSharing(t *testing.T) {
	runs := cachedCellRuns{}
	for _, source := range []string{"ab ", " ab"} {
		runs[source] = testCellShaper{}.ShapeRun(source, nil)
	}
	for _, tc := range []struct {
		source  string
		shared  bool
		advance layout.Unit
	}{{"ab ", true, 1}, {" ab", false, 0}} {
		n := newTextNode(tc.source)
		items := layout.NewInlineItemsBuilder(&runs, n).Build(n)
		cached := runs[tc.source].Clusters
		if len(items) != 1 || len(items[0].Text) != len(cached) {
			t.Fatalf("%q: expected one complete text run", tc.source)
		}
		first := &items[0].Text[0]
		if (first == &cached[0]) != tc.shared || first.Advance != tc.advance || first.BreakClass != layout.BreakNone {
			t.Errorf("%q: shared=%v, first cluster=%+v", tc.source, first == &cached[0], first)
		}
		if cached[0].Advance != 1 || cached[0].BreakClass != layout.BreakNone {
			t.Errorf("%q: cached first cluster changed: %+v", tc.source, cached[0])
		}
	}

	block := shapedBlock(newTextNode("ab "), newTextNode("ab "))
	ctx := &layout.Context{Shaper: &runs}
	algo := layout.GetAlgorithm(block)
	if sizes := algo.ComputeMinMaxSizes(ctx, block); sizes != (layout.MinMaxSizes{Min: 3, Max: 6}) {
		t.Errorf("intrinsic widths = %+v, want min 3, max 6", sizes)
	}
	lines := algo.Layout(ctx, block, fixedWidth(4)).Children
	if len(lines) != 2 || lines[0].Fragment.Size.Width != 3 || lines[1].Fragment.Size.Width != 3 {
		t.Fatal("expected two three-cell lines split at the item boundary")
	}
	if runs["ab "].Clusters[0].BreakClass != layout.BreakNone {
		t.Error("cross-item break promotion mutated the shared run")
	}
}

// TestInlineItemsBuilder_SingleNode_BreakSoftWithinWord verifies that the shaper
// correctly assigns BreakSoft to the non-space cluster that immediately follows a
// space within a single text node. This is pre-existing behaviour and serves as a
// baseline for the cross-item tests below.
func TestInlineItemsBuilder_SingleNode_BreakSoftWithinWord(t *testing.T) {
	// "hello world" → index 6 ('w') follows the space at index 5.
	node := newTextNode("hello world")
	prefix := &mockNode{style: &layout.Style{Display: layout.DisplayInlineBlock}, nextSibling: node}
	parent := &mockNode{
		style:      blockStyleW(40),
		firstChild: prefix,
	}

	items := textItemsOnly(buildItemsFromBlock(parent))
	if len(items) != 1 {
		t.Fatalf("expected 1 InlineText item, got %d", len(items))
	}

	clusters := items[0].Text
	// h=0 e=1 l=2 l=3 o=4 ' '=5 w=6 …
	if clusters[6].BreakClass != layout.BreakSoft {
		t.Errorf("cluster[6] ('w'): BreakClass = %v, want BreakSoft", clusters[6].BreakClass)
	}
	if clusters[0].BreakClass != layout.BreakNone {
		t.Errorf("cluster[0] ('h'): BreakClass = %v, want BreakNone", clusters[0].BreakClass)
	}
}

// TestInlineItemsBuilder_CrossItem_BreakSoftAfterSpace is the core unit test for
// the fix. When node1 ends with a space and node2 starts with a non-space, the
// first cluster of node2 must be promoted to BreakSoft.
func TestInlineItemsBuilder_CrossItem_BreakSoftAfterSpace(t *testing.T) {
	node1 := newTextNode("foo ") // trailing space → lastWasSpace = true
	node2 := newTextNode("bar")  // 'b' must become BreakSoft
	parent := &mockNode{
		style:      blockStyleW(40),
		firstChild: chainTextNodes(node1, node2),
	}

	items := textItemsOnly(buildItemsFromBlock(parent))
	if len(items) != 2 {
		t.Fatalf("expected 2 InlineText items, got %d", len(items))
	}

	if items[1].Text[0].BreakClass != layout.BreakSoft {
		t.Errorf("node2 cluster[0] ('b'): BreakClass = %v, want BreakSoft (cross-item word boundary missing)", items[1].Text[0].BreakClass)
	}
}

// TestInlineItemsBuilder_CrossItem_NoBreakWhenNoTrailingSpace verifies that if
// node1 does NOT end with a space, no BreakSoft is injected onto node2.
func TestInlineItemsBuilder_CrossItem_NoBreakWhenNoTrailingSpace(t *testing.T) {
	node1 := newTextNode("foo") // no trailing space
	node2 := newTextNode("bar") // 'b' must remain BreakNone
	parent := &mockNode{
		style:      blockStyleW(40),
		firstChild: chainTextNodes(node1, node2),
	}

	items := textItemsOnly(buildItemsFromBlock(parent))
	if len(items) != 2 {
		t.Fatalf("expected 2 InlineText items, got %d", len(items))
	}

	if items[1].Text[0].BreakClass != layout.BreakNone {
		t.Errorf("node2 cluster[0]: BreakClass = %v, want BreakNone (no trailing space on node1)", items[1].Text[0].BreakClass)
	}
}

// TestInlineItemsBuilder_CrossItem_NoBreakForPreNode verifies that the injection
// is suppressed when node2 has white-space:pre.  Pre nodes take a separate code
// path in collectText that bypasses the cross-item injection.
func TestInlineItemsBuilder_CrossItem_NoBreakForPreNode(t *testing.T) {
	node1 := newTextNode("foo ")
	node2 := newTextNodeWS("bar", layout.WhiteSpacePre)
	parent := &mockNode{
		style:      blockStyleW(40),
		firstChild: chainTextNodes(node1, node2),
	}

	items := textItemsOnly(buildItemsFromBlock(parent))
	if len(items) != 2 {
		t.Fatalf("expected 2 InlineText items, got %d", len(items))
	}

	// The pre node is shaped verbatim; prevWasBreakableSpace=false for the shaper
	// so 'b' carries BreakNone from the shaper, and the builder injects nothing.
	if items[1].Text[0].BreakClass != layout.BreakNone {
		t.Errorf("node2 (pre) cluster[0]: BreakClass = %v, want BreakNone (pre bypasses injection)", items[1].Text[0].BreakClass)
	}
}

// TestInlineItemsBuilder_CrossItem_ThreeNodes verifies that lastWasSpace is
// propagated correctly across three consecutive text nodes, each ending with a
// space, so that both node2[0] and node3[0] receive BreakSoft.
func TestInlineItemsBuilder_CrossItem_ThreeNodes(t *testing.T) {
	node1 := newTextNode("aa ")
	node2 := newTextNode("bb ")
	node3 := newTextNode("cc")
	parent := &mockNode{
		style:      blockStyleW(40),
		firstChild: chainTextNodes(node1, node2, node3),
	}

	items := textItemsOnly(buildItemsFromBlock(parent))
	if len(items) != 3 {
		t.Fatalf("expected 3 InlineText items, got %d", len(items))
	}

	if items[1].Text[0].BreakClass != layout.BreakSoft {
		t.Errorf("node2 cluster[0] ('b'): BreakClass = %v, want BreakSoft", items[1].Text[0].BreakClass)
	}
	if items[2].Text[0].BreakClass != layout.BreakSoft {
		t.Errorf("node3 cluster[0] ('c'): BreakClass = %v, want BreakSoft", items[2].Text[0].BreakClass)
	}
}

// TestInlineItemsBuilder_CrossItem_EmptyMiddleNode verifies that an empty text
// node (which Shape returns nil for, causing collectText to return early) does not
// corrupt lastWasSpace — the BreakSoft is still injected on the next non-empty node.
func TestInlineItemsBuilder_CrossItem_EmptyMiddleNode(t *testing.T) {
	node1 := newTextNode("foo ")
	empty := newTextNode("") // Shape("") returns nil → collectText exits early
	node3 := newTextNode("bar")
	parent := &mockNode{
		style:      blockStyleW(40),
		firstChild: chainTextNodes(node1, empty, node3),
	}

	items := textItemsOnly(buildItemsFromBlock(parent))
	// empty node produces no InlineText item.
	if len(items) != 2 {
		t.Fatalf("expected 2 InlineText items (empty node contributes none), got %d", len(items))
	}

	if items[1].Text[0].BreakClass != layout.BreakSoft {
		t.Errorf("node3 cluster[0] ('b'): BreakClass = %v, want BreakSoft (lastWasSpace survives empty middle node)", items[1].Text[0].BreakClass)
	}
}

// TestInlineItemsBuilder_CrossItem_LeadingSpaceOnSecondNode verifies that when
// node1 ends with a space and node2 starts with additional spaces, the leading
// spaces of node2 are collapsed (Advance=0) and the injection targets the first
// non-space cluster, not the collapsed spaces.
func TestInlineItemsBuilder_CrossItem_LeadingSpaceOnSecondNode(t *testing.T) {
	// node1: "foo " → node2: "  bar"
	// node2 leading spaces [0],[1] are collapsed; 'b' at [2] gets BreakSoft.
	node1 := newTextNode("foo ")
	node2 := newTextNode("  bar")
	parent := &mockNode{
		style:      blockStyleW(40),
		firstChild: chainTextNodes(node1, node2),
	}

	items := textItemsOnly(buildItemsFromBlock(parent))
	if len(items) != 2 {
		t.Fatalf("expected 2 InlineText items, got %d", len(items))
	}

	node2Clusters := items[1].Text
	// [0]=' ' [1]=' ' [2]='b' [3]='a' [4]='r'
	if node2Clusters[0].Advance != 0 {
		t.Errorf("node2 cluster[0] (1st space): Advance = %d, want 0 (collapsed)", node2Clusters[0].Advance)
	}
	if node2Clusters[1].Advance != 0 {
		t.Errorf("node2 cluster[1] (2nd space): Advance = %d, want 0 (collapsed)", node2Clusters[1].Advance)
	}
	// The 'b' at index 2 is the first non-space; it should be BreakSoft.
	if node2Clusters[2].BreakClass != layout.BreakSoft {
		t.Errorf("node2 cluster[2] ('b'): BreakClass = %v, want BreakSoft", node2Clusters[2].BreakClass)
	}
}

// TestInlineItemsBuilder_CrossItem_IntraNodeBreakUntouched verifies that
// BreakSoft classifications that were already assigned by the shaper within node2
// (e.g. the 'w' in "hello world") are preserved and not overwritten.
func TestInlineItemsBuilder_CrossItem_IntraNodeBreakUntouched(t *testing.T) {
	// node1: "x " → node2: "hello world"
	// node2[0] ('h') gets BreakSoft injected (cross-item).
	// node2[6] ('w') keeps BreakSoft from the shaper (intra-node).
	node1 := newTextNode("x ")
	node2 := newTextNode("hello world")
	parent := &mockNode{
		style:      blockStyleW(40),
		firstChild: chainTextNodes(node1, node2),
	}

	items := textItemsOnly(buildItemsFromBlock(parent))
	if len(items) != 2 {
		t.Fatalf("expected 2 InlineText items, got %d", len(items))
	}

	clusters := items[1].Text
	// Cross-item injection: 'h' at [0] must be BreakSoft.
	if clusters[0].BreakClass != layout.BreakSoft {
		t.Errorf("node2 cluster[0] ('h'): BreakClass = %v, want BreakSoft (cross-item)", clusters[0].BreakClass)
	}
	// Intra-node: 'w' at [6] must still be BreakSoft.
	if clusters[6].BreakClass != layout.BreakSoft {
		t.Errorf("node2 cluster[6] ('w'): BreakClass = %v, want BreakSoft (intra-node, must be preserved)", clusters[6].BreakClass)
	}
}

// TestInlineItemsBuilder_CrossItem_PreTrailingSpace verifies that a pre/pre-wrap node
// ending with a space sets lastWasSpace = true, which correctly collapses leading spaces
// in a subsequent normal/nowrap node and promotes its first non-space cluster to BreakSoft.
func TestInlineItemsBuilder_CrossItem_PreTrailingSpace(t *testing.T) {
	node1 := newTextNodeWS("foo ", layout.WhiteSpacePre)
	node2 := newTextNodeWS(" bar", layout.WhiteSpaceNormal)
	parent := &mockNode{
		style:      blockStyleW(40),
		firstChild: chainTextNodes(node1, node2),
	}

	items := textItemsOnly(buildItemsFromBlock(parent))
	if len(items) != 2 {
		t.Fatalf("expected 2 InlineText items, got %d", len(items))
	}

	// node1 (pre) trailing space is visible
	if items[0].Text[3].Advance != 1 {
		t.Errorf("node1 (pre) trailing space Advance = %d, want 1", items[0].Text[3].Advance)
	}

	// node2 (normal) leading space should be collapsed to Advance = 0
	if items[1].Text[0].Advance != 0 {
		t.Errorf("node2 (normal) leading space Advance = %d, want 0 (collapsed)", items[1].Text[0].Advance)
	}

	// node2 first non-space cluster ('b' at index 1) should be BreakSoft
	if items[1].Text[1].BreakClass != layout.BreakSoft {
		t.Errorf("node2 cluster[1] ('b') BreakClass = %v, want BreakSoft", items[1].Text[1].BreakClass)
	}
}

// TestIFC_CrossItemWrap_TwoNodes is the direct unit-level counterpart of the
// integration regression TestFlexWrapOn_PercentWidthWithTextItems.
//
//	node1: "AAAAAAAA " (9 cells, trailing space)
//	node2: "BBBBBBBB"  (8 cells)
//	width:  12
//
// "AAAAAAAA " fits (9≤12).  "AAAAAAAA BBBBBBBB" = 17 > 12 → wrap before node2.
// Expected: 2 line boxes; line0=9, line1=8.
func TestIFC_CrossItemWrap_TwoNodes(t *testing.T) {
	frag := runIFCLayout(t, 12,
		newTextNode("AAAAAAAA "),
		newTextNode("BBBBBBBB"),
	)

	if len(frag.Children) != 2 {
		t.Fatalf("expected 2 line boxes (wrap at cross-item boundary), got %d", len(frag.Children))
	}
	if frag.Children[0].Fragment.Size.Width != 9 {
		t.Errorf("line 0 width = %d, want 9", frag.Children[0].Fragment.Size.Width)
	}
	if frag.Children[1].Fragment.Size.Width != 8 {
		t.Errorf("line 1 width = %d, want 8", frag.Children[1].Fragment.Size.Width)
	}
}

// TestIFC_CrossItemWrap_NoWrapWhenFits verifies that when the combined text of
// two adjacent nodes fits within the container, no spurious wrap is introduced by
// the cross-item BreakSoft injection.
func TestIFC_CrossItemWrap_NoWrapWhenFits(t *testing.T) {
	// "hello " (6) + "world" (5) = 11 < 20 → 1 line.
	frag := runIFCLayout(t, 20,
		newTextNode("hello "),
		newTextNode("world"),
	)

	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 line box (text fits in width), got %d", len(frag.Children))
	}
	if frag.Children[0].Fragment.Size.Width != 11 {
		t.Errorf("line 0 width = %d, want 11", frag.Children[0].Fragment.Size.Width)
	}
}

// TestIFC_CrossItemWrap_ThreeNodes verifies chained wrapping across three nodes.
//
//	node1: "AAAA "   (5)  node2: "BBBBBB " (7)  node3: "CCCC" (4)  width: 10
//
//	line 0: "AAAA "   = 5  (5+7=12 > 10 → wrap before node2)
//	line 1: "BBBBBB " = 7  (7+4=11 > 10 → wrap before node3)
//	line 2: "CCCC"    = 4
func TestIFC_CrossItemWrap_ThreeNodes(t *testing.T) {
	frag := runIFCLayout(t, 10,
		newTextNode("AAAA "),
		newTextNode("BBBBBB "),
		newTextNode("CCCC"),
	)

	if len(frag.Children) != 3 {
		t.Fatalf("expected 3 line boxes, got %d", len(frag.Children))
	}
	wantWidths := []layout.Unit{5, 7, 4}
	for i, want := range wantWidths {
		got := frag.Children[i].Fragment.Size.Width
		if got != want {
			t.Errorf("line %d width = %d, want %d", i, got, want)
		}
	}
}

// TestIFC_CrossItemWrap_SuppressedLeadingSpaceOnWrappedLine verifies that when a
// wrap occurs at a cross-item boundary, the leading space that triggered the break
// is visually suppressed on the new line (CSS §white-space normal behaviour).
//
//	node1: "AAAAAAAAAA " (11) → width=10, takes "AAAAAAAAAA " (11 > 10 but only
//	  break point is after the space at index 10; "AAAAAAAAAA" + space is taken
//	  and the trailing space is present on line 0).
//	node2: "BB" (2)
//
// Line 1 width must be 2, not 3 (no leading space rendered).
func TestIFC_CrossItemWrap_SuppressedLeadingSpaceOnWrappedLine(t *testing.T) {
	frag := runIFCLayout(t, 10,
		newTextNode("AAAAAAAAAA "),
		newTextNode("BB"),
	)

	if len(frag.Children) < 2 {
		t.Fatalf("expected ≥2 line boxes, got %d", len(frag.Children))
	}
	// Line 1 must be width 2 — "BB" with no leading space.
	if frag.Children[1].Fragment.Size.Width != 2 {
		t.Errorf("line 1 width = %d, want 2 (leading space on wrapped line must be suppressed)", frag.Children[1].Fragment.Size.Width)
	}
}

// TestIFC_CrossItemWrap_NoWrapWithoutTrailingSpace verifies that no spurious wrap
// is inserted when the first node ends without a space. The combined text overflows
// but there is no break opportunity → one overflowing line (OverflowWrapNormal).
func TestIFC_CrossItemWrap_NoWrapWithoutTrailingSpace(t *testing.T) {
	// "AAAAAAAAAA" (10, no space) + "BBBB" (4) = 14 > 10; no break → 1 line.
	frag := runIFCLayout(t, 10,
		newTextNode("AAAAAAAAAA"),
		newTextNode("BBBB"),
	)

	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 line box (no break opportunity), got %d", len(frag.Children))
	}
	if frag.Children[0].Fragment.Size.Width != 14 {
		t.Errorf("line 0 width = %d, want 14 (both nodes on one overflowing line)", frag.Children[0].Fragment.Size.Width)
	}
}

func TestInlineLayout_Wrapping(t *testing.T) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display: layout.DisplayInline,
			},
		},
		data: "Hello World",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(8), // Force wrap between "Hello" and "World"
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(8, 10)).SetIsFixedInlineSize(true).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Should have two LineBox fragments
	if len(frag.Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(frag.Children))
	}

	if frag.Children[0].Fragment.Size.Width != 6 { // "Hello "
		t.Errorf("expected first line width 6, got %d", frag.Children[0].Fragment.Size.Width)
	}
	if frag.Children[1].Fragment.Size.Width != 5 { // "World"
		t.Errorf("expected second line width 5, got %d", frag.Children[1].Fragment.Size.Width)
	}
}

func TestInlineLayout_AtomicInline(t *testing.T) {
	atomic := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayInlineBlock,
			Width:   layout.Length(5),
			Height:  layout.Length(2),
		},
	}
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display: layout.DisplayInline,
			},
			nextSibling: atomic,
		},
		data: "Hey",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(20),
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Should have one LineBox fragment
	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}

	lineBoxFrag := frag.Children[0].Fragment
	// "Hey" (3) + Atomic (5) = 8
	if lineBoxFrag.Size.Width != 8 {
		t.Errorf("expected LineBox width 8, got %d", lineBoxFrag.Size.Width)
	}
	if lineBoxFrag.Size.Height != 2 { // Height of atomic inline
		t.Errorf("expected LineBox height 2, got %d", lineBoxFrag.Size.Height)
	}
}

func TestInlineBlockPercentageWidth(t *testing.T) {
	for _, tc := range []struct {
		name    string
		percent float32
		want    layout.Unit
	}{
		{"full", 100, 80},
		{"half", 50, 40},
	} {
		t.Run(tc.name, func(t *testing.T) {
			child := &mockNode{
				style: &layout.Style{
					Display: layout.DisplayInlineBlock,
					Width:   layout.Percent(tc.percent),
					Height:  layout.Length(1),
				},
			}
			parent := &mockNode{
				style:      blockStyleW(80),
				firstChild: child,
			}

			space := layout.
				NewConstraintSpaceBuilder(layout.Sz(120, 10)).
				ToConstraintSpace()
			frag := layout.
				GetAlgorithm(parent).
				Layout(testCellContext(), parent, space)

			if len(frag.Children) != 1 || len(frag.Children[0].Fragment.Children) != 1 {
				t.Fatal("expected one line containing the inline-block")
			}
			if got := frag.Children[0].Fragment.Children[0].Fragment.Size.Width; got != tc.want {
				t.Errorf("inline-block width = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestInlineLayout_InlineFlexAtomic(t *testing.T) {
	// A flex container as an atomic inline
	child := &mockNode{
		style: &layout.Style{
			Width:  layout.Length(5),
			Height: layout.Length(1),
		},
	}
	flex := &mockNode{
		style: &layout.Style{
			Display:       layout.DisplayInlineFlex,
			FlexDirection: layout.FlexRow,
			Width:         layout.Length(10),
			Height:        layout.Length(2),
		},
		firstChild: child,
	}
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display: layout.DisplayInline,
			},
			nextSibling: flex,
		},
		data: "Hey",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(20),
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Should have one LineBox fragment
	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}

	lineBoxFrag := frag.Children[0].Fragment
	// "Hey" (3) + Flex (10) = 13
	if lineBoxFrag.Size.Width != 13 {
		t.Errorf("expected LineBox width 13, got %d", lineBoxFrag.Size.Width)
	}
	if lineBoxFrag.Size.Height != 2 {
		t.Errorf("expected LineBox height 2, got %d", lineBoxFrag.Size.Height)
	}

	// Verify the flex container actually laid out its child.
	flexLink := lineBoxFrag.Children[1]
	if flexLink.Fragment.Size.Width != 10 {
		t.Errorf("expected flex container width 10, got %d", flexLink.Fragment.Size.Width)
	}
	if len(flexLink.Fragment.Children) != 1 {
		t.Fatalf("expected 1 child in flex container, got %d", len(flexLink.Fragment.Children))
	}
}

func TestInlineLayout_NoWrap(t *testing.T) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:    layout.DisplayInline,
				WhiteSpace: layout.WhiteSpaceNoWrap,
			},
		},
		data: "Hello World",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(8),
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(8, 10)).SetIsFixedInlineSize(true).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Should have one LineBox fragment (even though it overflows)
	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}

	if frag.Children[0].Fragment.Size.Width != 11 {
		t.Errorf("expected LineBox width 11, got %d", frag.Children[0].Fragment.Size.Width)
	}
}

func TestInlineLayout_Alignment(t *testing.T) {
	// 1. Horizontal Alignment (Center)
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{Display: layout.DisplayInline},
		},
		data: "Hello",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display:   layout.DisplayBlock,
			Width:     layout.Length(10),
			TextAlign: layout.TextAlignCenter,
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(10, 1)).SetIsFixedInlineSize(true).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	lineBox := frag.Children[0].Fragment
	textLink := lineBox.Children[0]
	// "Hello" is 5 cells. Container is 10. Center offset = (10-5)/2 = 2.
	if textLink.Offset.X != 2 {
		t.Errorf("expected horizontal offset 2 for centered text, got %d", textLink.Offset.X)
	}

	// 2. Vertical Alignment (Bottom)
	atomic := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayInlineBlock,
			Width:   layout.Length(2),
			Height:  layout.Length(3),
		},
	}
	textNode2 := &mockTextNode{
		mockNode: mockNode{
			style:       &layout.Style{Display: layout.DisplayInline},
			nextSibling: atomic,
		},
		data: "Hi",
	}

	parent2 := &mockNode{
		style: &layout.Style{
			Display:    layout.DisplayBlock,
			Width:      layout.Length(10),
			AlignItems: layout.AlignEnd, // Bottom align
		},
		firstChild: textNode2,
	}

	algo2 := layout.GetAlgorithm(parent2)
	frag2 := algo2.Layout(testCellContext(), parent2, space)

	lineBox2 := frag2.Children[0].Fragment
	if lineBox2.Size.Height != 3 {
		t.Errorf("expected line height 3, got %d", lineBox2.Size.Height)
	}

	textLink2 := lineBox2.Children[0]
	// Text height is 1. Line height is 3. Bottom align offset = 3-1 = 2.
	if textLink2.Offset.Y != 2 {
		t.Errorf("expected vertical offset 2 for bottom-aligned text, got %d", textLink2.Offset.Y)
	}
}

func TestInlineLayout_SpaceCollapsing(t *testing.T) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{Display: layout.DisplayInline},
		},
		data: "   Leading spaces",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(20),
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 1)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	lineBox := frag.Children[0].Fragment
	textFrag := lineBox.Children[0].Fragment

	// Leading spaces should be visually collapsed (Advance=0) but their
	// bytes must remain in the fragment for cursor byte-offset tracking.
	for i, c := range textFrag.Text {
		if len(c.Bytes) == 1 && c.Bytes[0] == ' ' {
			if c.Advance != 0 {
				t.Errorf("leading space cluster %d: Advance=%d, want 0 (collapsed)", i, c.Advance)
			}
		} else {
			// First non-space cluster must be 'L'.
			if string(c.Bytes) != "L" {
				t.Errorf("first non-space cluster: got %q, want \"L\"", string(c.Bytes))
			}
			break
		}
	}
}

// BenchmarkSingleRunLine measures uncached layout of a single text item.
func BenchmarkSingleRunLine(b *testing.B) {
	ctx := &layout.Context{Shaper: &retainingShaper{}}
	block := shapedBlock(newTextNode("title"))
	space := fixedWidth(20)
	algo := layout.GetAlgorithm(block)
	b.ReportAllocs()
	for b.Loop() {
		block.cachedFragment = nil
		algo.Layout(ctx, block, space)
	}
}

func BenchmarkInlineLayout(b *testing.B) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{Display: layout.DisplayInline},
		},
		data: "Lorem ipsum dolor sit amet, consectetur adipiscing elit. Sed do eiusmod tempor incididunt ut labore et dolore magna aliqua.",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(50),
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(50, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)

	ctx := testCellContext()
	for b.Loop() {
		algo.Layout(ctx, parent, space)
	}
}

func BenchmarkInlineLayout_Wrapping(b *testing.B) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{Display: layout.DisplayInline},
		},
		data: "Lorem ipsum dolor sit amet, consectetur adipiscing elit. Sed do eiusmod tempor incididunt ut labore et dolore magna aliqua.",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(20), // Force wrapping
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).SetIsFixedInlineSize(true).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)

	ctx := testCellContext()
	for b.Loop() {
		algo.Layout(ctx, parent, space)
	}
}

func BenchmarkInlineLayout_Atomic(b *testing.B) {
	atomic := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayInlineBlock,
			Width:   layout.Length(5),
			Height:  layout.Length(2),
		},
	}
	textNode := &mockTextNode{
		mockNode: mockNode{
			style:       &layout.Style{Display: layout.DisplayInline},
			nextSibling: atomic,
		},
		data: "Hey",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(20),
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)

	ctx := testCellContext()
	for b.Loop() {
		algo.Layout(ctx, parent, space)
	}
}

func BenchmarkInlineLayout_SpaceCollapsing(b *testing.B) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{Display: layout.DisplayInline},
		},
		data: "   Leading spaces",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(20),
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 1)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)

	ctx := testCellContext()
	for b.Loop() {
		algo.Layout(ctx, parent, space)
	}
}

func BenchmarkInlineLayout_Alignment(b *testing.B) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{Display: layout.DisplayInline},
		},
		data: "Hello",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display:   layout.DisplayBlock,
			Width:     layout.Length(10),
			TextAlign: layout.TextAlignCenter,
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(10, 1)).SetIsFixedInlineSize(true).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)

	ctx := testCellContext()
	for b.Loop() {
		algo.Layout(ctx, parent, space)
	}
}

func BenchmarkInlineLayoutComplex(b *testing.B) {
	// Simulate a more complex scenario with multiple inline elements and wrapping
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{Display: layout.DisplayInline},
		},
		data: "Lorem ipsum dolor sit amet, consectetur adipiscing elit. Sed do eiusmod tempor incididunt ut labore et dolore magna aliqua.",
	}

	atomic1 := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayInlineBlock,
			Width:   layout.Length(5),
			Height:  layout.Length(2),
		},
	}
	atomic2 := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayInlineBlock,
			Width:   layout.Length(3),
			Height:  layout.Length(1),
		},
	}

	textNode.nextSibling = atomic1
	atomic1.nextSibling = atomic2

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(20), // Force wrapping
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).SetIsFixedInlineSize(true).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)

	ctx := testCellContext()
	for b.Loop() {
		algo.Layout(ctx, parent, space)
	}
}

func BenchmarkInlineLayout_Caching(b *testing.B) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{Display: layout.DisplayInline},
		},
		data: "Lorem ipsum dolor sit amet, consectetur adipiscing elit. Sed do eiusmod tempor incididunt ut labore et dolore magna aliqua.",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(20),
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).SetIsFixedInlineSize(true).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)

	ctx := testCellContext()
	for b.Loop() {
		algo.Layout(ctx, parent, space)
	}
}

func BenchmarkInlineBlockLayout(b *testing.B) {
	atomic := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayInlineBlock,
			Width:   layout.Length(5),
			Height:  layout.Length(2),
		},
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(20),
		},
		firstChild: atomic,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)

	ctx := testCellContext()
	for b.Loop() {
		algo.Layout(ctx, parent, space)
	}
}

func BenchmarkMixedInlineBlockLayout(b *testing.B) {
	atomic := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayInlineBlock,
			Width:   layout.Length(5),
			Height:  layout.Length(2),
		},
	}
	textNode := &mockTextNode{
		mockNode: mockNode{
			style:       &layout.Style{Display: layout.DisplayInline},
			nextSibling: atomic,
		},
		data: "Hey",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(20),
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)

	ctx := testCellContext()
	for b.Loop() {
		algo.Layout(ctx, parent, space)
	}
}

func BenchmarkInlineLayout_DeeplyNested(b *testing.B) {
	// Create a deeply nested structure of inline elements
	depth := 10
	var current *mockNode
	for range depth {
		node := &mockNode{
			style: &layout.Style{Display: layout.DisplayInline},
		}
		if current != nil {
			current.firstChild = node
		}
		current = node
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(20),
		},
		firstChild: current, // Top-level inline node
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)

	ctx := testCellContext()
	for b.Loop() {
		algo.Layout(ctx, parent, space)
	}
}

func BenchmarkInlineLayout_LargeText(b *testing.B) {
	// Simulate a large text node to test performance of inline layout with many clusters
	var largeText strings.Builder
	for range 1000 {
		largeText.WriteString("Lorem ipsum ")
	}

	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{Display: layout.DisplayInline},
		},
		data: largeText.String(),
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(50),
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(50, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)

	ctx := testCellContext()
	for b.Loop() {
		algo.Layout(ctx, parent, space)
	}
}
func TestInlineLayout_VerticalAlignment(t *testing.T) {
	// Container (Block) with AlignItems: Stretch (default)
	// Contains: Text (height 1) and InlineFlex (height 3)
	// Surrounding text should ideally be centered relative to the tall InlineFlex item if the line height is 3.

	itemStyle := layout.DefaultStyle()
	itemStyle.Display = layout.DisplayInlineFlex
	itemStyle.Width = layout.Length(10)
	itemStyle.Height = layout.Length(3)

	inlineFlex := &mockNode{style: &itemStyle}

	textStyle := layout.DefaultStyle()
	textStyle.Display = layout.DisplayInline
	textNode1 := &mockTextNode{
		mockNode: mockNode{style: &textStyle},
		data:     "Before",
	}
	textNode1.nextSibling = inlineFlex

	textNode2 := &mockTextNode{
		mockNode: mockNode{style: &textStyle},
		data:     "After",
	}
	inlineFlex.nextSibling = textNode2

	parentStyle := layout.DefaultStyle()
	parentStyle.Display = layout.DisplayBlock
	parentStyle.AlignItems = layout.AlignStretch
	parentStyle.Width = layout.Length(100)

	parent := &mockNode{
		style:      &parentStyle,
		firstChild: textNode1,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Line height should be 3
	if len(frag.Children) == 0 {
		t.Fatalf("expected at least one line child")
	}
	lineFrag := frag.Children[0].Fragment
	if lineFrag.Size.Height != 3 {
		t.Errorf("expected line height 3, got %d", lineFrag.Size.Height)
	}

	// In lineFrag.Children:
	// 0: "Before" (text)
	// 1: inlineFlex (atomic)
	// 2: "After" (text)

	if len(lineFrag.Children) != 3 {
		t.Fatalf("expected 3 items on line, got %d", len(lineFrag.Children))
	}

	// Check "Before" text vertical offset.
	// If it's AlignStart (defaulting from Stretch), offset.Y will be 0.
	// If we want it centered, it should be (3 - 1) / 2 = 1.
	beforeTextOffset := lineFrag.Children[0].Offset.Y
	if beforeTextOffset != 1 {
		t.Errorf("expected 'Before' text Y offset 1 (centered), got %d", beforeTextOffset)
	}
}

func BenchmarkComplexInlineLayout_100k(b *testing.B) {
	const count = 100000

	styles := []*layout.Style{
		{Display: layout.DisplayInline},
		{Display: layout.DisplayInline},
		{Display: layout.DisplayInline},
		{Display: layout.DisplayInlineBlock, Width: layout.Length(2), Height: layout.Length(1)},
	}

	var firstChild layout.Node
	var prev *mockNode

	for i := range count {
		s := styles[i%len(styles)]
		var curr *mockNode
		if s.Display == layout.DisplayInline {
			mtn := &mockTextNode{
				mockNode: mockNode{style: s},
			}
			curr = &mtn.mockNode
		} else {
			curr = &mockNode{style: s}
		}

		if firstChild == nil {
			firstChild = curr
		} else {
			prev.nextSibling = curr
		}
		prev = curr
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(100),
		},
		firstChild: firstChild,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100000)).ToConstraintSpace()

	ctx := testCellContext()
	for b.Loop() {
		// Clear cache to force full layout pass
		parent.cachedFragment = nil
		algo := layout.GetAlgorithm(parent)
		algo.Layout(ctx, parent, space)
	}
}

func BenchmarkComplexInlineLayout_Nested_100k(b *testing.B) {
	const count = 100000

	// Each iteration adds 5 nodes (1 outer, 1 inner, 3 text)
	const nodesPerIter = 5
	const iterations = count / nodesPerIter

	styles := []*layout.Style{
		{Display: layout.DisplayInline},
		{Display: layout.DisplayInline},
		{Display: layout.DisplayInline},
	}

	var firstChild layout.Node
	var prev *mockNode

	for range iterations {
		// Outer span
		outer := &mockNode{style: styles[0]}

		// Child 1: text
		t1 := &mockTextNode{
			mockNode: mockNode{style: styles[1]},
		}
		outer.firstChild = &t1.mockNode

		// Child 2: inner span
		inner := &mockNode{style: styles[2]}
		t1.nextSibling = inner

		// Child 3: inner text
		t2 := &mockTextNode{
			mockNode: mockNode{style: styles[0]},
		}
		inner.firstChild = &t2.mockNode

		// Child 4: outer trailing text
		t3 := &mockTextNode{
			mockNode: mockNode{style: styles[1]},
		}
		inner.nextSibling = &t3.mockNode

		if firstChild == nil {
			firstChild = outer
		} else {
			prev.nextSibling = outer
		}
		prev = outer
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(100),
		},
		firstChild: firstChild,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100000)).ToConstraintSpace()

	ctx := testCellContext()
	for b.Loop() {
		parent.cachedFragment = nil
		algo := layout.GetAlgorithm(parent)
		algo.Layout(ctx, parent, space)
	}
}

func BenchmarkComplexInlineLayout_DistinctStyles_100k(b *testing.B) {
	const count = 100000

	var firstChild layout.Node
	var prev *mockNode

	for i := range count {
		// Create a distinct style for every node
		s := &layout.Style{
			Display: layout.DisplayInline, Order: i,
		}

		mtn := &mockTextNode{
			mockNode: mockNode{style: s},
		}
		curr := &mtn.mockNode

		if firstChild == nil {
			firstChild = curr
		} else {
			prev.nextSibling = curr
		}
		prev = curr
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(100),
		},
		firstChild: firstChild,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100000)).ToConstraintSpace()

	ctx := testCellContext()
	for b.Loop() {
		parent.cachedFragment = nil
		algo := layout.GetAlgorithm(parent)
		algo.Layout(ctx, parent, space)
	}
}

func TestInlineLayout_MandatoryBreak(t *testing.T) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:    layout.DisplayInline,
				WhiteSpace: layout.WhiteSpacePreWrap,
			},
		},
		data: "line1\nline2",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(20),
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Should have exactly two LineBox fragments
	if len(frag.Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(frag.Children))
	}

	if frag.Children[0].Fragment.Size.Width != 5 { // "line1" (plus newline consumed but 0 width)
		t.Errorf("expected first line width 5, got %d", frag.Children[0].Fragment.Size.Width)
	}
	if frag.Children[1].Fragment.Size.Width != 5 { // "line2"
		t.Errorf("expected second line width 5, got %d", frag.Children[1].Fragment.Size.Width)
	}
}

func TestInlineLayout_TrailingNewline(t *testing.T) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:    layout.DisplayInline,
				WhiteSpace: layout.WhiteSpacePreWrap,
			},
		},
		data: "line1\n",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(20),
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Should have exactly two LineBox fragments (one for "line1\n", one empty for after \n)
	if len(frag.Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(frag.Children))
	}

	if frag.Children[0].Fragment.Size.Width != 5 {
		t.Errorf("expected first line width 5, got %d", frag.Children[0].Fragment.Size.Width)
	}
	if frag.Children[1].Fragment.Size.Width != 0 {
		t.Errorf("expected second line width 0, got %d", frag.Children[1].Fragment.Size.Width)
	}
}

func TestInlineLayout_EmergencyBreak(t *testing.T) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:      layout.DisplayInline,
				WhiteSpace:   layout.WhiteSpacePreWrap,
				OverflowWrap: layout.OverflowWrapBreakWord, // MUST enable for emergency break
			},
		},
		data: "123456789012345",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayBlock,
			Width:   layout.Length(10),
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(10, 10)).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Should have two LineBox fragments
	// Line 0: "1234567890" (10 chars)
	// Line 1: "12345" (5 chars)
	if len(frag.Children) != 2 {
		t.Fatalf("expected 2 children, got %d", len(frag.Children))
	}

	if frag.Children[0].Fragment.Size.Width != 10 {
		t.Errorf("expected first line width 10, got %d", frag.Children[0].Fragment.Size.Width)
	}
	if frag.Children[1].Fragment.Size.Width != 5 {
		t.Errorf("expected second line width 5, got %d", frag.Children[1].Fragment.Size.Width)
	}
}

func TestInlineLayout_TextAlignCenterTwoLines(t *testing.T) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{Display: layout.DisplayInline},
		},
		data: "Hello World", // total 11 chars. If width is 8, wraps to:
		// Line 1: "Hello" (width 5)
		// Line 2: "World" (width 5)
	}

	parent := &mockNode{
		style: &layout.Style{
			Display:   layout.DisplayBlock,
			Width:     layout.Length(8),
			TextAlign: layout.TextAlignCenter,
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(8, 10)).SetIsFixedInlineSize(true).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// We expect 2 lines (LineBoxes).
	if len(frag.Children) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(frag.Children))
	}

	// Line 1 (Hello): Center offset = (8-5)/2 = 1.
	lineBox1 := frag.Children[0].Fragment
	if len(lineBox1.Children) != 1 {
		t.Fatalf("line 1: expected 1 child, got %d", len(lineBox1.Children))
	}
	textLink1 := lineBox1.Children[0]
	if textLink1.Offset.X != 1 {
		t.Errorf("line 1: expected offset.X 1, got %d", textLink1.Offset.X)
	}

	// Line 2 (World): Center offset = (8-5)/2 = 1.
	lineBox2 := frag.Children[1].Fragment
	if len(lineBox2.Children) != 1 {
		t.Fatalf("line 2: expected 1 child, got %d", len(lineBox2.Children))
	}
	textLink2 := lineBox2.Children[0]
	if textLink2.Offset.X != 1 {
		t.Errorf("line 2: expected offset.X 1, got %d", textLink2.Offset.X)
	}
}

func TestInlineLayout_TextOverflowEllipsis(t *testing.T) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:    layout.DisplayInline,
				WhiteSpace: layout.WhiteSpaceNoWrap,
			},
		},
		data: "Hello World",
	}

	parent := &mockNode{
		style: &layout.Style{
			Display:      layout.DisplayBlock,
			Width:        layout.Length(8),
			TextOverflow: layout.TextOverflowEllipsis,
		},
		firstChild: textNode,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(8, 10)).SetIsFixedInlineSize(true).ToConstraintSpace()
	algo := layout.GetAlgorithm(parent)
	frag := algo.Layout(testCellContext(), parent, space)

	// Should have one LineBox fragment (since wrapping is disabled)
	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(frag.Children))
	}

	lineBox := frag.Children[0].Fragment
	// The width should be exactly 8 (container width) because it has been truncated and ellipsis was appended
	if lineBox.Size.Width != 8 {
		t.Errorf("expected LineBox width 8, got %d", lineBox.Size.Width)
	}

	// The text items on the line box should end with the ellipsis cluster
	if len(lineBox.Children) != 2 {
		t.Fatalf("expected 2 children (truncated text + ellipsis), got %d", len(lineBox.Children))
	}

	ellipsisFrag := lineBox.Children[1].Fragment
	if len(ellipsisFrag.Text) != 1 || string(ellipsisFrag.Text[0].Bytes) != "…" {
		t.Errorf("expected last child to be ellipsis, got %v", ellipsisFrag.Text)
	}

	// The first child should be the truncated text "Hello W" (length 7 cells)
	textFrag := lineBox.Children[0].Fragment
	var textStr string
	for _, c := range textFrag.Text {
		textStr += string(c.Bytes)
	}
	if textStr != "Hello W" {
		t.Errorf("expected truncated text 'Hello W', got %q", textStr)
	}
}

func TestInlineLayout_ComputeInlineMinMaxSizes_OverflowWrapAnywhere(t *testing.T) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:      layout.DisplayInline,
				WhiteSpace:   layout.WhiteSpaceNormal,
				OverflowWrap: layout.OverflowWrapAnywhere,
			},
		},
		data: "abcdefghijklmnopqrstuvwxyz",
	}

	builder := layout.AcquireInlineItemsBuilder(testCellShaper{}, textNode)
	defer layout.ReleaseInlineItemsBuilder(builder)

	minMax := layout.ComputeInlineMinMaxSizes(nil, builder.Build(textNode))
	if minMax.Min != 1 {
		t.Errorf("expected Min intrinsic size to be 1 under OverflowWrapAnywhere, got %d", minMax.Min)
	}
	if minMax.Max != 26 {
		t.Errorf("expected Max intrinsic size to be 26, got %d", minMax.Max)
	}
}

func TestInlineLayout_ComputeInlineMinMaxSizes_OverflowWrapBreakWord(t *testing.T) {
	textNode := &mockTextNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:      layout.DisplayInline,
				WhiteSpace:   layout.WhiteSpaceNormal,
				OverflowWrap: layout.OverflowWrapBreakWord,
			},
		},
		data: "abcdefghijklmnopqrstuvwxyz",
	}

	builder := layout.AcquireInlineItemsBuilder(testCellShaper{}, textNode)
	defer layout.ReleaseInlineItemsBuilder(builder)

	minMax := layout.ComputeInlineMinMaxSizes(nil, builder.Build(textNode))
	if minMax.Min != 26 {
		t.Errorf("expected Min intrinsic size to be 26 under OverflowWrapBreakWord, got %d", minMax.Min)
	}
	if minMax.Max != 26 {
		t.Errorf("expected Max intrinsic size to be 26, got %d", minMax.Max)
	}
}

type mockBrNode struct {
	mockNode
}

func (m *mockBrNode) LogicalNode() dom.Node { return m }
func (m *mockBrNode) IsBr() bool            { return true }

type fixedMetricShaper struct {
	ascent, descent, lineHeight layout.Unit
}

func (s fixedMetricShaper) ShapeRun(source string, _ layout.Node) layout.ShapedRun {
	var clusters []layout.ShapedCluster
	for _, r := range source {
		clusters = append(clusters, layout.ShapedCluster{
			Bytes:   []byte(string(r)),
			Advance: 8 * pixel,
		})
	}
	return layout.ShapedRun{
		Clusters:   clusters,
		Ascent:     s.ascent,
		Descent:    s.descent,
		LineHeight: s.lineHeight,
	}
}

func TestInlineLayout_BrDoesNotInflateLineHeight(t *testing.T) {
	const defaultLH = 20 * pixel
	metrics := layout.LayoutMetrics{
		DefaultLineHeight: defaultLH,
		ListMarkerGap:     4 * pixel,
		CaretWidth:        1 * pixel,
	}

	cases := []struct {
		name            string
		ascent, descent layout.Unit
		textLineHeight  layout.Unit
		wantFirstLineH  layout.Unit
		wantEmptyLineH  layout.Unit
	}{
		{
			name:           "default 20px line height with ascent < height",
			ascent:         15 * pixel,
			descent:        5 * pixel,
			textLineHeight: 20 * pixel,
			wantFirstLineH: 20 * pixel,
			wantEmptyLineH: defaultLH,
		},
		{
			name:           "explicit 22px line height with extra leading",
			ascent:         15 * pixel,
			descent:        4 * pixel,
			textLineHeight: 22 * pixel,
			wantFirstLineH: 22 * pixel,
			wantEmptyLineH: defaultLH,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Models "a\n\nb": line 0 ("a" + <br>), line 1 (empty <br>), line 2 ("b").
			t1 := newTextNode("a")
			br1 := &mockBrNode{mockNode: mockNode{style: inlineTextStyle()}}
			br2 := &mockBrNode{mockNode: mockNode{style: inlineTextStyle()}}
			t2 := newTextNode("b")

			t1.nextSibling = br1
			br1.nextSibling = br2
			br2.nextSibling = t2

			parent := &mockNode{
				style: &layout.Style{
					Display: layout.DisplayBlock,
					Width:   layout.Length(200 * pixel),
				},
				firstChild: t1,
			}

			ctx := &layout.Context{
				Metrics: &metrics,
				Shaper: fixedMetricShaper{
					ascent:     tc.ascent,
					descent:    tc.descent,
					lineHeight: tc.textLineHeight,
				},
			}
			space := layout.NewConstraintSpaceBuilder(layout.Sz(200*pixel, 1000*pixel)).
				SetIsFixedInlineSize(true).
				ToConstraintSpace()
			frag := layout.GetAlgorithm(parent).Layout(ctx, parent, space)

			if len(frag.Children) != 3 {
				t.Fatalf("got %d lines, want 3", len(frag.Children))
			}

			line0 := frag.Children[0].Fragment
			if line0.Size.Height != tc.wantFirstLineH {
				t.Errorf("line 0 height = %d, want %d", line0.Size.Height, tc.wantFirstLineH)
			}
			if len(line0.Children) != 2 {
				t.Fatalf("line 0 children = %d, want 2 (text + br)", len(line0.Children))
			}
			if gotY := line0.Children[1].Offset.Y; gotY != 0 {
				t.Errorf("line 0 br offset.Y = %d, want 0", gotY)
			}

			line1 := frag.Children[1].Fragment
			if line1.Size.Height != tc.wantEmptyLineH {
				t.Errorf("empty <br> line 1 height = %d, want %d", line1.Size.Height, tc.wantEmptyLineH)
			}
			if frag.Children[1].Offset.Y != tc.wantFirstLineH {
				t.Errorf("line 1 offset.Y = %d, want %d", frag.Children[1].Offset.Y, tc.wantFirstLineH)
			}

			line2 := frag.Children[2].Fragment
			if line2.Size.Height != tc.wantFirstLineH {
				t.Errorf("line 2 height = %d, want %d", line2.Size.Height, tc.wantFirstLineH)
			}
			if frag.Children[2].Offset.Y != tc.wantFirstLineH+tc.wantEmptyLineH {
				t.Errorf("line 2 offset.Y = %d, want %d", frag.Children[2].Offset.Y, tc.wantFirstLineH+tc.wantEmptyLineH)
			}
		})
	}
}
