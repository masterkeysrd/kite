package layout_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/layout/text"
	"github.com/masterkeysrd/kite/style"
)

func scaleBox(display style.Display, children ...*mockNode) *mockNode {
	s := style.DefaultStyle()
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
	gui := layout.DefaultTUIMetrics()
	gui.ScrollbarWidth = 12 * px
	gui.ScrollbarHeight = 10 * px
	gui.DefaultLineHeight = 16 * px
	gui.ListMarkerGap = 6 * px
	gui.CollapseCellBorders = false

	cases := []struct {
		name                  string
		scale                 layout.Unit
		ctx                   layout.Context
		firstHalf, secondHalf layout.Unit
		metrics               layout.LayoutMetrics
	}{
		{
			name:       "terminal cells",
			scale:      1,
			firstHalf:  7,
			secondHalf: 8,
			metrics:    layout.DefaultTUIMetrics(),
		},
		{
			name:       "GUI subpixels",
			scale:      px,
			ctx:        layout.Context{Metrics: &gui},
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
				child := scaleBox(style.DisplayBlock)
				child.style.Width = style.Percent(50)
				constraints := layout.BuildChildSpace(child, size, size, space)
				if got := constraints.AvailableSize.Width; got != tc.firstHalf {
					t.Errorf("50%% width = %d; want %d", got, tc.firstHalf)
				}
			})

			t.Run("equal flex shares", func(t *testing.T) {
				left := scaleBox(style.DisplayBlock)
				right := scaleBox(style.DisplayBlock)
				left.style.Flex.Grow = 1
				right.style.Flex.Grow = 1
				parent := scaleBox(style.DisplayFlex, left, right)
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
				child := scaleBox(style.DisplayBlock)
				parent := scaleBox(style.DisplayBlock, child)
				s := style.S().
					OverflowY(style.OverflowScroll).
					ScrollbarY(true).
					Apply(*parent.style)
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
					style.TextAlignLeft,
					style.AlignStart,
					style.TextOverflowClip,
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
				content := scaleBox(style.DisplayBlock)
				item := scaleBox(style.DisplayListItem, content)
				item.style.ListStyleType = style.ListStyleDisc
				frag := layout.GetAlgorithm(item).Layout(&tc.ctx, item, space)
				if len(frag.Children) != 2 {
					t.Fatalf("expected marker and content; got %d children", len(frag.Children))
				}
				markerAdvance := layout.Unit(text.NewShaper(0).MeasureRun("•"))
				gap := frag.Children[1].Offset.X - markerAdvance
				if gap != tc.metrics.ListMarkerGap {
					t.Errorf("marker gap = %d; want %d", gap, tc.metrics.ListMarkerGap)
				}
			})

			t.Run("table border overlap", func(t *testing.T) {
				row := func() *mockNode {
					left := scaleBox(style.DisplayTableCell)
					right := scaleBox(style.DisplayTableCell)
					for _, cell := range []*mockNode{left, right} {
						cell.style.Border = style.Border{Edges: style.EdgeAll(true)}
					}
					return scaleBox(style.DisplayTableRow, left, right)
				}
				table := scaleBox(style.DisplayTable, row(), row())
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
				want := layout.Unit(0)
				if tc.metrics.CollapseCellBorders {
					want = tc.metrics.BorderOverlap
				}
				if horizontalOverlap != want || verticalOverlap != want {
					t.Errorf("border overlaps = (%d,%d); want (%d,%d)",
						horizontalOverlap, verticalOverlap, want, want)
				}
			})
		})
	}
}
