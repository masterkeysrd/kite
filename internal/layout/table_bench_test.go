package layout

import (
	"testing"

	geometry "github.com/masterkeysrd/kite/geom"
	"github.com/masterkeysrd/kite/style"
)

func BenchmarkTableLayout_50x10(b *testing.B) {
	// Create a 50 rows x 10 columns table
	linkSiblings := func(nodes []Node) Node {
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

	cellStyle := &style.Computed{
		Display: style.DisplayTableCell,
		Width:   style.Cells(5),
		Height:  style.Cells(1),
	}

	var rows []Node
	for range 50 {
		var cells []Node
		for range 10 {
			cells = append(cells, &mockTableCellNode{mockNode: mockNode{style: cellStyle}})
		}
		row := &mockNode{
			style:      &style.Computed{Display: style.DisplayTableRow},
			firstChild: linkSiblings(cells),
		}
		rows = append(rows, row)
	}

	table := &mockNode{
		style: &style.Computed{
			Display: style.DisplayTable,
			Width:   style.Percent(100),
			Height:  style.Auto,
		},
		firstChild: linkSiblings(rows),
	}

	space := NewConstraintSpaceBuilder(geometry.Size{Width: 200, Height: 1000}).ToConstraintSpace()

	for b.Loop() {
		// Clear cache manually to benchmark pure layout time
		for _, rowNode := range rows {
			rowNode.ClearDirtyLayout()
			rn := rowNode.(*mockNode)
			rn.cachedFragment = nil

			for cellNode := rn.firstChild; cellNode != nil; cellNode = cellNode.(*mockTableCellNode).nextSibling {
				cellNode.ClearDirtyLayout()
				cn := cellNode.(*mockTableCellNode)
				cn.cachedFragment = nil
			}
		}
		table.ClearDirtyLayout()
		table.cachedFragment = nil

		algo := GetAlgorithm(table)
		_ = algo.Layout(nil, table, space)
	}
}

func BenchmarkTableLayout_ShrinkableEllipsis_50x4(b *testing.B) {
	linkSiblings := func(nodes []Node) Node {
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

	fixedCellStyle := &style.Computed{
		Display: style.DisplayTableCell,
		Width:   style.Cells(6),
	}
	shrinkCellStyle := &style.Computed{
		Display:      style.DisplayTableCell,
		Width:        style.Auto,
		WhiteSpace:   style.WhiteSpaceNoWrap,
		OverflowX:    style.OverflowHidden,
		OverflowY:    style.OverflowHidden,
		TextOverflow: style.TextOverflowEllipsis,
	}
	inlineTextStyle := &style.Computed{
		Display:    style.DisplayInline,
		WhiteSpace: style.WhiteSpaceNoWrap,
	}

	var rows []Node
	for range 50 {
		c0 := &mockTableCellNode{mockNode: mockNode{style: fixedCellStyle, firstChild: &mockTextNode{mockNode: mockNode{style: inlineTextStyle}, data: "ID-01"}}}
		c1 := &mockTableCellNode{mockNode: mockNode{style: fixedCellStyle, firstChild: &mockTextNode{mockNode: mockNode{style: inlineTextStyle}, data: "OK"}}}
		c2 := &mockTableCellNode{mockNode: mockNode{style: shrinkCellStyle, firstChild: &mockTextNode{mockNode: mockNode{style: inlineTextStyle}, data: "A very long description column that must shrink and ellipsize"}}}
		c3 := &mockTableCellNode{mockNode: mockNode{style: fixedCellStyle, firstChild: &mockTextNode{mockNode: mockNode{style: inlineTextStyle}, data: "120ms"}}}
		row := &mockNode{
			style:      &style.Computed{Display: style.DisplayTableRow},
			firstChild: linkSiblings([]Node{c0, c1, c2, c3}),
		}
		rows = append(rows, row)
	}

	table := &mockNode{
		style: &style.Computed{
			Display: style.DisplayTable,
			Width:   style.Percent(100),
			Height:  style.Auto,
		},
		firstChild: linkSiblings(rows),
	}

	space := NewConstraintSpaceBuilder(geometry.Size{Width: 40, Height: 100}).
		SetContainerSpace(geometry.Size{Width: 40, Height: 100}).
		SetIsFixedInlineSize(true).
		ToConstraintSpace()

	for b.Loop() {
		for _, rowNode := range rows {
			rowNode.ClearDirtyLayout()
			rn := rowNode.(*mockNode)
			rn.cachedFragment = nil

			for cellNode := rn.firstChild; cellNode != nil; cellNode = cellNode.(*mockTableCellNode).nextSibling {
				cellNode.ClearDirtyLayout()
				cn := cellNode.(*mockTableCellNode)
				cn.cachedFragment = nil
			}
		}
		table.ClearDirtyLayout()
		table.cachedFragment = nil

		algo := GetAlgorithm(table)
		_ = algo.Layout(nil, table, space)
	}
}

func BenchmarkTableLayoutRowSpan(b *testing.B) {
	linkSiblings := func(nodes []Node) Node {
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

	borderedStyle := &style.Computed{
		Display: style.DisplayTableCell,
		Border:  style.Border{Edges: style.EdgeAll(true)},
	}
	inlineStyle := &style.Computed{Display: style.DisplayInline}

	makeCell := func(label string, colSpan, rowSpan int) *mockTableCellNode {
		return &mockTableCellNode{
			mockNode: mockNode{
				style:      borderedStyle,
				firstChild: &mockTextNode{mockNode: mockNode{style: inlineStyle}, data: label},
			},
			colSpan: colSpan,
			rowSpan: rowSpan,
		}
	}

	var rows []*mockNode
	var rowNodes []Node
	var cells []*mockTableCellNode
	for range 20 {
		q := makeCell("Queue", 2, 1)
		r := makeCell("Release", 1, 2)
		bd := makeCell("Build", 1, 1)
		p := makeCell("Publish", 1, 1)
		cells = append(cells, q, r, bd, p)

		r0 := &mockNode{style: &style.Computed{Display: style.DisplayTableRow}, firstChild: q}
		r1 := &mockNode{style: &style.Computed{Display: style.DisplayTableRow}, firstChild: linkSiblings([]Node{r, bd})}
		r2 := &mockNode{style: &style.Computed{Display: style.DisplayTableRow}, firstChild: p}
		rows = append(rows, r0, r1, r2)
		rowNodes = append(rowNodes, r0, r1, r2)
	}

	tbody := &mockNode{
		style:      &style.Computed{Display: style.DisplayTableRowGroup},
		firstChild: linkSiblings(rowNodes),
	}
	table := &mockNode{
		style:      &style.Computed{Display: style.DisplayTable, Width: style.Auto},
		firstChild: tbody,
	}

	space := NewConstraintSpaceBuilder(geometry.Size{Width: 100, Height: 500}).ToConstraintSpace()
	algo := GetAlgorithm(table)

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

	for b.Loop() {
		reset()
		_ = algo.Layout(nil, table, space)
	}
}
