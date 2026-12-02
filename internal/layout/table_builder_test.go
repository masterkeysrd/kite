package layout

import (
	"testing"

	geometry "github.com/masterkeysrd/kite/geom"
	"github.com/masterkeysrd/kite/style"
)

// TestTableFragmentBuilder_PercentWidthHints verifies that percentage width hints on
// TD cells are honoured by distributeTableWidth:
//   - Columns with a small hint (e.g. 1 %) shrink to their content max.
//   - The column with the large hint (e.g. 100 %) absorbs all remaining space.
func TestTableFragmentBuilder_PercentWidthHints(t *testing.T) {
	// Two meta columns (content max = 10 each) and one name column (content max = 20).
	// Table is 80 cells wide.
	// Expected: meta cols → 10 each; name col → 80 - 10 - 10 = 60.
	colMinMax := []MinMaxSizes{
		{Min: 5, Max: 10},
		{Min: 5, Max: 10},
		{Min: 10, Max: 20},
	}
	colPercent := []float32{1, 1, 100}

	node := &mockNode{style: &style.Computed{Display: style.DisplayTable}}
	space := NewConstraintSpaceBuilder(geometry.Size{Width: 80, Height: 20}).ToConstraintSpace()
	builder := NewTableFragmentBuilder(node, space)
	builder.colMinMax = colMinMax
	builder.colPercent = colPercent

	widths := builder.distributeTableWidth(colMinMax, colPercent, 80)

	if widths[0] != 10 {
		t.Errorf("meta col 0: expected 10, got %d", widths[0])
	}
	if widths[1] != 10 {
		t.Errorf("meta col 1: expected 10, got %d", widths[1])
	}
	if widths[2] != 60 {
		t.Errorf("name col: expected 60, got %d", widths[2])
	}
}

func TestTableFragmentBuilder_DistributeSpan(t *testing.T) {
	node := &mockNode{
		style: &style.Computed{Display: style.DisplayTable},
	}
	space := NewConstraintSpaceBuilder(geometry.Size{Width: 100, Height: 100}).ToConstraintSpace()
	builder := NewTableFragmentBuilder(node, space)

	// initialize grid with 3 columns, empty min/max
	builder.colMinMax = []MinMaxSizes{
		{Min: 10, Max: 20},
		{Min: 10, Max: 20},
		{Min: 10, Max: 20},
	}

	cell := &mockNode{
		cachedMinMax: MinMaxSizes{Min: 40, Max: 80},
		minMaxValid:  true,
		style:        &style.Computed{Display: style.DisplayTableCell},
	}

	builder.DistributeSpan(nil, cell, 0, 3)

	if builder.colMinMax[0].Min != 14 { // 40 - 30 = 10 extra. 10/3 = 3, rem 1. So 10+4 = 14, 10+3 = 13, 10+3 = 13
		t.Errorf("Expected col 0 min 14, got %d", builder.colMinMax[0].Min)
	}
	if builder.colMinMax[1].Min != 13 {
		t.Errorf("Expected col 1 min 13, got %d", builder.colMinMax[1].Min)
	}
	if builder.colMinMax[2].Min != 13 {
		t.Errorf("Expected col 2 min 13, got %d", builder.colMinMax[2].Min)
	}

	if builder.colMinMax[0].Max != 27 { // 80 - 60 = 20 extra. 20/3 = 6, rem 2. So 20+7 = 27, 20+7 = 27, 20+6 = 26
		t.Errorf("Expected col 0 max 27, got %d", builder.colMinMax[0].Max)
	}
	if builder.colMinMax[1].Max != 27 {
		t.Errorf("Expected col 1 max 27, got %d", builder.colMinMax[1].Max)
	}
	if builder.colMinMax[2].Max != 26 {
		t.Errorf("Expected col 2 max 26, got %d", builder.colMinMax[2].Max)
	}
}

// TestComputeCellHorizontalGeometry verifies the horizontal border-collapse
// geometry calculation for single-span, multi-span, and mixed-border rows.
func TestComputeCellHorizontalGeometry(t *testing.T) {
	bordered := &mockTableCellNode{mockNode: mockNode{style: &style.Computed{
		Display: style.DisplayTableCell,
		Border:  style.Border{Edges: style.EdgeAll(true)},
	}}}
	borderless := &mockTableCellNode{mockNode: mockNode{style: &style.Computed{
		Display: style.DisplayTableCell,
	}}}

	colWidths := []int{6, 6}
	overlap := []bool{true}

	t.Run("FirstCell_NoShift", func(t *testing.T) {
		w, x := computeCellHorizontalGeometry(
			tableCellGrid{Node: bordered, ColStart: 0, ColSpan: 1, RowSpan: 1},
			colWidths, overlap, []uint8{tableCellEdgeLeft | tableCellEdgeRight, tableCellEdgeLeft | tableCellEdgeRight}, false, false,
		)
		if x != 0 || w != 6 {
			t.Errorf("expected (w=6, x=0), got (w=%d, x=%d)", w, x)
		}
	})

	t.Run("SecondCell_BothHaveBorders_Collapses", func(t *testing.T) {
		w, x := computeCellHorizontalGeometry(
			tableCellGrid{Node: bordered, ColStart: 1, ColSpan: 1, RowSpan: 1},
			colWidths, overlap, []uint8{tableCellEdgeLeft | tableCellEdgeRight, tableCellEdgeLeft | tableCellEdgeRight}, false, false,
		)
		if x != 5 || w != 6 {
			t.Errorf("expected (w=6, x=5), got (w=%d, x=%d)", w, x)
		}
	})

	t.Run("SecondCell_NoLeftBorder_ShiftsRightByOne", func(t *testing.T) {
		// Left neighbor has right border at X=5; borderless right cell must start at X=6.
		w, x := computeCellHorizontalGeometry(
			tableCellGrid{Node: borderless, ColStart: 1, ColSpan: 1, RowSpan: 1},
			colWidths, overlap, []uint8{tableCellEdgeLeft | tableCellEdgeRight, 0}, false, false,
		)
		if x != 6 || w != 5 {
			t.Errorf("expected (w=5, x=6), got (w=%d, x=%d)", w, x)
		}
	})

	t.Run("BothBorderless_NoOverlapInRow", func(t *testing.T) {
		rowFlags := []uint8{0, 0}
		w0, x0 := computeCellHorizontalGeometry(
			tableCellGrid{Node: borderless, ColStart: 0, ColSpan: 1, RowSpan: 1},
			colWidths, overlap, rowFlags, false, false,
		)
		w1, x1 := computeCellHorizontalGeometry(
			tableCellGrid{Node: borderless, ColStart: 1, ColSpan: 1, RowSpan: 1},
			colWidths, overlap, rowFlags, false, false,
		)
		if x0 != 0 || w0 != 6 {
			t.Errorf("col0 expected (w=6, x=0), got (w=%d, x=%d)", w0, x0)
		}
		if x1 != 6 || w1 != 5 {
			t.Errorf("col1 expected (w=5, x=6), got (w=%d, x=%d)", w1, x1)
		}
	})

	t.Run("BorderlessLeft_BorderedRight_YieldsSharedColumn", func(t *testing.T) {
		rowFlags := []uint8{0, tableCellEdgeLeft | tableCellEdgeRight}
		w0, x0 := computeCellHorizontalGeometry(
			tableCellGrid{Node: borderless, ColStart: 0, ColSpan: 1, RowSpan: 1},
			colWidths, overlap, rowFlags, false, false,
		)
		w1, x1 := computeCellHorizontalGeometry(
			tableCellGrid{Node: bordered, ColStart: 1, ColSpan: 1, RowSpan: 1},
			colWidths, overlap, rowFlags, false, false,
		)
		if x0 != 0 || w0 != 5 {
			t.Errorf("col0 expected (w=5, x=0), got (w=%d, x=%d)", w0, x0)
		}
		if x1 != 5 || w1 != 6 {
			t.Errorf("col1 expected (w=6, x=5), got (w=%d, x=%d)", w1, x1)
		}
	})
}

func TestTableFragmentBuilder_EqualShrinkableColumns(t *testing.T) {
	colMinMax := []MinMaxSizes{
		{Min: 0, Max: 20},
		{Min: 0, Max: 20},
	}
	colPercent := []float32{-1, -1}

	node := &mockNode{style: &style.Computed{Display: style.DisplayTable}}
	space := NewConstraintSpaceBuilder(geometry.Size{Width: 20, Height: 10}).ToConstraintSpace()
	builder := NewTableFragmentBuilder(node, space)
	defer ReleaseTableFragmentBuilder(builder)

	widths := builder.distributeTableWidth(colMinMax, colPercent, 20)
	if widths[0] != 10 || widths[1] != 10 {
		t.Errorf("expected equal shrinkable columns [10, 10], got %v", widths)
	}
}
