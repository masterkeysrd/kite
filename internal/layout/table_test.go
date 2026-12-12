package layout_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/layout"
)

type mockTableCellNode struct {
	mockNode
	colSpan int
	rowSpan int
}

func (m *mockTableCellNode) ColSpan() int          { return m.colSpan }
func (m *mockTableCellNode) RowSpan() int          { return m.rowSpan }
func (m *mockTableCellNode) LogicalNode() dom.Node { return m }

func linkSiblings(nodes ...layout.Node) layout.Node {
	for i := 0; i < len(nodes)-1; i++ {
		switch n := nodes[i].(type) {
		case *mockTableCellNode:
			n.nextSibling = nodes[i+1]
		case *mockNode:
			n.nextSibling = nodes[i+1]
		}
	}
	if len(nodes) > 0 {
		return nodes[0]
	}
	return nil
}

func tableRow(cells ...layout.Node) *mockNode {
	return &mockNode{style: &layout.Style{Display: layout.DisplayTableRow}, firstChild: linkSiblings(cells...)}
}

func tableTextCell(label string, colSpan, rowSpan int, cellStyle *layout.Style) *mockTableCellNode {
	text := &mockTextNode{
		mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline}},
		data:     label,
	}
	return &mockTableCellNode{
		mockNode: mockNode{style: cellStyle, firstChild: text},
		colSpan:  colSpan,
		rowSpan:  rowSpan,
	}
}

func layoutTestTable(table layout.Node) *layout.Fragment {
	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()
	return (&layout.TableAlgorithm{}).Layout(testCellContext(), table, space)
}

func TestTableLayout_UniformGrid(t *testing.T) {
	cellStyle := &layout.Style{
		Display: layout.DisplayTableCell,
		Width:   layout.Length(10),
		Height:  layout.Length(2),
	}

	c11 := &mockTableCellNode{mockNode: mockNode{style: cellStyle}}
	c12 := &mockTableCellNode{mockNode: mockNode{style: cellStyle}}
	row1 := tableRow(c11, c12)

	cellStyle2 := &layout.Style{
		Display: layout.DisplayTableCell,
		Width:   layout.Length(15),
		Height:  layout.Length(2),
	}
	c21 := &mockTableCellNode{mockNode: mockNode{style: cellStyle2}}
	c22 := &mockTableCellNode{mockNode: mockNode{style: cellStyle}}
	row2 := tableRow(c21, c22)

	table := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayTable,
			Width:   layout.Auto(),
			Height:  layout.Auto(),
		},
		firstChild: linkSiblings(row1, row2),
	}

	frag := layoutTestTable(table)

	if frag.Size.Width != 25 {
		t.Errorf("expected table width 25, got %d", frag.Size.Width)
	}
	if frag.Size.Height != 4 {
		t.Errorf("expected table height 4, got %d", frag.Size.Height)
	}

	row1Frag := frag.Children[0].Fragment.Children[0].Fragment
	if row1Frag.Children[0].Offset.X != 0 {
		t.Errorf("cell 1,1 X expected 0, got %d", row1Frag.Children[0].Offset.X)
	}
	if row1Frag.Children[1].Offset.X != 15 {
		t.Errorf("cell 1,2 X expected 15, got %d", row1Frag.Children[1].Offset.X)
	}
}

func TestTableLayout_ColSpan(t *testing.T) {
	cellStyle10 := &layout.Style{Display: layout.DisplayTableCell, Width: layout.Length(10), Height: layout.Length(1)}
	cellStyle30 := &layout.Style{Display: layout.DisplayTableCell, Width: layout.Length(30), Height: layout.Length(1)}

	c11 := &mockTableCellNode{mockNode: mockNode{style: cellStyle10}}
	c12 := &mockTableCellNode{mockNode: mockNode{style: cellStyle10}}
	row1 := tableRow(c11, c12)

	c21 := &mockTableCellNode{
		mockNode: mockNode{style: cellStyle30},
		colSpan:  2,
	}
	row2 := tableRow(c21)

	table := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayTable,
			Width:   layout.Auto(),
			Height:  layout.Auto(),
		},
		firstChild: linkSiblings(row1, row2),
	}

	frag := layoutTestTable(table)

	if frag.Size.Width != 30 {
		t.Errorf("expected table width 30, got %d", frag.Size.Width)
	}
}

func TestTableLayout_FaultTolerance_AnonymousRow(t *testing.T) {
	cellStyle10 := &layout.Style{Display: layout.DisplayTableCell, Width: layout.Length(10), Height: layout.Length(1)}
	cellStyle20 := &layout.Style{Display: layout.DisplayTableCell, Width: layout.Length(20), Height: layout.Length(1)}

	c1 := &mockTableCellNode{mockNode: mockNode{style: cellStyle10}}
	c2 := &mockTableCellNode{mockNode: mockNode{style: cellStyle20}}

	// Table directly containing cells (no rows)
	table := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayTable,
			Width:   layout.Auto(),
			Height:  layout.Auto(),
		},
		firstChild: linkSiblings(c1, c2),
	}

	frag := layoutTestTable(table)

	if frag.Size.Width != 30 {
		t.Errorf("expected table width 30, got %d", frag.Size.Width)
	}

	// Should have 1 anonymous row child
	if len(frag.Children) != 1 {
		t.Fatalf("expected 1 row child, got %d", len(frag.Children))
	}

	rowFrag := frag.Children[0].Fragment.Children[0].Fragment
	if len(rowFrag.Children) != 2 {
		t.Fatalf("expected 2 cells in row, got %d", len(rowFrag.Children))
	}

	if rowFrag.Children[0].Offset.X != 0 {
		t.Errorf("cell 1 X offset expected 0, got %d", rowFrag.Children[0].Offset.X)
	}
	if rowFrag.Children[1].Offset.X != 10 {
		t.Errorf("cell 2 X offset expected 10, got %d", rowFrag.Children[1].Offset.X)
	}
}

func TestTableLayout_BorderOverlap(t *testing.T) {
	cellStyleBordered := &layout.Style{
		Display:     layout.DisplayTableCell,
		Width:       layout.Length(10),
		Height:      layout.Auto(),
		BorderWidth: uniformEdges(1),
	}

	// Two bordered cells side by side.
	// Expected behavior: The second cell's X coordinate is offset by -1.
	c1 := &mockTableCellNode{mockNode: mockNode{style: cellStyleBordered}}
	c2 := &mockTableCellNode{mockNode: mockNode{style: cellStyleBordered}}

	row1 := &mockNode{
		style: &layout.Style{
			Display:     layout.DisplayTableRow,
			BorderWidth: uniformEdges(1),
		},
		firstChild: linkSiblings(c1, c2),
	}

	row2 := &mockNode{
		style: &layout.Style{
			Display:     layout.DisplayTableRow,
			BorderWidth: uniformEdges(1),
		},
		firstChild: linkSiblings(&mockTableCellNode{mockNode: mockNode{style: cellStyleBordered}}),
	}

	table := &mockNode{
		style: &layout.Style{
			Display:        layout.DisplayTable,
			Width:          layout.Auto(),
			BorderCollapse: layout.BorderCollapse,
		},
		firstChild: linkSiblings(row1, row2),
	}

	frag := layoutTestTable(table)

	// Anonymous section
	tbodyFrag := frag.Children[0].Fragment

	// Row 1
	row1Frag := tbodyFrag.Children[0]
	if row1Frag.Offset.Y != 0 {
		t.Errorf("expected row1 Y offset 0, got %d", row1Frag.Offset.Y)
	}

	cell1 := row1Frag.Fragment.Children[0]
	cell2 := row1Frag.Fragment.Children[1]

	// With border collapse, cells start at X=0 within the row (no inset).
	// Cell1's left border overlaps the row's left border at X=0.
	if cell1.Offset.X != 0 {
		t.Errorf("expected cell1 X offset 0, got %d", cell1.Offset.X)
	}

	// Cell2 shifts left by 1 because cell1's right border and cell2's left
	// border occupy the same terminal column (border collapse).
	if cell2.Offset.X != 9 {
		t.Errorf("expected cell2 X offset 9, got %d", cell2.Offset.X)
	}

	// Row 2
	row2Frag := tbodyFrag.Children[1]
	// With border-collapse, the row height equals maxCellHeight (borders are at
	// the cell's top/bottom edges, not added separately). Row1 cell height = 2
	// (border.top + border.bottom, no content). Row1 height = 2.
	// Row2.top border shares Row1.bottom border → AdjustRowOffset returns -1.
	// Row2.Y = 2 + (-1) = 1.
	if row2Frag.Offset.Y != 1 {
		t.Errorf("expected row2 Y offset 1 due to border-collapse overlap, got %d", row2Frag.Offset.Y)
	}
}

// TestTableLayout_ColSpanBorderCollapse verifies that a spanning cell's width
// is reduced by the number of internal collapsed junctions within its span.
// Without the fix the cell would be 1 cell too wide (junction overlap not
// subtracted), causing its right border to overflow past the table edge.
func TestTableLayout_ColSpanBorderCollapse(t *testing.T) {
	// Bordered cells in the first row establish the ColJunctionOverlap.
	borderedCell := &layout.Style{
		Display:     layout.DisplayTableCell,
		Width:       layout.Length(10),
		BorderWidth: uniformEdges(1),
	}
	spanningCell := &layout.Style{
		Display:     layout.DisplayTableCell,
		BorderWidth: uniformEdges(1),
	}

	c11 := &mockTableCellNode{mockNode: mockNode{style: borderedCell}}
	c12 := &mockTableCellNode{mockNode: mockNode{style: borderedCell}}
	row1 := tableRow(c11, c12)

	// Row 2: single cell spanning both columns.
	c21 := &mockTableCellNode{
		mockNode: mockNode{style: spanningCell},
		colSpan:  2,
	}
	row2 := tableRow(c21)

	table := &mockNode{
		style: &layout.Style{
			Display:        layout.DisplayTable,
			Width:          layout.Auto(),
			BorderCollapse: layout.BorderCollapse,
		},
		firstChild: linkSiblings(row1, row2),
	}

	frag := layoutTestTable(table)

	// Table width: col0(10) + col1(10) - 1(junction) = 19.
	if frag.Size.Width != 19 {
		t.Fatalf("expected table width 19, got %d", frag.Size.Width)
	}

	// The spanning cell in row2 must fit exactly within the table:
	// width = colWidths[0]+colWidths[1] - 1(junction) = table.width = 19.
	tbodyFrag := frag.Children[0].Fragment
	row2Frag := tbodyFrag.Children[1].Fragment
	if len(row2Frag.Children) != 1 {
		t.Fatalf("expected 1 child in row2, got %d", len(row2Frag.Children))
	}
	spanFrag := row2Frag.Children[0].Fragment
	if spanFrag.Size.Width != 19 {
		t.Errorf("spanning cell width expected 19 (colWidths sum minus junction), got %d", spanFrag.Size.Width)
	}
	// Spanning cell must start at X=0 (no shift since colStart=0).
	if row2Frag.Children[0].Offset.X != 0 {
		t.Errorf("spanning cell X offset expected 0, got %d", row2Frag.Children[0].Offset.X)
	}
}

func extractLineText(lineBox *layout.Fragment) string {
	var out string
	for _, link := range lineBox.Children {
		for _, c := range link.Fragment.Text {
			out += string(c.Bytes)
		}
	}
	return out
}

func TestTableLayout_ShrinkableTD_OverflowHiddenEllipsis(t *testing.T) {
	for _, tc := range []struct {
		name       string
		whiteSpace layout.WhiteSpace
		tableWidth layout.Dimension
	}{
		{name: "WhiteSpaceNoWrap_Percent100", whiteSpace: layout.WhiteSpaceNoWrap, tableWidth: layout.Percent(100)},
		{name: "WhiteSpacePre_Percent100", whiteSpace: layout.WhiteSpacePre, tableWidth: layout.Percent(100)},
		{name: "WhiteSpaceNoWrap_TableAuto", whiteSpace: layout.WhiteSpaceNoWrap, tableWidth: layout.Auto()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixedText := &mockTextNode{
				mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline}},
				data:     "Status",
			}
			fixedCell := &mockTableCellNode{
				mockNode: mockNode{
					style:      &layout.Style{Display: layout.DisplayTableCell, Width: layout.Length(6)},
					firstChild: fixedText,
				},
			}

			longText := &mockTextNode{
				mockNode: mockNode{
					style: &layout.Style{
						Display:    layout.DisplayInline,
						WhiteSpace: tc.whiteSpace,
					},
				},
				data: "A very long description that overflows",
			}
			shrinkCell := &mockTableCellNode{
				mockNode: mockNode{
					style: &layout.Style{
						Display:      layout.DisplayTableCell,
						Width:        layout.Auto(),
						WhiteSpace:   tc.whiteSpace,
						OverflowX:    layout.OverflowHidden,
						OverflowY:    layout.OverflowHidden,
						TextOverflow: layout.TextOverflowEllipsis,
					},
					firstChild: longText,
				},
			}

			row := tableRow(fixedCell, shrinkCell)
			table := &mockNode{
				style: &layout.Style{
					Display: layout.DisplayTable,
					Width:   tc.tableWidth,
					Height:  layout.Auto(),
				},
				firstChild: row,
			}

			// Narrow space: width 20 -> col0=6, col1=14.
			narrowSpace := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).ToConstraintSpace()
			if tc.tableWidth.Kind() == layout.KindPercent {
				narrowSpace = layout.BuildChildSpace(table, layout.Sz(20, 10), layout.Sz(20, 10), narrowSpace)
			}
			frag := (&layout.TableAlgorithm{}).Layout(testCellContext(), table, narrowSpace)

			if frag.Size.Width != 20 {
				t.Fatalf("expected narrow table width 20, got %d", frag.Size.Width)
			}

			rowFrag := frag.Children[0].Fragment.Children[0].Fragment
			c0Frag := rowFrag.Children[0].Fragment
			c1Frag := rowFrag.Children[1].Fragment

			if c0Frag.Size.Width != 6 {
				t.Errorf("expected fixed col width 6, got %d", c0Frag.Size.Width)
			}
			if c1Frag.Size.Width != 14 {
				t.Errorf("expected shrinkable col width 14, got %d", c1Frag.Size.Width)
			}
			if len(c1Frag.Children) != 1 {
				t.Fatalf("expected 1 line box in shrinkable cell, got %d", len(c1Frag.Children))
			}
			gotText := extractLineText(c1Frag.Children[0].Fragment)
			wantText := "A very long d…"
			if gotText != wantText {
				t.Errorf("expected ellipsized text %q, got %q", wantText, gotText)
			}
		})
	}
}

func TestTableLayout_ShrinkableTD_MinWidthPolicy(t *testing.T) {
	// Subtest 1: MinWidth(0) makes TD shrinkable even with OverflowVisible.
	t.Run("MinWidthZero_Ellipsizes", func(t *testing.T) {
		c0 := &mockTableCellNode{
			mockNode: mockNode{
				style: &layout.Style{Display: layout.DisplayTableCell, Width: layout.Length(5)},
			},
		}
		c1 := &mockTableCellNode{
			mockNode: mockNode{
				style: &layout.Style{
					Display:      layout.DisplayTableCell,
					Width:        layout.Auto(),
					MinWidth:     layout.Length(0),
					WhiteSpace:   layout.WhiteSpaceNoWrap,
					TextOverflow: layout.TextOverflowEllipsis,
				},
				firstChild: &mockTextNode{
					mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline, WhiteSpace: layout.WhiteSpaceNoWrap}},
					data:     "1234567890ABCDEFGHIJ",
				},
			},
		}
		row := tableRow(c0, c1)
		table := &mockNode{style: &layout.Style{Display: layout.DisplayTable, Width: layout.Percent(100)}, firstChild: row}

		space := layout.NewConstraintSpaceBuilder(layout.Sz(15, 10)).
			SetContainerSpace(layout.Sz(15, 10)).
			SetIsFixedInlineSize(true).
			ToConstraintSpace()
		frag := (&layout.TableAlgorithm{}).Layout(testCellContext(), table, space)

		if frag.Size.Width != 15 {
			t.Fatalf("expected table width 15, got %d", frag.Size.Width)
		}
		c1Frag := frag.Children[0].Fragment.Children[0].Fragment.Children[1].Fragment
		if c1Frag.Size.Width != 10 {
			t.Fatalf("expected col 1 width 10, got %d", c1Frag.Size.Width)
		}
		if got := extractLineText(c1Frag.Children[0].Fragment); got != "123456789…" {
			t.Errorf("expected %q, got %q", "123456789…", got)
		}
	})

	// Subtest 2: Explicit MinWidth(10) prevents shrinking below 10.
	t.Run("MinWidthFloor_Respected", func(t *testing.T) {
		c0 := &mockTableCellNode{
			mockNode: mockNode{
				style: &layout.Style{Display: layout.DisplayTableCell, Width: layout.Length(8)},
			},
		}
		c1 := &mockTableCellNode{
			mockNode: mockNode{
				style: &layout.Style{
					Display:      layout.DisplayTableCell,
					Width:        layout.Auto(),
					MinWidth:     layout.Length(10),
					WhiteSpace:   layout.WhiteSpaceNoWrap,
					OverflowX:    layout.OverflowHidden,
					TextOverflow: layout.TextOverflowEllipsis,
				},
				firstChild: &mockTextNode{
					mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline, WhiteSpace: layout.WhiteSpaceNoWrap}},
					data:     "1234567890ABCDEFGHIJ",
				},
			},
		}
		row := tableRow(c0, c1)
		table := &mockNode{style: &layout.Style{Display: layout.DisplayTable, Width: layout.Percent(100)}, firstChild: row}

		space := layout.NewConstraintSpaceBuilder(layout.Sz(12, 10)).
			SetContainerSpace(layout.Sz(12, 10)).
			SetIsFixedInlineSize(true).
			ToConstraintSpace()
		frag := (&layout.TableAlgorithm{}).Layout(testCellContext(), table, space)

		// Minimum table width is 8 + 10 = 18.
		if frag.Size.Width != 18 {
			t.Fatalf("expected table width floored at 18, got %d", frag.Size.Width)
		}
		c1Frag := frag.Children[0].Fragment.Children[0].Fragment.Children[1].Fragment
		if c1Frag.Size.Width != 10 {
			t.Errorf("expected col 1 floored at MinWidth 10, got %d", c1Frag.Size.Width)
		}
	})
}

func TestTableLayout_ShrinkableTD_BordersAndPadding(t *testing.T) {
	// Col 0: "ID" with SingleBorder -> width 4 (2 + 2 borders).
	c0 := &mockTableCellNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:     layout.DisplayTableCell,
				BorderWidth: uniformEdges(1),
			},
			firstChild: &mockTextNode{
				mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline, WhiteSpace: layout.WhiteSpaceNoWrap}},
				data:     "ID",
			},
		},
	}
	// Col 1: SingleBorder + Padding(Left:1, Right:1) -> chromeWidth=4.
	c1 := &mockTableCellNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:      layout.DisplayTableCell,
				BorderWidth:  uniformEdges(1),
				Padding:      layout.Edges{Left: 1, Right: 1},
				WhiteSpace:   layout.WhiteSpaceNoWrap,
				OverflowX:    layout.OverflowHidden,
				TextOverflow: layout.TextOverflowEllipsis,
			},
			firstChild: &mockTextNode{
				mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline, WhiteSpace: layout.WhiteSpaceNoWrap}},
				data:     "Very long description text",
			},
		},
	}

	row := tableRow(c0, c1)
	table := &mockNode{
		style: &layout.Style{
			Display:        layout.DisplayTable,
			Width:          layout.Percent(100),
			BorderWidth:    uniformEdges(1),
			BorderCollapse: layout.BorderCollapse,
		},
		firstChild: row,
	}

	// Table width 20:
	// LeftEdgeOverlap=true, RightEdgeOverlap=true, ColJunctionOverlap[0]=true.
	// col0 width = 4, col1 width = 17 (since 4 + 17 - 1 junction = 20).
	// col1 contentWidth = 17 - 4 (border+padding) = 13 -> "Very long de…".
	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).
		SetContainerSpace(layout.Sz(20, 10)).
		SetIsFixedInlineSize(true).
		ToConstraintSpace()
	frag := (&layout.TableAlgorithm{}).Layout(testCellContext(), table, space)

	if frag.Size.Width != 20 {
		t.Fatalf("expected table width 20, got %d", frag.Size.Width)
	}

	rowFrag := frag.Children[0].Fragment.Children[0].Fragment
	c0Link := rowFrag.Children[0]
	c1Link := rowFrag.Children[1]

	if c0Link.Fragment.Size.Width != 4 {
		t.Errorf("expected col 0 width 4, got %d", c0Link.Fragment.Size.Width)
	}
	if c1Link.Offset.X != 3 {
		t.Errorf("expected col 1 X offset 3 (border collapse), got %d", c1Link.Offset.X)
	}
	if c1Link.Fragment.Size.Width != 17 {
		t.Errorf("expected col 1 width 17, got %d", c1Link.Fragment.Size.Width)
	}
	if got := extractLineText(c1Link.Fragment.Children[0].Fragment); got != "Very long de…" {
		t.Errorf("expected ellipsized text %q, got %q", "Very long de…", got)
	}
}

func TestTableLayout_ShrinkableTD_ColSpan(t *testing.T) {
	c11 := &mockTableCellNode{
		mockNode: mockNode{
			style: &layout.Style{Display: layout.DisplayTableCell, Width: layout.Length(6), BorderWidth: uniformEdges(1)},
		},
	}
	c12 := &mockTableCellNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:      layout.DisplayTableCell,
				BorderWidth:  uniformEdges(1),
				WhiteSpace:   layout.WhiteSpaceNoWrap,
				OverflowX:    layout.OverflowHidden,
				TextOverflow: layout.TextOverflowEllipsis,
			},
			firstChild: &mockTextNode{
				mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline, WhiteSpace: layout.WhiteSpaceNoWrap}},
				data:     "Long column two",
			},
		},
	}
	row1 := tableRow(c11, c12)

	spanCell := &mockTableCellNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:      layout.DisplayTableCell,
				BorderWidth:  uniformEdges(1),
				WhiteSpace:   layout.WhiteSpaceNoWrap,
				OverflowX:    layout.OverflowHidden,
				TextOverflow: layout.TextOverflowEllipsis,
			},
			firstChild: &mockTextNode{
				mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline, WhiteSpace: layout.WhiteSpaceNoWrap}},
				data:     "A very long spanning footer that must also shrink",
			},
		},
		colSpan: 2,
	}
	row2 := &mockNode{style: &layout.Style{Display: layout.DisplayTableRow}, firstChild: spanCell}

	table := &mockNode{
		style:      &layout.Style{Display: layout.DisplayTable, Width: layout.Percent(100), BorderCollapse: layout.BorderCollapse},
		firstChild: linkSiblings(row1, row2),
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(20, 10)).
		SetContainerSpace(layout.Sz(20, 10)).
		SetIsFixedInlineSize(true).
		ToConstraintSpace()
	frag := (&layout.TableAlgorithm{}).Layout(testCellContext(), table, space)

	if frag.Size.Width != 20 {
		t.Fatalf("expected table width 20, got %d", frag.Size.Width)
	}
	spanFrag := frag.Children[0].Fragment.Children[1].Fragment.Children[0].Fragment
	if spanFrag.Size.Width != 20 {
		t.Fatalf("expected spanning cell width 20, got %d", spanFrag.Size.Width)
	}
	// Inner width is 20 - 2 (borders) = 18 -> 17 chars + "…".
	if got := extractLineText(spanFrag.Children[0].Fragment); got != "A very long spann…" {
		t.Errorf("expected ellipsized spanning text %q, got %q", "A very long spann…", got)
	}
}

func TestTableLayout_RowSpan_ColSpan_BorderCollapse(t *testing.T) {
	borderedCell := func(label string, colSpan, rowSpan int) *mockTableCellNode {
		return tableTextCell(label, colSpan, rowSpan, &layout.Style{
			Display:     layout.DisplayTableCell,
			BorderWidth: uniformEdges(1),
		})
	}

	queueCell := borderedCell("Queue", 2, 1)
	releaseCell := borderedCell("Release", 1, 2)
	buildCell := borderedCell("Build", 1, 1)
	publishCell := borderedCell("Publish", 1, 1)

	row0 := tableRow(queueCell)
	row1 := tableRow(releaseCell, buildCell)
	row2 := tableRow(publishCell)
	tbody := &mockNode{
		style:      &layout.Style{Display: layout.DisplayTableRowGroup},
		firstChild: linkSiblings(row0, row1, row2),
	}
	table := &mockNode{
		style: &layout.Style{
			Display:        layout.DisplayTable,
			Width:          layout.Auto(),
			BorderCollapse: layout.BorderCollapse,
		},
		firstChild: tbody,
	}

	frag := layoutTestTable(table)

	// Col 0 ("Release" + borders) = 9, Col 1 ("Publish" + borders) = 9.
	// With 1 collapsed junction: table width = 9 + 9 - 1 = 17.
	if frag.Size.Width != 17 {
		t.Fatalf("expected table width 17, got %d", frag.Size.Width)
	}
	// Row 0 (3) + Row 1 (3, -1 overlap) + Row 2 (3, -1 overlap) = 7.
	if frag.Size.Height != 7 {
		t.Fatalf("expected table height 7, got %d", frag.Size.Height)
	}

	tbodyFrag := frag.Children[0].Fragment
	r0 := tbodyFrag.Children[0]
	r1 := tbodyFrag.Children[1]
	r2 := tbodyFrag.Children[2]

	queueLink := r0.Fragment.Children[0]
	buildLink := r1.Fragment.Children[0]
	publishLink := r2.Fragment.Children[0]
	releaseLink := tbodyFrag.Children[3]

	if queueLink.Fragment.Size.Width != 17 {
		t.Errorf("expected Queue width 17, got %d", queueLink.Fragment.Size.Width)
	}
	if publishLink.Offset.X != buildLink.Offset.X {
		t.Errorf("expected Publish.X (%d) == Build.X (%d)", publishLink.Offset.X, buildLink.Offset.X)
	}
	if publishLink.Fragment.Size.Width != buildLink.Fragment.Size.Width {
		t.Errorf("expected Publish.Width (%d) == Build.Width (%d)", publishLink.Fragment.Size.Width, buildLink.Fragment.Size.Width)
	}
	// Release starts at row 1 (Y=2) and must span to bottom of row 2 (Y=4+3=7) -> height 5.
	if releaseLink.Fragment.Size.Height != 5 {
		t.Errorf("expected Release height 5 (spanning rows 1..2 with collapse), got %d", releaseLink.Fragment.Size.Height)
	}
	releaseBottom := releaseLink.Offset.Y + releaseLink.Fragment.Size.Height
	publishBottom := r2.Offset.Y + publishLink.Offset.Y + publishLink.Fragment.Size.Height
	if releaseBottom != publishBottom {
		t.Errorf("expected Release bottom (%d) == Publish bottom (%d)", releaseBottom, publishBottom)
	}
}

func TestTableLayout_RowSpan_TallCellDistributesExtraHeight(t *testing.T) {
	// RowSpan=2 cell with 4 lines -> natural height 6 (4 + 2 borders).
	// Spanned rows (Build=3, Publish=3, -1 collapse = 5) need +1 extra height on the last spanned row.
	releaseCell := &mockTableCellNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:     layout.DisplayTableCell,
				Width:       layout.Length(6),
				BorderWidth: uniformEdges(1),
			},
			firstChild: &mockTextNode{
				mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline}},
				data:     "L1\nL2\nL3\nL4",
			},
		},
		colSpan: 1,
		rowSpan: 2,
	}
	buildCell := &mockTableCellNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:     layout.DisplayTableCell,
				BorderWidth: uniformEdges(1),
			},
			firstChild: &mockTextNode{
				mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline}},
				data:     "Build",
			},
		},
		colSpan: 1,
		rowSpan: 1,
	}
	publishCell := &mockTableCellNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:     layout.DisplayTableCell,
				BorderWidth: uniformEdges(1),
			},
			firstChild: &mockTextNode{
				mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline}},
				data:     "Publish",
			},
		},
		colSpan: 1,
		rowSpan: 1,
	}

	row0 := tableRow(releaseCell, buildCell)
	row1 := tableRow(publishCell)
	table := &mockNode{
		style:      &layout.Style{Display: layout.DisplayTable, Width: layout.Auto(), BorderCollapse: layout.BorderCollapse},
		firstChild: linkSiblings(row0, row1),
	}

	frag := layoutTestTable(table)

	// Table height must accommodate all 4 lines + 2 borders = 6.
	if frag.Size.Height != 6 {
		t.Fatalf("expected table height 6, got %d", frag.Size.Height)
	}

	tbodyFrag := frag.Children[0].Fragment
	r0 := tbodyFrag.Children[0]
	r1 := tbodyFrag.Children[1]

	buildFrag := r0.Fragment.Children[0].Fragment
	publishFrag := r1.Fragment.Children[0].Fragment
	releaseLink := tbodyFrag.Children[2]
	releaseFrag := releaseLink.Fragment

	if buildFrag.Size.Height != 3 {
		t.Errorf("expected Build height 3 (not bloated by Release), got %d", buildFrag.Size.Height)
	}
	if publishFrag.Size.Height != 4 {
		t.Errorf("expected Publish height 4 (absorbed +1 extra height), got %d", publishFrag.Size.Height)
	}
	if releaseFrag.Size.Height != 6 {
		t.Errorf("expected Release height 6, got %d", releaseFrag.Size.Height)
	}
	if releaseLink.Offset.Y+releaseFrag.Size.Height != r1.Offset.Y+publishFrag.Size.Height {
		t.Errorf("expected Release bottom (%d) == Publish bottom (%d)",
			releaseLink.Offset.Y+releaseFrag.Size.Height, r1.Offset.Y+publishFrag.Size.Height)
	}
}

func TestTableLayout_RowSpan_RightNeighborJunctionOverlap(t *testing.T) {
	// Row 0: Left (RowSpan=2, bordered) + Right0 (NO left border).
	// Row 1: Right1 (WITH left border) -> overlaps Left's right border at col 0|1!
	left := &mockTableCellNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:     layout.DisplayTableCell,
				Width:       layout.Length(6),
				BorderWidth: uniformEdges(1),
			},
		},
		colSpan: 1,
		rowSpan: 2,
	}
	right0 := &mockTableCellNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display: layout.DisplayTableCell,
				Width:   layout.Length(6),
			},
		},
		colSpan: 1,
		rowSpan: 1,
	}
	right1 := &mockTableCellNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:     layout.DisplayTableCell,
				Width:       layout.Length(6),
				BorderWidth: uniformEdges(1),
			},
		},
		colSpan: 1,
		rowSpan: 1,
	}

	row0 := tableRow(left, right0)
	row1 := tableRow(right1)
	table := &mockNode{style: &layout.Style{Display: layout.DisplayTable, Width: layout.Auto(), BorderCollapse: layout.BorderCollapse}, firstChild: linkSiblings(row0, row1)}

	frag := layoutTestTable(table)

	// Because Left's right border touches Right1's left border in row 1, junction 0 collapses: 6 + 6 - 1 = 11.
	if frag.Size.Width != 11 {
		t.Fatalf("expected collapsed table width 11, got %d", frag.Size.Width)
	}
	tbodyFrag := frag.Children[0].Fragment
	r0 := tbodyFrag.Children[0].Fragment
	r1 := tbodyFrag.Children[1].Fragment
	leftLink := tbodyFrag.Children[2]
	if leftLink.Offset.X != 0 || leftLink.Fragment.Size.Width != 6 {
		t.Errorf("expected left at X=0 width=6, got X=%d width=%d", leftLink.Offset.X, leftLink.Fragment.Size.Width)
	}
	// Right0 has no left border, so it must start at X=6 (not 5) to avoid overwriting Left's right border.
	if r0.Children[0].Offset.X != 6 || r0.Children[0].Fragment.Size.Width != 5 {
		t.Errorf("expected right0 at X=6 width=5, got X=%d width=%d", r0.Children[0].Offset.X, r0.Children[0].Fragment.Size.Width)
	}
	if r1.Children[0].Offset.X != 5 || r1.Children[0].Fragment.Size.Width != 6 {
		t.Errorf("expected right1 at X=5 width=6, got X=%d width=%d", r1.Children[0].Offset.X, r1.Children[0].Fragment.Size.Width)
	}
}

func TestTableLayout_RowSpan_SiblingStretch(t *testing.T) {
	shortCell := &mockTableCellNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:     layout.DisplayTableCell,
				Width:       layout.Length(6),
				BorderWidth: uniformEdges(1),
			},
			firstChild: &mockTextNode{
				mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline}},
				data:     "A",
			},
		},
	}
	tallCell := &mockTableCellNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:     layout.DisplayTableCell,
				Width:       layout.Length(6),
				BorderWidth: uniformEdges(1),
			},
			firstChild: &mockTextNode{
				mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline}},
				data:     "X\nY",
			},
		},
	}

	row := tableRow(shortCell, tallCell)
	table := &mockNode{style: &layout.Style{Display: layout.DisplayTable, Width: layout.Auto()}, firstChild: row}

	frag := layoutTestTable(table)

	rowFrag := frag.Children[0].Fragment.Children[0].Fragment
	if rowFrag.Children[0].Fragment.Size.Height != 4 {
		t.Errorf("expected short sibling cell to stretch to height 4, got %d", rowFrag.Children[0].Fragment.Size.Height)
	}
	if rowFrag.Children[1].Fragment.Size.Height != 4 {
		t.Errorf("expected tall sibling cell height 4, got %d", rowFrag.Children[1].Fragment.Size.Height)
	}
}

func TestTableLayout_RowSpan_MiddleColAndOverlappingSpans(t *testing.T) {
	cell := func(label string, colSpan, rowSpan int) *mockTableCellNode {
		return tableTextCell(label, colSpan, rowSpan, &layout.Style{
			Display:     layout.DisplayTableCell,
			Width:       layout.Length(5),
			BorderWidth: uniformEdges(1),
		})
	}

	// 3-column table with RowSpan=2 in col 0 (rows 0..1) and RowSpan=2 in col 1 (rows 1..2):
	// Row 0: A(span2), B, C
	// Row 1: D(span2, at col 1), E(at col 2)
	// Row 2: F(at col 0), G(at col 2)
	a := cell("A", 1, 2)
	b := cell("B", 1, 1)
	c := cell("C", 1, 1)
	d := cell("D", 1, 2)
	e := cell("E", 1, 1)
	f := cell("F", 1, 1)
	g := cell("G", 1, 1)

	r0 := tableRow(a, b, c)
	r1 := tableRow(d, e)
	r2 := tableRow(f, g)
	table := &mockNode{
		style:      &layout.Style{Display: layout.DisplayTable, Width: layout.Auto(), BorderCollapse: layout.BorderCollapse},
		firstChild: linkSiblings(r0, r1, r2),
	}

	frag := layoutTestTable(table)

	// 3 cols of width 5 with 2 collapsed junctions = 15 - 2 = 13.
	if frag.Size.Width != 13 {
		t.Fatalf("expected table width 13, got %d", frag.Size.Width)
	}
	// 3 rows of height 3 with 2 collapsed row junctions = 9 - 2 = 7.
	if frag.Size.Height != 7 {
		t.Fatalf("expected table height 7, got %d", frag.Size.Height)
	}

	tbodyFrag := frag.Children[0].Fragment
	r0Frag := tbodyFrag.Children[0].Fragment
	r1Frag := tbodyFrag.Children[1].Fragment
	r2Frag := tbodyFrag.Children[2].Fragment
	aLink := tbodyFrag.Children[3]
	dLink := tbodyFrag.Children[4]

	// Col 0 = 0, Col 1 = 4, Col 2 = 8.
	if aLink.Offset.X != 0 || r0Frag.Children[0].Offset.X != 4 || r0Frag.Children[1].Offset.X != 8 {
		t.Errorf("row 0 X offsets expected [0,4,8], got [%d,%d,%d]",
			aLink.Offset.X, r0Frag.Children[0].Offset.X, r0Frag.Children[1].Offset.X)
	}
	if dLink.Offset.X != 4 || r1Frag.Children[0].Offset.X != 8 {
		t.Errorf("row 1 X offsets expected [4,8], got [%d,%d]",
			dLink.Offset.X, r1Frag.Children[0].Offset.X)
	}
	if r2Frag.Children[0].Offset.X != 0 || r2Frag.Children[1].Offset.X != 8 {
		t.Errorf("row 2 X offsets expected [0,8], got [%d,%d]",
			r2Frag.Children[0].Offset.X, r2Frag.Children[1].Offset.X)
	}

	// Both A (rows 0..1) and D (rows 1..2) must span height 5.
	if aLink.Fragment.Size.Height != 5 {
		t.Errorf("expected A height 5, got %d", aLink.Fragment.Size.Height)
	}
	if dLink.Fragment.Size.Height != 5 {
		t.Errorf("expected D height 5, got %d", dLink.Fragment.Size.Height)
	}
}

func TestTableLayout_RowSpan_ClampedToSectionRows(t *testing.T) {
	cell := func(label string, rowSpan int) *mockTableCellNode {
		return tableTextCell(label, 1, rowSpan, &layout.Style{
			Display:     layout.DisplayTableCell,
			Width:       layout.Length(5),
			BorderWidth: uniformEdges(1),
		})
	}

	r0 := &mockNode{style: &layout.Style{Display: layout.DisplayTableRow}, firstChild: linkSiblings(cell("A", 1), cell("B", 1))}
	r1 := &mockNode{style: &layout.Style{Display: layout.DisplayTableRow}, firstChild: linkSiblings(cell("C", 5), cell("D", 1))}
	tbody := &mockNode{style: &layout.Style{Display: layout.DisplayTableRowGroup}, firstChild: linkSiblings(r0, r1)}
	table := &mockNode{style: &layout.Style{Display: layout.DisplayTable, Width: layout.Auto(), BorderCollapse: layout.BorderCollapse}, firstChild: tbody}

	frag := layoutTestTable(table)

	// Two 3-tall bordered rows with 1 collapsed row junction = 5.
	if frag.Size.Height != 5 {
		t.Fatalf("expected table height 5, got %d", frag.Size.Height)
	}
	tbodyFrag := frag.Children[0].Fragment
	r1Frag := tbodyFrag.Children[1].Fragment
	if len(r1Frag.Children) != 2 {
		t.Fatalf("expected clamped RowSpan=5 cell on last row to stay inside row 1, got %d children", len(r1Frag.Children))
	}
	if r1Frag.Children[0].Fragment.Size.Height != 3 {
		t.Errorf("expected clamped cell C height 3, got %d", r1Frag.Children[0].Fragment.Size.Height)
	}
}

func TestTableLayout_SectionRealignsWhenSiblingSectionChangesColWidths(t *testing.T) {
	makeCell := func(label string) *mockNode {
		return &mockNode{
			style: &layout.Style{
				Display:     layout.DisplayTableCell,
				BorderWidth: uniformEdges(1),
			},
			firstChild: &mockTextNode{
				mockNode: mockNode{
					style: &layout.Style{Display: layout.DisplayInline},
				},
				data: label,
			},
		}
	}

	makeRow := func(service, status, latency string) *mockNode {
		c0 := makeCell(service)
		c1 := makeCell(status)
		c2 := makeCell(latency)
		c0.nextSibling = c1
		c1.nextSibling = c2
		return &mockNode{
			style:      &layout.Style{Display: layout.DisplayTableRow},
			firstChild: c0,
		}
	}

	gateway := makeRow("Gateway", "● Healthy", "12 ms")
	worker := makeRow("Worker", "▲ Degraded", "88 ms")
	cache := makeRow("Cache", "● Healthy", "4 ms")
	gateway.nextSibling = worker
	worker.nextSibling = cache

	body := &mockNode{
		style:      &layout.Style{Display: layout.DisplayTableRowGroup},
		firstChild: gateway,
	}
	head := &mockNode{
		style:       &layout.Style{Display: layout.DisplayTableHeaderGroup},
		firstChild:  makeRow("SERVICE", "STATUS", "LATENCY"),
		nextSibling: body,
	}
	table := &mockNode{
		style: &layout.Style{
			Display:        layout.DisplayTable,
			Width:          layout.Length(40),
			BorderCollapse: layout.BorderCollapse,
		},
		firstChild: head,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(40, 20)).ToConstraintSpace()
	algo := &layout.TableAlgorithm{}

	// Initial layout caches THead at the wider column widths (including "▲ Degraded").
	algo.Layout(testCellContext(), table, space)

	// Remove Worker from TBody while leaving THead clean, then re-layout.
	gateway.nextSibling = cache
	body.dirty = true
	body.cachedFragment = nil
	table.dirty = true
	table.cachedFragment = nil

	frag := algo.Layout(testCellContext(), table, space)

	headerCells := frag.Children[0].Fragment.Children[0].Fragment.Children
	bodyRows := frag.Children[1].Fragment.Children
	for rowIdx, bodyRow := range bodyRows {
		bodyCells := bodyRow.Fragment.Children
		if len(headerCells) != 3 || len(bodyCells) != 3 {
			t.Fatalf(
				"row %d: want 3 columns, got header=%d body=%d",
				rowIdx,
				len(headerCells),
				len(bodyCells),
			)
		}

		for col, h := range headerCells {
			b := bodyCells[col]
			if h.Offset.X != b.Offset.X || h.Fragment.Size.Width != b.Fragment.Size.Width {
				t.Errorf(
					"row %d col %d: header=(x=%d, w=%d), body=(x=%d, w=%d)",
					rowIdx,
					col,
					h.Offset.X,
					h.Fragment.Size.Width,
					b.Offset.X,
					b.Fragment.Size.Width,
				)
			}
		}
	}
}

func TestTableLayout_RowSpan_MultiSectionIsolation_CachedTHead(t *testing.T) {
	cell := func(label string, rowSpan int) *mockTableCellNode {
		return tableTextCell(label, 1, rowSpan, &layout.Style{
			Display:     layout.DisplayTableCell,
			Width:       layout.Length(6),
			BorderWidth: uniformEdges(1),
		})
	}

	h0 := cell("H0", 4)
	h1 := cell("H1", 1)
	headRow := tableRow(h0, h1)
	thead := &mockNode{style: &layout.Style{Display: layout.DisplayTableHeaderGroup}, firstChild: headRow}

	b0 := cell("B0", 1)
	b1 := cell("B1", 1)
	bodyRow := tableRow(b0, b1)
	tbody := &mockNode{style: &layout.Style{Display: layout.DisplayTableRowGroup}, firstChild: bodyRow}

	table := &mockNode{style: &layout.Style{Display: layout.DisplayTable, Width: layout.Auto(), BorderCollapse: layout.BorderCollapse}, firstChild: linkSiblings(thead, tbody)}
	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 100)).ToConstraintSpace()

	algo := &layout.TableAlgorithm{}
	frag1 := algo.Layout(testCellContext(), table, space)
	if frag1.Size.Height != 5 {
		t.Fatalf("frame 1 expected table height 5, got %d", frag1.Size.Height)
	}
	// TBody's first cell must start at col 0 (X=0), NOT pushed to col 1 by THead's RowSpan=4.
	tbodyFrag1 := frag1.Children[1].Fragment
	if tbodyFrag1.Children[0].Fragment.Children[0].Offset.X != 0 {
		t.Fatalf("frame 1 expected B0 at X=0, got %d", tbodyFrag1.Children[0].Fragment.Children[0].Offset.X)
	}

	// Simulate dirty TBody while THead remains cached.
	b0.firstChild.(*mockTextNode).data = "B0\nL2"
	b0.firstChild.(*mockTextNode).cachedFragment = nil
	b0.firstChild.(*mockTextNode).minMaxValid = false
	b0.firstChild.(*mockTextNode).blockSizeValid = false
	b0.cachedFragment = nil
	b0.minMaxValid = false
	b0.blockSizeValid = false
	bodyRow.cachedFragment = nil
	tbody.cachedFragment = nil
	table.cachedFragment = nil
	table.minMaxValid = false

	frag2 := algo.Layout(testCellContext(), table, space)
	if frag2.Size.Height != 6 {
		t.Fatalf("frame 2 expected table height 6, got %d", frag2.Size.Height)
	}
	tbodyFrag2 := frag2.Children[1].Fragment
	// TBody must still collapse its top border with cached THead's bottom border (offset Y = -1 inside tbody).
	if tbodyFrag2.Children[0].Offset.Y != -1 {
		t.Errorf("frame 2 expected tbody row 0 Y offset -1 (collapsed with cached thead), got %d", tbodyFrag2.Children[0].Offset.Y)
	}
	if tbodyFrag2.Children[0].Fragment.Children[0].Offset.X != 0 {
		t.Errorf("frame 2 expected B0 at X=0, got %d", tbodyFrag2.Children[0].Fragment.Children[0].Offset.X)
	}
}

func TestTableLayout_RowSpan_ZeroHeightPrevRowNoNegativeShift(t *testing.T) {
	// Empty bordered row 0 (height 0) followed by bordered row 1 (height 3) must not shift row 1 to Y=-1.
	c1 := &mockTableCellNode{
		mockNode: mockNode{
			style: &layout.Style{
				Display:     layout.DisplayTableCell,
				Width:       layout.Length(5),
				BorderWidth: uniformEdges(1),
			},
			firstChild: &mockTextNode{
				mockNode: mockNode{style: &layout.Style{Display: layout.DisplayInline}},
				data:     "C",
			},
		},
	}
	r0 := &mockNode{style: &layout.Style{Display: layout.DisplayTableRow, BorderWidth: uniformEdges(1)}}
	r1 := &mockNode{style: &layout.Style{Display: layout.DisplayTableRow}, firstChild: c1}
	tbody := &mockNode{style: &layout.Style{Display: layout.DisplayTableRowGroup}, firstChild: linkSiblings(r0, r1)}
	table := &mockNode{style: &layout.Style{Display: layout.DisplayTable, Width: layout.Auto(), BorderCollapse: layout.BorderCollapse}, firstChild: tbody}

	frag := layoutTestTable(table)

	tbodyFrag := frag.Children[0].Fragment
	if tbodyFrag.Children[1].Offset.Y < 0 {
		t.Errorf("expected row 1 Offset.Y >= 0 when previous row height is 0, got %d", tbodyFrag.Children[1].Offset.Y)
	}
	if frag.Size.Height != 3 {
		t.Errorf("expected table height 3, got %d", frag.Size.Height)
	}
}

func TestTableLayout_RowSpan_BorderlessMergedEdgeFlags(t *testing.T) {
	borderlessCell := func(label string, rowSpan int) *mockTableCellNode {
		return tableTextCell(label, 1, rowSpan, &layout.Style{
			Display: layout.DisplayTableCell,
			Width:   layout.Length(6),
		})
	}
	borderedCell := func(label string) *mockTableCellNode {
		return tableTextCell(label, 1, 1, &layout.Style{
			Display:     layout.DisplayTableCell,
			Width:       layout.Length(6),
			BorderWidth: uniformEdges(1),
		})
	}

	// Row 0: borderless Span(rs=2), borderless R0
	// Row 1: bordered R1 (occupies col 1; col 0 occupied by Span)
	// Row 2: bordered C0, bordered C1 (establishes ColJunctionOverlap[0] = true)
	spanCell := borderlessCell("LS", 2)
	r0 := &mockNode{style: &layout.Style{Display: layout.DisplayTableRow}, firstChild: linkSiblings(spanCell, borderlessCell("R0", 1))}
	r1 := &mockNode{style: &layout.Style{Display: layout.DisplayTableRow}, firstChild: borderedCell("R1")}
	r2 := &mockNode{style: &layout.Style{Display: layout.DisplayTableRow}, firstChild: linkSiblings(borderedCell("C0"), borderedCell("C1"))}
	table := &mockNode{style: &layout.Style{Display: layout.DisplayTable, Width: layout.Auto(), BorderCollapse: layout.BorderCollapse}, firstChild: linkSiblings(r0, r1, r2)}

	frag := layoutTestTable(table)

	if frag.Size.Width != 11 {
		t.Fatalf("expected collapsed table width 11, got %d", frag.Size.Width)
	}

	tbodyFrag := frag.Children[0].Fragment
	r1Frag := tbodyFrag.Children[1].Fragment
	spanLink := tbodyFrag.Children[3]
	if spanLink.Offset.X != 0 || spanLink.Fragment.Size.Width != 5 {
		t.Errorf("expected borderless RowSpan cell at X=0 width=5 (yielding col 5 to R1's left border), got X=%d width=%d",
			spanLink.Offset.X, spanLink.Fragment.Size.Width)
	}
	if r1Frag.Children[0].Offset.X != 5 || r1Frag.Children[0].Fragment.Size.Width != 6 {
		t.Errorf("expected R1 at X=5 width=6, got X=%d width=%d",
			r1Frag.Children[0].Offset.X, r1Frag.Children[0].Fragment.Size.Width)
	}
}

func TestTableLayout_RowSpan_StaggeredZeroHeightSpanOnlyRow(t *testing.T) {
	cell := func(label string, rowSpan int) *mockTableCellNode {
		return tableTextCell(label, 1, rowSpan, &layout.Style{
			Display:     layout.DisplayTableCell,
			Width:       layout.Length(5),
			BorderWidth: uniformEdges(1),
		})
	}

	// Row 0: A(rs=2, h=3) + B1\nB2(rs=1, h=4)
	// Row 1: C(rs=2, h=3)
	// Row 2: D(rs=1, h=3)
	r0 := &mockNode{style: &layout.Style{Display: layout.DisplayTableRow}, firstChild: linkSiblings(cell("A", 2), cell("B1\nB2", 1))}
	r1 := &mockNode{style: &layout.Style{Display: layout.DisplayTableRow}, firstChild: cell("C", 2)}
	r2 := &mockNode{style: &layout.Style{Display: layout.DisplayTableRow}, firstChild: cell("D", 1)}
	table := &mockNode{style: &layout.Style{Display: layout.DisplayTable, Width: layout.Auto(), BorderCollapse: layout.BorderCollapse}, firstChild: linkSiblings(r0, r1, r2)}

	frag := layoutTestTable(table)

	if frag.Size.Height != 6 {
		t.Fatalf("expected staggered RowSpan table height 6, got %d", frag.Size.Height)
	}

	tbodyFrag := frag.Children[0].Fragment
	r2Link := tbodyFrag.Children[2]
	aLink := tbodyFrag.Children[3]
	cLink := tbodyFrag.Children[4]

	if aLink.Offset.Y != 0 || aLink.Fragment.Size.Height != 4 {
		t.Errorf("expected A at Y=0 height=4, got Y=%d height=%d", aLink.Offset.Y, aLink.Fragment.Size.Height)
	}
	if cLink.Offset.Y != 3 || cLink.Fragment.Size.Height != 3 {
		t.Errorf("expected C at Y=3 height=3, got Y=%d height=%d", cLink.Offset.Y, cLink.Fragment.Size.Height)
	}
	if r2Link.Offset.Y != 3 || r2Link.Fragment.Size.Height != 3 {
		t.Errorf("expected row 2 (D) at Y=3 height=3, got Y=%d height=%d", r2Link.Offset.Y, r2Link.Fragment.Size.Height)
	}
}

func TestTableLayout_RowSpan_EmptyBorderedRows(t *testing.T) {
	cases := []struct {
		name          string
		emptyRowFirst bool
		withEmptyCell bool
		borderedTable bool
		wantHeight    layout.Unit
	}{
		{
			name:       "TrailingEmptyBorderedRow",
			wantHeight: 3,
		},
		{
			name:          "TrailingBorderedRowWithEmptyBorderlessCell",
			withEmptyCell: true,
			wantHeight:    3,
		},
		{
			name:          "LeadingEmptyBorderedRowInsideBorderedTable",
			emptyRowFirst: true,
			borderedTable: true,
			wantHeight:    4,
		},
		{
			name:          "LeadingBorderedRowWithEmptyBorderlessCellInsideBorderedTable",
			emptyRowFirst: true,
			withEmptyCell: true,
			borderedTable: true,
			wantHeight:    4,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			border := uniformEdges(1)
			populatedRow := tableRow(tableTextCell("A", 1, 1, &layout.Style{
				Display:     layout.DisplayTableCell,
				Width:       layout.Length(5),
				BorderWidth: border,
			}))
			emptyRow := tableRow()
			emptyRow.style.BorderWidth = border
			if tc.withEmptyCell {
				emptyRow.firstChild = &mockTableCellNode{
					mockNode: mockNode{style: &layout.Style{
						Display: layout.DisplayTableCell,
						Width:   layout.Length(5),
					}},
					colSpan: 1,
					rowSpan: 1,
				}
			}
			first, second := populatedRow, emptyRow
			if tc.emptyRowFirst {
				first, second = emptyRow, populatedRow
			}
			table := &mockNode{
				style: &layout.Style{
					Display:        layout.DisplayTable,
					Width:          layout.Auto(),
					BorderCollapse: layout.BorderCollapse,
				},
				firstChild: linkSiblings(first, second),
			}
			if tc.borderedTable {
				table.style.BorderWidth = border
			}

			frag := layoutTestTable(table)
			if frag.Size.Height != tc.wantHeight {
				t.Errorf("table height = %d, want %d", frag.Size.Height, tc.wantHeight)
			}
			if tc.emptyRowFirst {
				if len(frag.Children) == 0 || len(frag.Children[0].Fragment.Children) < 2 {
					t.Fatal("missing populated row in table fragment")
				}
				if y := frag.Children[0].Fragment.Children[1].Offset.Y; y < 0 {
					t.Errorf("populated row Y offset = %d, want >= 0", y)
				}
			}
		})
	}
}

type lazyCachedCellShaper struct {
	runs map[string]layout.ShapedRun
}

var _ layout.TextShaper = (*lazyCachedCellShaper)(nil)

func (s *lazyCachedCellShaper) ShapeRun(source string, node layout.Node) layout.ShapedRun {
	if run, ok := s.runs[source]; ok {
		return run
	}
	run := testCellShaper{}.ShapeRun(source, node)
	if s.runs == nil {
		s.runs = make(map[string]layout.ShapedRun)
	}
	s.runs[source] = run
	return run
}

func cachedTestCellContext() *layout.Context {
	ctx := testCellContext()
	ctx.Shaper = &lazyCachedCellShaper{}
	return ctx
}

func benchmarkTableRows(
	b *testing.B,
	rows []layout.Node,
	space layout.ConstraintSpace,
) {
	table := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayTable,
			Width:   layout.Percent(100),
			Height:  layout.Auto(),
		},
		firstChild: linkSiblings(rows...),
	}

	ctx := cachedTestCellContext()
	algo := layout.GetAlgorithm(table)
	// Warm the shaper cache once so the benchmark isolates layout & line-breaking
	// cost rather than uncached mock shaping (real term/gfx shapers cache runs).
	_ = algo.Layout(ctx, table, space)

	b.ResetTimer()
	for b.Loop() {
		for _, rowNode := range rows {
			rowNode.ClearDirtyLayout()
			rn := rowNode.(*mockNode)
			rn.cachedFragment = nil

			for cellNode := rn.firstChild; cellNode != nil; {
				cellNode.ClearDirtyLayout()
				cn := cellNode.(*mockTableCellNode)
				cn.cachedFragment = nil
				cellNode = cn.nextSibling
			}
		}
		table.ClearDirtyLayout()
		table.cachedFragment = nil

		_ = algo.Layout(ctx, table, space)
	}
}

func BenchmarkTableLayout_50x10(b *testing.B) {
	// Create a 50 rows x 10 columns table
	cellStyle := &layout.Style{
		Display: layout.DisplayTableCell,
		Width:   layout.Length(5),
		Height:  layout.Length(1),
	}

	var rows []layout.Node
	for range 50 {
		var cells []layout.Node
		for range 10 {
			cells = append(cells, &mockTableCellNode{
				mockNode: mockNode{style: cellStyle},
			})
		}
		rows = append(rows, tableRow(cells...))
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(200, 1000)).
		ToConstraintSpace()
	benchmarkTableRows(b, rows, space)
}

func BenchmarkTableLayout_ShrinkableEllipsis_50x4(b *testing.B) {
	fixedCellStyle := &layout.Style{
		Display: layout.DisplayTableCell,
		Width:   layout.Length(6),
	}
	shrinkCellStyle := &layout.Style{
		Display:      layout.DisplayTableCell,
		Width:        layout.Auto(),
		WhiteSpace:   layout.WhiteSpaceNoWrap,
		OverflowX:    layout.OverflowHidden,
		OverflowY:    layout.OverflowHidden,
		TextOverflow: layout.TextOverflowEllipsis,
	}
	inlineTextStyle := &layout.Style{
		Display:    layout.DisplayInline,
		WhiteSpace: layout.WhiteSpaceNoWrap,
	}

	cell := func(label string, cellStyle *layout.Style) *mockTableCellNode {
		text := &mockTextNode{
			mockNode: mockNode{style: inlineTextStyle},
			data:     label,
		}
		return &mockTableCellNode{
			mockNode: mockNode{style: cellStyle, firstChild: text},
		}
	}
	const description = "A very long description column that must shrink and ellipsize"
	var rows []layout.Node
	for range 50 {
		rows = append(rows, tableRow(
			cell("ID-01", fixedCellStyle),
			cell("OK", fixedCellStyle),
			cell(description, shrinkCellStyle),
			cell("120ms", fixedCellStyle),
		))
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(40, 100)).
		SetContainerSpace(layout.Sz(40, 100)).
		SetIsFixedInlineSize(true).
		ToConstraintSpace()

	benchmarkTableRows(b, rows, space)
}

func BenchmarkTableLayoutRowSpan(b *testing.B) {
	borderedStyle := &layout.Style{
		Display:     layout.DisplayTableCell,
		BorderWidth: uniformEdges(1),
	}
	makeCell := func(label string, colSpan, rowSpan int) *mockTableCellNode {
		return tableTextCell(label, colSpan, rowSpan, borderedStyle)
	}

	var rows []*mockNode
	var rowNodes []layout.Node
	var cells []*mockTableCellNode
	for range 20 {
		q := makeCell("Queue", 2, 1)
		r := makeCell("Release", 1, 2)
		bd := makeCell("Build", 1, 1)
		p := makeCell("Publish", 1, 1)
		cells = append(cells, q, r, bd, p)

		r0 := tableRow(q)
		r1 := tableRow(r, bd)
		r2 := tableRow(p)
		rows = append(rows, r0, r1, r2)
		rowNodes = append(rowNodes, r0, r1, r2)
	}

	tbody := &mockNode{
		style:      &layout.Style{Display: layout.DisplayTableRowGroup},
		firstChild: linkSiblings(rowNodes...),
	}
	table := &mockNode{
		style: &layout.Style{
			Display: layout.DisplayTable,
			Width:   layout.Auto(),
		},
		firstChild: tbody,
	}

	space := layout.NewConstraintSpaceBuilder(layout.Sz(100, 500)).
		ToConstraintSpace()
	algo := layout.GetAlgorithm(table)

	reset := func() {
		for _, cn := range cells {
			cn.ClearDirtyLayout()
			cn.cachedFragment = nil
			cn.minMaxValid = false
			cn.blockSizeValid = false
		}
		for _, rn := range rows {
			rn.ClearDirtyLayout()
			rn.cachedFragment = nil
		}
		tbody.ClearDirtyLayout()
		tbody.cachedFragment = nil
		table.ClearDirtyLayout()
		table.cachedFragment = nil
	}

	ctx := cachedTestCellContext()
	_ = algo.Layout(ctx, table, space)
	b.ResetTimer()
	for b.Loop() {
		reset()
		_ = algo.Layout(ctx, table, space)
	}
}

func TestGroupedTableEdges(t *testing.T) {
	for _, mode := range []layout.BorderCollapseMode{layout.BorderSeparate, layout.BorderCollapse} {
		cs := &layout.Style{Display: layout.DisplayTableCell, BorderWidth: uniformEdges(1)}
		cell := func() *mockTableCellNode { return tableTextCell("x", 1, 1, cs) }
		head := tableTextCell("Head", 2, 1, cs)
		span := tableTextCell("Release", 1, 2, cs)
		foot := tableTextCell("Footer", 2, 1, cs)
		tbl := &mockNode{
			style: &layout.Style{
				Display: layout.DisplayTable, BorderCollapse: mode, BorderWidth: uniformEdges(1),
			},
			firstChild: linkSiblings(
				tableRow(head), tableRow(span, cell()), tableRow(cell()), tableRow(foot),
			),
		}
		frag := layoutTestTable(tbl)
		sides := layout.EdgeLeft | layout.EdgeRight
		for _, tc := range []struct {
			name        string
			frag        *layout.Fragment
			lost, outer layout.EdgeMask
		}{
			{"table", frag, sides | layout.EdgeTop | layout.EdgeBottom, 0},
			{"head", head.Fragment(), 0, sides | layout.EdgeTop},
			{"span", span.Fragment(), layout.EdgeTop, layout.EdgeLeft},
			{"foot", foot.Fragment(), layout.EdgeTop, sides | layout.EdgeBottom},
		} {
			if tc.frag == nil {
				t.Fatalf("%s: missing fragment", tc.name)
			}
			if mode == layout.BorderSeparate {
				tc.lost, tc.outer = 0, 0
			}
			if got := tc.frag.SuppressedBorders; got != tc.lost {
				t.Errorf("%s mode %d lost %v, want %v", tc.name, mode, got, tc.lost)
			}
			if got := tc.frag.TablePerimeter; got != tc.outer {
				t.Errorf("%s mode %d perimeter %v, want %v", tc.name, mode, got, tc.outer)
			}
		}
	}
}

func TestTableLayout_BorderSeparateVsCollapse(t *testing.T) {
	makeTable := func(mode layout.BorderCollapseMode) (*mockNode, *mockTableCellNode, *mockTableCellNode, *mockTableCellNode, *mockTableCellNode) {
		cs := &layout.Style{
			Display:          layout.DisplayTableCell,
			Width:            layout.Length(10),
			Height:           layout.Length(4),
			BorderWidth:      uniformEdges(1),
			BorderPrecedence: layout.BorderPrecedence{Top: 3, Right: 3, Bottom: 3, Left: 3},
		}
		c00 := &mockTableCellNode{mockNode: mockNode{style: cs}}
		c01 := &mockTableCellNode{mockNode: mockNode{style: cs}}
		c10 := &mockTableCellNode{mockNode: mockNode{style: cs}}
		c11 := &mockTableCellNode{mockNode: mockNode{style: cs}}
		r0 := tableRow(c00, c01)
		r1 := tableRow(c10, c11)
		tbl := &mockNode{
			style: &layout.Style{
				Display:          layout.DisplayTable,
				Width:            layout.Auto(),
				BorderWidth:      uniformEdges(1),
				BorderPrecedence: layout.BorderPrecedence{Top: 3, Right: 3, Bottom: 3, Left: 3},
				BorderCollapse:   mode,
			},
			firstChild: linkSiblings(r0, r1),
		}
		return tbl, c00, c01, c10, c11
	}

	sepTbl, sc00, sc01, sc10, sc11 := makeTable(layout.BorderSeparate)
	sepFrag := layoutTestTable(sepTbl)
	// Separate: 1 (table border) + 10 + 10 + 1 (table border) = 22 wide; 1 + 4 + 4 + 1 = 10 tall.
	if sepFrag.Size.Width != 22 || sepFrag.Size.Height != 10 {
		t.Fatalf("separate table size = %+v, want (22, 10)", sepFrag.Size)
	}
	if sepFrag.SuppressedBorders != 0 {
		t.Fatalf("separate table SuppressedBorders = %v, want 0", sepFrag.SuppressedBorders)
	}
	for _, c := range []*mockTableCellNode{sc00, sc01, sc10, sc11} {
		if c.Fragment().SuppressedBorders != 0 {
			t.Fatalf("separate cell SuppressedBorders = %v, want 0", c.Fragment().SuppressedBorders)
		}
	}

	colTbl, cc00, cc01, cc10, cc11 := makeTable(layout.BorderCollapse)
	colFrag := layoutTestTable(colTbl)
	// Collapse: 10 + 10 - 1 (inner seam) = 19 wide; 4 + 4 - 1 (inner seam) = 7 tall.
	if colFrag.Size.Width != 19 || colFrag.Size.Height != 7 {
		t.Fatalf("collapsed table size = %+v, want (19, 7)", colFrag.Size)
	}
	// Equal width & precedence: cells beat table outer border; top/left cells win seams.
	wantTableSup := layout.EdgeTop | layout.EdgeRight | layout.EdgeBottom | layout.EdgeLeft
	if colFrag.SuppressedBorders != wantTableSup {
		t.Fatalf("collapsed table SuppressedBorders = %v, want %v", colFrag.SuppressedBorders, wantTableSup)
	}
	if cc00.Fragment().SuppressedBorders != 0 {
		t.Errorf("top-left cell SuppressedBorders = %v, want 0", cc00.Fragment().SuppressedBorders)
	}
	if cc01.Fragment().SuppressedBorders != layout.EdgeLeft {
		t.Errorf("top-right cell SuppressedBorders = %v, want EdgeLeft", cc01.Fragment().SuppressedBorders)
	}
	if cc10.Fragment().SuppressedBorders != layout.EdgeTop {
		t.Errorf("bottom-left cell SuppressedBorders = %v, want EdgeTop", cc10.Fragment().SuppressedBorders)
	}
	if cc11.Fragment().SuppressedBorders != (layout.EdgeTop | layout.EdgeLeft) {
		t.Errorf("bottom-right cell SuppressedBorders = %v, want EdgeTop|EdgeLeft", cc11.Fragment().SuppressedBorders)
	}
}

func TestTableLayout_BorderCollapse_MixedWidthAndPrecedence(t *testing.T) {
	// 1. Wider border wins: body cell has 2-unit top border vs header cell 1-unit bottom border.
	hdr := &mockTableCellNode{mockNode: mockNode{style: &layout.Style{
		Display:          layout.DisplayTableCell,
		Width:            layout.Length(10),
		Height:           layout.Length(4),
		BorderWidth:      uniformEdges(1),
		BorderPrecedence: layout.BorderPrecedence{Top: 3, Right: 3, Bottom: 3, Left: 3},
	}}}
	body := &mockTableCellNode{mockNode: mockNode{style: &layout.Style{
		Display:          layout.DisplayTableCell,
		Width:            layout.Length(10),
		Height:           layout.Length(5),
		BorderWidth:      layout.Edges{Top: 2, Right: 1, Bottom: 1, Left: 1},
		BorderPrecedence: layout.BorderPrecedence{Top: 3, Right: 3, Bottom: 3, Left: 3},
	}}}
	tbl := &mockNode{
		style:      &layout.Style{Display: layout.DisplayTable, Width: layout.Auto(), BorderCollapse: layout.BorderCollapse},
		firstChild: linkSiblings(tableRow(hdr), tableRow(body)),
	}
	frag := layoutTestTable(tbl)
	// Overlap = min(1, 2) = 1 -> height = 4 + 5 - 1 = 8.
	if frag.Size.Height != 8 {
		t.Fatalf("mixed-width height = %d, want 8", frag.Size.Height)
	}
	if hdr.Fragment().SuppressedBorders != layout.EdgeBottom {
		t.Errorf("header SuppressedBorders = %v, want EdgeBottom (body 2-unit top wins)", hdr.Fragment().SuppressedBorders)
	}
	if body.Fragment().SuppressedBorders != 0 {
		t.Errorf("body SuppressedBorders = %v, want 0", body.Fragment().SuppressedBorders)
	}

	// 2. Equal width, higher BorderPrecedence wins (right cell prec=5 beats left cell prec=3).
	left := &mockTableCellNode{mockNode: mockNode{style: &layout.Style{
		Display:          layout.DisplayTableCell,
		Width:            layout.Length(10),
		Height:           layout.Length(4),
		BorderWidth:      uniformEdges(1),
		BorderPrecedence: layout.BorderPrecedence{Top: 3, Right: 3, Bottom: 3, Left: 3},
	}}}
	right := &mockTableCellNode{mockNode: mockNode{style: &layout.Style{
		Display:          layout.DisplayTableCell,
		Width:            layout.Length(10),
		Height:           layout.Length(4),
		BorderWidth:      uniformEdges(1),
		BorderPrecedence: layout.BorderPrecedence{Top: 3, Right: 3, Bottom: 3, Left: 5},
	}}}
	tbl2 := &mockNode{
		style:      &layout.Style{Display: layout.DisplayTable, Width: layout.Auto(), BorderCollapse: layout.BorderCollapse},
		firstChild: tableRow(left, right),
	}
	_ = layoutTestTable(tbl2)
	if left.Fragment().SuppressedBorders != layout.EdgeRight {
		t.Errorf("left cell SuppressedBorders = %v, want EdgeRight (right prec=5 wins)", left.Fragment().SuppressedBorders)
	}
	if right.Fragment().SuppressedBorders != 0 {
		t.Errorf("right cell SuppressedBorders = %v, want 0", right.Fragment().SuppressedBorders)
	}
}

func BenchmarkTableLayout_Collapsed_50x10(b *testing.B) {
	cellStyle := &layout.Style{
		Display:          layout.DisplayTableCell,
		Width:            layout.Length(5),
		Height:           layout.Length(3),
		BorderWidth:      uniformEdges(1),
		BorderPrecedence: layout.BorderPrecedence{Top: 3, Right: 3, Bottom: 3, Left: 3},
	}

	var rows []layout.Node
	for range 50 {
		var cells []layout.Node
		for range 10 {
			cells = append(cells, &mockTableCellNode{
				mockNode: mockNode{style: cellStyle},
			})
		}
		rows = append(rows, tableRow(cells...))
	}

	table := &mockNode{
		style: &layout.Style{
			Display:        layout.DisplayTable,
			Width:          layout.Percent(100),
			Height:         layout.Auto(),
			BorderCollapse: layout.BorderCollapse,
		},
		firstChild: linkSiblings(rows...),
	}
	space := layout.NewConstraintSpaceBuilder(layout.Sz(200, 1000)).
		ToConstraintSpace()

	for b.Loop() {
		for _, rowNode := range rows {
			rowNode.ClearDirtyLayout()
			rn := rowNode.(*mockNode)
			rn.cachedFragment = nil
			for cellNode := rn.firstChild; cellNode != nil; {
				cellNode.ClearDirtyLayout()
				cn := cellNode.(*mockTableCellNode)
				cn.cachedFragment = nil
				cellNode = cn.nextSibling
			}
		}
		table.ClearDirtyLayout()
		table.cachedFragment = nil
		_ = layout.GetAlgorithm(table).Layout(testCellContext(), table, space)
	}
}
