package layout_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/internal/layout"
)

func scaleBox(display layout.Display, children ...*mockNode) *mockNode {
	s := layout.DefaultStyle()
	s.Display = display
	box := &mockNode{style: &s}
	for _, child := range slices.Backward(children) {
		child.nextSibling = box.firstChild
		box.firstChild = child
	}
	return box
}

func TestLayoutAtDifferentScales(t *testing.T) {
	const px layout.Unit = 64
	gui := testCellMetrics()
	gui.ScrollbarWidth = 12 * px
	gui.ScrollbarHeight = 10 * px
	gui.DefaultLineHeight = 16 * px
	gui.ListMarkerGap = 6 * px

	cases := []struct {
		name                  string
		scale                 layout.Unit
		ctx                   layout.Context
		firstHalf, secondHalf layout.Unit
		metrics               layout.LayoutMetrics
	}{
		{
			name:       "terminal cells",
			ctx:        *testCellContext(),
			scale:      1,
			firstHalf:  7,
			secondHalf: 8,
			metrics:    testCellMetrics(),
		},
		{
			name:       "GUI subpixels",
			scale:      px,
			ctx:        layout.Context{Metrics: &gui, Shaper: testCellShaper{}},
			firstHalf:  480,
			secondHalf: 480,
			metrics:    gui,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			size := layout.Sz(15*tc.scale, 40*tc.scale)
			space := layout.NewConstraintSpaceBuilder(size).
				SetIsFixedInlineSize(true).
				ToConstraintSpace()

			t.Run("percentage of odd width", func(t *testing.T) {
				child := scaleBox(layout.DisplayBlock)
				child.style.Width = layout.Percent(50)
				constraints := layout.BuildChildSpace(child, size, size, space)
				if got := constraints.AvailableSize.Width; got != tc.firstHalf {
					t.Errorf("50%% width = %d; want %d", got, tc.firstHalf)
				}
			})

			t.Run("equal flex shares", func(t *testing.T) {
				left := scaleBox(layout.DisplayBlock)
				right := scaleBox(layout.DisplayBlock)
				left.style.Flex.Grow = 1
				right.style.Flex.Grow = 1
				parent := scaleBox(layout.DisplayFlex, left, right)
				frag := layout.GetAlgorithm(parent).Layout(&tc.ctx, parent, space)
				if len(frag.Children) != 2 {
					t.Fatalf("expected two flex items, got %d", len(frag.Children))
				}
				widths := [2]layout.Unit{
					frag.Children[0].Fragment.Size.Width,
					frag.Children[1].Fragment.Size.Width,
				}
				want := [2]layout.Unit{tc.firstHalf, tc.secondHalf}
				if widths != want {
					t.Errorf("flex widths = %v; want %v", widths, want)
				}
			})

			t.Run("reserved scrollbars", func(t *testing.T) {
				child := scaleBox(layout.DisplayBlock)
				parent := scaleBox(layout.DisplayBlock, child)
				s := *parent.style
				s.OverflowY = layout.OverflowScroll
				s.ReserveScrollbarY = true
				parent.style = &s
				frag := layout.GetAlgorithm(parent).Layout(&tc.ctx, parent, space)
				if len(frag.Children) != 1 || !frag.HasScrollbarY {
					t.Fatal("expected one child beside a vertical scrollbar")
				}
				got := frag.Children[0].Fragment.Size.Width
				want := size.Width - tc.metrics.ScrollbarWidth
				if got != want {
					t.Errorf("content width = %d; want %d", got, want)
				}
			})

			t.Run("line height", func(t *testing.T) {
				breaker := layout.AcquireLineBreaker(
					[]layout.InlineItem{{Type: layout.InlineBr}},
					size.Width,
					layout.TextAlignLeft,
					layout.AlignStart,
					layout.TextOverflowClip,
				)
				defer layout.ReleaseLineBreaker(breaker)
				line, ok := breaker.NextLine(&tc.ctx)
				if !ok {
					t.Fatal("expected a line for a forced break")
				}
				got := line.ToFragment().Size.Height
				want := tc.metrics.DefaultLineHeight
				if got != want {
					t.Errorf("line height = %d; want %d", got, want)
				}
			})

			t.Run("marker gap", func(t *testing.T) {
				content := scaleBox(layout.DisplayBlock)
				item := scaleBox(layout.DisplayListItem, content)
				item.style.ListStyleType = layout.ListStyleDisc
				frag := layout.GetAlgorithm(item).Layout(&tc.ctx, item, space)
				if len(frag.Children) != 2 {
					t.Fatalf("expected marker and content; got %d children", len(frag.Children))
				}
				markerAdvance := layout.Unit(1)
				gap := frag.Children[1].Offset.X - markerAdvance
				if gap != tc.metrics.ListMarkerGap {
					t.Errorf("marker gap = %d; want %d", gap, tc.metrics.ListMarkerGap)
				}
			})

			t.Run("table border overlap", func(t *testing.T) {
				row := func(borderWidth layout.Unit) *mockNode {
					left := scaleBox(layout.DisplayTableCell)
					right := scaleBox(layout.DisplayTableCell)
					for _, cell := range []*mockNode{left, right} {
						cell.style.BorderWidth = uniformEdges(borderWidth)
					}
					return scaleBox(layout.DisplayTableRow, left, right)
				}
				for _, mode := range []struct {
					name     string
					collapse layout.BorderCollapseMode
					want     layout.Unit
				}{
					{"separate", layout.BorderSeparate, 0},
					{"collapse", layout.BorderCollapse, tc.scale},
				} {
					t.Run(mode.name, func(t *testing.T) {
						table := scaleBox(layout.DisplayTable, row(tc.scale), row(tc.scale))
						table.style.BorderCollapse = mode.collapse
						frag := layout.GetAlgorithm(table).Layout(&tc.ctx, table, space)
						if len(frag.Children) != 1 {
							t.Fatal("expected a table section")
						}
						rows := frag.Children[0].Fragment.Children
						if len(rows) != 2 || len(rows[0].Fragment.Children) != 2 {
							t.Fatal("expected two rows and two cells per row")
						}
						cells := rows[0].Fragment.Children
						rightEdge := cells[0].Offset.X + cells[0].Fragment.Size.Width
						horizontalOverlap := rightEdge - cells[1].Offset.X
						bottomEdge := rows[0].Offset.Y + rows[0].Fragment.Size.Height
						verticalOverlap := bottomEdge - rows[1].Offset.Y
						if horizontalOverlap != mode.want || verticalOverlap != mode.want {
							t.Errorf("border overlaps = (%d,%d); want (%d,%d)",
								horizontalOverlap, verticalOverlap, mode.want, mode.want)
						}
					})
				}
			})
		})
	}
}
