package layout_test

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/layout"
)

func measuredCell(min, max layout.Unit) *mockTableCellNode {
	cell := &mockTableCellNode{mockNode: mockNode{style: &layout.Style{Display: layout.DisplayTableCell}}}
	cell.SetCachedMinMaxSizes(testCellMetrics(), layout.MinMaxSizes{Min: min, Max: max})
	return cell
}

func measuredRow(cells ...*mockTableCellNode) *mockNode {
	for i := 1; i < len(cells); i++ {
		cells[i-1].nextSibling = cells[i]
	}
	return &mockNode{style: &layout.Style{Display: layout.DisplayTableRow}, firstChild: cells[0]}
}

func layoutCollapsedRows(width int, rows ...*mockNode) *layout.Fragment {
	for i := 1; i < len(rows); i++ {
		rows[i-1].nextSibling = rows[i]
	}
	table := &mockNode{
		style: &layout.Style{
			Display:        layout.DisplayTable,
			Width:          layout.Length(layout.Unit(width)),
			BorderCollapse: layout.BorderCollapse,
		},
		firstChild: rows[0],
	}
	space := layout.NewConstraintSpaceBuilder(layout.Sz(layout.Unit(width), 20)).ToConstraintSpace()
	metrics := testCellMetrics()
	frag := (&layout.TableAlgorithm{}).Layout(&layout.Context{Metrics: &metrics}, table, space)
	return frag.Children[0].Fragment
}

func checkRowWidths(t *testing.T, row *layout.Fragment, want ...layout.Unit) {
	t.Helper()
	if len(row.Children) != len(want) {
		t.Fatalf("got %d cells, want %d", len(row.Children), len(want))
	}
	for i, w := range want {
		if got := row.Children[i].Fragment.Size.Width; got != w {
			t.Errorf("column %d width: got %d, want %d", i, got, w)
		}
	}
}

func TestTableFragmentBuilder_PercentWidthHints(t *testing.T) {
	a, b, c := measuredCell(5, 10), measuredCell(5, 10), measuredCell(10, 20)
	a.style.Width, b.style.Width, c.style.Width = layout.Percent(1), layout.Percent(1), layout.Percent(100)
	section := layoutCollapsedRows(80, measuredRow(a, b, c))
	checkRowWidths(t, section.Children[0].Fragment, 10, 10, 60)
}

func TestTableFragmentBuilder_DistributeSpan(t *testing.T) {
	for _, tc := range []struct {
		name  string
		width int
		want  []layout.Unit
	}{
		{"minimum", 40, []layout.Unit{14, 13, 13}},
		{"maximum", 80, []layout.Unit{27, 27, 26}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			span := measuredCell(40, 80)
			span.colSpan = 3
			row := measuredRow(measuredCell(10, 20), measuredCell(10, 20), measuredCell(10, 20))
			section := layoutCollapsedRows(tc.width, row, measuredRow(span))
			checkRowWidths(t, section.Children[0].Fragment, tc.want...)
		})
	}
}

func TestComputeCellHorizontalGeometry(t *testing.T) {
	cell := func(bordered bool) *mockTableCellNode {
		c := measuredCell(6, 6)
		if bordered {
			c.style.BorderWidth = uniformEdges(1)
		}
		return c
	}
	for _, tc := range []struct {
		name        string
		left, right bool
		x, width    [2]layout.Unit
	}{
		{"BothBordered", true, true, [2]layout.Unit{0, 5}, [2]layout.Unit{6, 6}},
		{"SecondCell_NoLeftBorder_ShiftsRightByOne", true, false, [2]layout.Unit{0, 6}, [2]layout.Unit{6, 5}},
		{"BothBorderless_NoOverlapInRow", false, false, [2]layout.Unit{0, 6}, [2]layout.Unit{6, 5}},
		{"BorderlessLeft_BorderedRight_YieldsSharedColumn", false, true, [2]layout.Unit{0, 5}, [2]layout.Unit{5, 6}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			section := layoutCollapsedRows(11, measuredRow(cell(true), cell(true)), measuredRow(cell(tc.left), cell(tc.right)))
			row := section.Children[1].Fragment
			checkRowWidths(t, row, tc.width[:]...)
			for i, child := range row.Children {
				if child.Offset.X != tc.x[i] {
					t.Errorf("column %d offset: got %d, want %d", i, child.Offset.X, tc.x[i])
				}
			}
		})
	}
}

func TestTableFragmentBuilder_EqualShrinkableColumns(t *testing.T) {
	section := layoutCollapsedRows(20, measuredRow(measuredCell(0, 20), measuredCell(0, 20)))
	checkRowWidths(t, section.Children[0].Fragment, 10, 10)
}
