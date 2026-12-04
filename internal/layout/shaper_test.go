package layout_test

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/layout"
)

const (
	pixel          layout.Unit = 64
	narrowAdvance              = 4 * pixel
	wideAdvance                = 14 * pixel
	spaceAdvance               = 5 * pixel
	bulletAdvance              = 8 * pixel
	bodyAscent                 = 9 * pixel
	bodyDescent                = 3 * pixel
	headingAscent              = 19 * pixel
	headingDescent             = 5 * pixel
)

type proportionalShaper struct{}

var _ layout.TextShaper = proportionalShaper{}

func (proportionalShaper) ShapeRun(source string, node layout.Node) layout.ShapedRun {
	run := layout.ShapedRun{Ascent: bodyAscent, Descent: bodyDescent}
	if text, ok := node.(*mockTextNode); ok && text.heading {
		run.Ascent, run.Descent = headingAscent, headingDescent
	}
	run.LineHeight = run.Ascent + run.Descent
	afterSpace := false
	for _, glyph := range source {
		cluster := layout.ShapedCluster{Bytes: []byte(string(glyph)), Advance: narrowAdvance}
		switch glyph {
		case 'W':
			cluster.Advance = wideAdvance
		case ' ':
			cluster.Advance = spaceAdvance
		case '•':
			cluster.Advance = bulletAdvance
		}
		if afterSpace {
			cluster.BreakClass = layout.BreakSoft
		}
		afterSpace = glyph == ' '
		run.Clusters = append(run.Clusters, cluster)
	}
	return run
}

func shapedBlock(children ...*mockTextNode) *mockNode {
	return &mockNode{style: &layout.Style{Display: layout.DisplayBlock}, firstChild: chainTextNodes(children...)}
}

func fixedWidth(width layout.Unit) layout.ConstraintSpace {
	return layout.NewConstraintSpaceBuilder(layout.Sz(width, layout.InfiniteBlockSize)).SetIsFixedInlineSize(true).ToConstraintSpace()
}

func TestProportionalWrappingAndMeasurement(t *testing.T) {
	const firstWordAndSpace = 2*narrowAdvance + spaceAdvance
	const fullWidth = firstWordAndSpace + wideAdvance
	for _, tc := range []struct {
		name  string
		width layout.Unit
		lines []layout.Unit
	}{
		{"exact fit", fullWidth, []layout.Unit{fullWidth}},
		{"one quantum short wraps at the space", fullWidth - 1, []layout.Unit{firstWordAndSpace, wideAdvance}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := &layout.Context{Shaper: proportionalShaper{}}
			block := shapedBlock(newTextNode("ii W"))
			algo := layout.GetAlgorithm(block)
			wantSizes := layout.MinMaxSizes{Min: wideAdvance, Max: fullWidth}
			if got := algo.ComputeMinMaxSizes(ctx, block); got != wantSizes {
				t.Errorf("intrinsic widths = %+v, want %+v", got, wantSizes)
			}
			lines := algo.Layout(ctx, block, fixedWidth(tc.width)).Children
			if len(lines) != len(tc.lines) {
				t.Fatalf("got %d lines, want %d", len(lines), len(tc.lines))
			}
			for i, want := range tc.lines {
				if got := lines[i].Fragment.Size.Width; got != want {
					t.Errorf("line %d width = %d, want %d", i, got, want)
				}
			}
		})
	}
}

func TestMixedFontAlignment(t *testing.T) {
	const height = headingAscent + headingDescent
	const bodyHeight = bodyAscent + bodyDescent
	for _, tc := range []struct {
		name      string
		alignment layout.Align
		bodyY     layout.Unit
	}{
		{"shared baseline", layout.AlignStart, headingAscent - bodyAscent},
		{"center", layout.AlignCenter, (height - bodyHeight) / 2},
		{"bottom", layout.AlignEnd, height - bodyHeight},
	} {
		t.Run(tc.name, func(t *testing.T) {
			heading := newTextNode("W")
			heading.heading = true
			block := shapedBlock(heading, newTextNode("i"))
			block.style.AlignItems = tc.alignment
			ctx := &layout.Context{Shaper: proportionalShaper{}}
			lines := layout.GetAlgorithm(block).Layout(ctx, block, fixedWidth(wideAdvance+narrowAdvance)).Children
			if len(lines) != 1 {
				t.Fatalf("got %d lines, want one", len(lines))
			}
			line := lines[0].Fragment
			if line.Size.Height != height {
				t.Errorf("line height = %d, want %d", line.Size.Height, height)
			}
			if len(line.Children) != 2 {
				t.Fatalf("got %d runs, want two", len(line.Children))
			}
			if got := line.Children[1].Offset.Y; got != tc.bodyY {
				t.Errorf("body offset = %d, want %d", got, tc.bodyY)
			}
		})
	}
}

func TestProportionalMarkerUsesConfiguredGap(t *testing.T) {
	metrics := testCellMetrics()
	metrics.ListMarkerGap = 2 * pixel
	ctx := &layout.Context{Metrics: &metrics, Shaper: proportionalShaper{}}
	item := scaleBox(layout.DisplayListItem)
	item.style.ListStyleType = layout.ListStyleDisc
	algo := layout.GetAlgorithm(item)
	want := bulletAdvance + metrics.ListMarkerGap
	if got := algo.ComputeMinMaxSizes(ctx, item); got != (layout.MinMaxSizes{Min: want, Max: want}) {
		t.Errorf("marker intrinsic widths = %+v, want %d", got, want)
	}
	children := algo.Layout(ctx, item, fixedWidth(want)).Children
	if len(children) != 1 {
		t.Fatalf("got %d fragments, want one marker", len(children))
	}
	if got := children[0].Fragment.Size.Width; got != want {
		t.Errorf("marker width = %d, want %d", got, want)
	}
}

func TestChangingShaperInvalidatesCachedGeometry(t *testing.T) {
	block := shapedBlock(newTextNode("W"))
	algo := layout.GetAlgorithm(block)
	ctx := &layout.Context{}
	space := fixedWidth(wideAdvance)
	for _, tc := range []struct {
		name    string
		shaper  layout.TextShaper
		advance layout.Unit
	}{
		{"default cell font", testCellShaper{}, 1},
		{"proportional font", proportionalShaper{}, wideAdvance},
		{"back to cell font", testCellShaper{}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx.Shaper = tc.shaper
			if got := algo.ComputeMinMaxSizes(ctx, block).Max; got != tc.advance {
				t.Errorf("max-content width = %d, want %d", got, tc.advance)
			}
			lines := algo.Layout(ctx, block, space).Children
			if len(lines) != 1 {
				t.Fatalf("got %d lines, want one", len(lines))
			}
			if got := lines[0].Fragment.Size.Width; got != tc.advance {
				t.Errorf("line width = %d, want %d", got, tc.advance)
			}
		})
	}
}

type testCellShaper struct{}

func (testCellShaper) ShapeRun(source string, _ layout.Node) layout.ShapedRun {
	run := layout.ShapedRun{Ascent: 1, LineHeight: 1}
	afterSpace := false
	for _, r := range source {
		c := layout.ShapedCluster{Bytes: []byte(string(r)), Advance: 1}
		switch {
		case r == '\n':
			c.BreakClass = layout.BreakMandatory
			c.Advance = 0
		case afterSpace && r != ' ':
			c.BreakClass = layout.BreakSoft
		}
		afterSpace = r == ' '
		run.Clusters = append(run.Clusters, c)
	}
	return run
}

var _ layout.TextShaper = testCellShaper{}

type retainingShaper struct {
	testCellShaper
	calls int
}

var _ layout.TextShaper = (*retainingShaper)(nil)
var _ layout.FragmentTextShaper = (*retainingShaper)(nil)

func (s *retainingShaper) ShapeRun(source string, node layout.Node) layout.ShapedRun {
	run := s.testCellShaper.ShapeRun(source, node)
	run.TextShape = "run:" + source
	return run
}

func (s *retainingShaper) ShapeFragment(clusters []layout.ShapedCluster, node layout.Node) any {
	s.calls++
	return struct {
		first *layout.ShapedCluster
		node  layout.Node
	}{&clusters[0], node}
}

func TestRetainedTextShapes(t *testing.T) {
	for _, tc := range []struct {
		name, source string
		width        layout.Unit
		ellipsis     bool
		want         []string
		fallback     bool
	}{
		{"unchanged", "a b", 3, false, []string{"a b"}, false},
		{"wrapped", "a b", 2, false, []string{"a ", "b"}, true},
		{"collapsed", "a  b", 5, false, []string{"a  b"}, true},
		{"ellipsis", "abcd", 3, true, []string{"ab", "…"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := &retainingShaper{}
			ctx := &layout.Context{Shaper: s}
			n := newTextNode(tc.source)
			block := shapedBlock(n)
			if tc.ellipsis {
				block.style.TextOverflow = layout.TextOverflowEllipsis
			}
			root := layout.GetAlgorithm(block).Layout(ctx, block, fixedWidth(tc.width))
			i := 0
			for _, line := range root.Children {
				for _, link := range line.Fragment.Children {
					f := link.Fragment
					var source string
					for _, c := range f.Text {
						source += string(c.Bytes)
					}
					if i >= len(tc.want) || source != tc.want[i] {
						t.Fatalf("unexpected fragment %d: %q", i, source)
					}
					if tc.fallback {
						shape, ok := f.TextShape.(struct {
							first *layout.ShapedCluster
							node  layout.Node
						})
						if !ok || shape.first != &f.Text[0] || shape.node != n {
							t.Fatalf("incorrect fallback shape for %q: %v", source, f.TextShape)
						}
					} else if f.TextShape != "run:"+source || s.calls != 0 {
						t.Fatalf("whole run not reused: %v", f.TextShape)
					}
					i++
				}
			}
			if i != len(tc.want) {
				t.Fatalf("got %d fragments, want %d", i, len(tc.want))
			}
		})
	}
	s := &retainingShaper{}
	item := scaleBox(layout.DisplayListItem)
	item.style.ListStyleType = layout.ListStyleDisc
	children := layout.GetAlgorithm(item).Layout(&layout.Context{Shaper: s}, item, fixedWidth(10)).Children
	if len(children) != 1 || children[0].Fragment.TextShape != "run:• " || s.calls != 0 {
		t.Fatal("marker did not reuse whole shape")
	}
}

func TestFragmentShapeStyleOwnerAndSyntheticBreak(t *testing.T) {
	s := &retainingShaper{}
	ctx := &layout.Context{Shaper: s}
	text := newTextNode("x")
	parent := shapedBlock(text)
	items := []layout.InlineItem{
		{Type: layout.InlineText, Text: s.ShapeRun("x", text).Clusters, Node: text, ParentNode: parent},
		{Type: layout.InlineBr, Node: parent},
	}
	breaker := layout.AcquireLineBreaker(items, 3, layout.TextAlignLeft, layout.AlignStart, layout.TextOverflowClip)
	defer layout.ReleaseLineBreaker(breaker)
	line, ok := breaker.NextLine(ctx)
	if !ok {
		t.Fatal("missing line")
	}
	children := line.ToFragment().Children
	if len(children) != 2 {
		t.Fatalf("got %d children, want text and break", len(children))
	}
	shape, ok := children[0].Fragment.TextShape.(struct {
		first *layout.ShapedCluster
		node  layout.Node
	})
	if !ok || shape.node != parent {
		t.Fatal("fallback did not use inline parent's style")
	}
	br := children[1].Fragment
	if br.TextShape != nil || len(br.Text) != 1 || string(br.Text[0].Bytes) != "\n" || s.calls != 1 {
		t.Fatal("synthetic break should retain cursor bytes without paint data")
	}
}

func BenchmarkRetainedTextShapes(b *testing.B) {
	for _, width := range []struct {
		name  string
		width layout.Unit
	}{{"whole", 60}, {"wrapped", 8}} {
		b.Run(width.name, func(b *testing.B) {
			ctx := &layout.Context{Shaper: &retainingShaper{}}
			block := shapedBlock(newTextNode("several words on a single line"))
			space := fixedWidth(width.width)
			algo := layout.GetAlgorithm(block)
			b.ReportAllocs()
			for b.Loop() {
				block.cachedFragment = nil
				algo.Layout(ctx, block, space)
			}
		})
	}
}

func testCellMetrics() layout.LayoutMetrics {
	return layout.LayoutMetrics{
		ScrollbarWidth: 1, ScrollbarHeight: 1,
		DefaultLineHeight: 1, ListMarkerGap: 1, CaretWidth: 1,
		CollapseCellBorders: true, BorderOverlap: 1,
	}
}

func testCellContext() *layout.Context {
	metrics := testCellMetrics()
	return &layout.Context{Metrics: &metrics, Shaper: testCellShaper{}}
}
