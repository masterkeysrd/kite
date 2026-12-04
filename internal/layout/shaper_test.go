package layout_test

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/style"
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
	if node != nil && node.Style() != nil && node.Style().Bold {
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
	return &mockNode{style: &style.Computed{Display: style.DisplayBlock}, firstChild: chainTextNodes(children...)}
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
		alignment style.Align
		bodyY     layout.Unit
	}{
		{"shared baseline", style.AlignStart, headingAscent - bodyAscent},
		{"center", style.AlignCenter, (height - bodyHeight) / 2},
		{"bottom", style.AlignEnd, height - bodyHeight},
	} {
		t.Run(tc.name, func(t *testing.T) {
			heading := newTextNode("W")
			heading.style.Bold = true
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
	item := scaleBox(style.DisplayListItem)
	item.style.ListStyleType = style.ListStyleDisc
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
