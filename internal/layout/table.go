package layout

import (
	"slices"

	"github.com/masterkeysrd/kite/dom"

	"github.com/masterkeysrd/kite/style"
)

// TableAlgorithm implements the DisplayTable layout.
type TableAlgorithm struct{}

// Layout executes the two-pass table layout algorithm and returns an immutable Fragment.
func (a *TableAlgorithm) Layout(ctx *Context, node Node, space ConstraintSpace) *Fragment {
	if cached := ctx.cachedLayout(node, space); cached != nil {
		return cached
	}
	defer ctx.Begin("Layout(Table)")()

	comp := node.Style()
	border := edges(comp.Border.Widths())
	padding := edges(comp.Padding)
	parentDecorX := border.Left + border.Right + padding.Left + padding.Right

	// Pass 1: Grid Sizing
	builder := AcquireTableFragmentBuilder(node, space)
	defer ReleaseTableFragmentBuilder(builder)
	for child := node.FirstLayoutChild(); child != nil; child = node.NextLayoutSibling(child) {
		display := child.Style().Display
		switch display {
		case style.DisplayTableHeaderGroup:
			builder.AddHeaderChild(child)
		case style.DisplayTableFooterGroup:
			builder.AddFooterChild(child)
		case style.DisplayTableRowGroup:
			builder.AddBodyChild(child)
		case style.DisplayTableRow:
			builder.AddRowChild(child)
		default:
			builder.AddNonRowChild(child)
		}
	}

	builder.BuildGrid(ctx)
	colMinMax := builder.colMinMax

	// Resolve the table's inline size.
	var resolvedInlineSize Unit
	var tableMinMax MinMaxSizes
	for _, m := range colMinMax {
		tableMinMax.Min += m.Min
		tableMinMax.Max += m.Max
	}

	// Subtract collapsed border widths.
	for _, overlap := range builder.grid.ColJunctionOverlap {
		if overlap {
			tableMinMax.Min -= builder.overlap
			tableMinMax.Max -= builder.overlap
		}
	}
	if builder.grid.LeftEdgeHasOverlap {
		tableMinMax.Min -= builder.overlap
		tableMinMax.Max -= builder.overlap
	}
	if builder.grid.RightEdgeHasOverlap {
		tableMinMax.Min -= builder.overlap
		tableMinMax.Max -= builder.overlap
	}

	// Add padding and borders.
	tableMinMax.Min += parentDecorX
	tableMinMax.Max += parentDecorX

	if space.IsFixedInlineSize {
		resolvedInlineSize = space.AvailableSize.Width
	} else {
		switch comp.Width.Kind() {
		case style.KindPercent:
			resolvedInlineSize = space.ContainerSpace.Width.Percent(comp.Width.PercentValue())
		case style.KindCells:
			resolvedInlineSize = Unit(comp.Width.CellsValue())
		case style.KindAuto:
			resolvedInlineSize = min(max(tableMinMax.Min, space.AvailableSize.Width), tableMinMax.Max)
		case style.KindContent:
			resolvedInlineSize = tableMinMax.Max
		default:
			resolvedInlineSize = tableMinMax.Max
		}
	}
	resolvedInlineSize = max(resolvedInlineSize, tableMinMax.Min)

	// Distribute extra width among columns
	builder.ResolveWidths(resolvedInlineSize, parentDecorX)
	builder.boxBuilder.SetInlineSize(resolvedInlineSize)

	// Pass 2: Layout Sections
	sectionInsetX := border.Left + padding.Left
	childAvailWidthBase := resolvedInlineSize - parentDecorX
	if builder.grid.LeftEdgeHasOverlap {
		sectionInsetX -= builder.overlap
		childAvailWidthBase += builder.overlap
	}
	if builder.grid.RightEdgeHasOverlap {
		childAvailWidthBase += builder.overlap
	}

	rowIdx := 0
	for _, sectionNode := range builder.Sections() {
		childAvailWidth := childAvailWidthBase
		childAvailHeight := max(0, space.AvailableSize.Height-builder.CurrentBlockOffset()-padding.Top-padding.Bottom)

		childSpace := ConstraintSpace{
			AvailableSize:     Size{Width: childAvailWidth, Height: childAvailHeight},
			ContainingSpace:   Size{Width: resolvedInlineSize, Height: space.AvailableSize.Height},
			ContainerSpace:    Size{Width: childAvailWidth, Height: childAvailHeight},
			IsFixedInlineSize: true,
		}

		var childFrag *Fragment
		numRows := 0
		for c := sectionNode.FirstLayoutChild(); c != nil; c = sectionNode.NextLayoutSibling(c) {
			numRows++
		}

		if sectionNode.Style().Display == style.DisplayTableRow {
			var rowData *tableRowGrid
			if rowIdx < len(builder.grid.Rows) {
				rowData = builder.grid.Rows[rowIdx]
			}
			childFrag = tableRowAlgo.LayoutWithData(ctx, sectionNode, childSpace, builder, builder.colWidths, rowData)
			rowIdx++
		} else {
			var rowsData []*tableRowGrid
			if rowIdx+numRows <= len(builder.grid.Rows) {
				rowsData = builder.grid.Rows[rowIdx : rowIdx+numRows]
			}
			childFrag = tableSectionAlgo.LayoutWithData(ctx, sectionNode, childSpace, builder, builder.colWidths, rowsData)
			rowIdx += numRows
		}

		offset := Point{
			X: sectionInsetX,
			Y: builder.CurrentBlockOffset(),
		}

		builder.boxBuilder.AddChild(childFrag, offset)
		builder.AdvanceBlockOffset(childFrag.Size.Height)
	}

	lastRowHasBottom := builder.lastRowBorderBottom
	tableHasBottom := comp.Border.Edges.Bottom

	bottomDecor := border.Bottom + padding.Bottom
	if lastRowHasBottom && tableHasBottom {
		bottomDecor -= builder.overlap
	}
	builder.AdvanceBlockOffset(bottomDecor)

	if space.IsFixedBlockSize {
		builder.SetBlockSize(space.AvailableSize.Height)
	} else {
		resolvedHeight := builder.CurrentBlockOffset()
		if comp.Height.Kind() == style.KindCells {
			resolvedHeight = max(resolvedHeight, Unit(comp.Height.CellsValue()))
		}
		builder.SetBlockSize(resolvedHeight)
	}

	frag := builder.ToFragment()
	ctx.storeLayout(node, space, frag)
	return frag
}

func (a *TableAlgorithm) ComputeMinMaxSizes(ctx *Context, node Node) MinMaxSizes {
	if sizes, ok := node.CachedMinMaxSizes(ctx.metrics()); ok {
		return sizes
	}
	defer ctx.Begin("Layout(Table):ComputeMinMaxSizes")()

	builder := AcquireTableFragmentBuilder(node, ConstraintSpace{})
	defer ReleaseTableFragmentBuilder(builder)
	for child := node.FirstLayoutChild(); child != nil; child = node.NextLayoutSibling(child) {
		display := child.Style().Display
		switch display {
		case style.DisplayTableHeaderGroup:
			builder.AddHeaderChild(child)
		case style.DisplayTableFooterGroup:
			builder.AddFooterChild(child)
		case style.DisplayTableRowGroup:
			builder.AddBodyChild(child)
		case style.DisplayTableRow:
			builder.AddRowChild(child)
		default:
			builder.AddNonRowChild(child)
		}
	}
	builder.BuildGrid(ctx)

	comp := node.Style()
	colMinMax := builder.colMinMax
	borderX := edges(comp.Border.Widths())
	parentDecorX := borderX.Left + borderX.Right + edges(comp.Padding).Left + edges(comp.Padding).Right
	var tableMinMax MinMaxSizes
	for _, m := range colMinMax {
		tableMinMax.Min += m.Min
		tableMinMax.Max += m.Max
	}

	for _, overlap := range builder.grid.ColJunctionOverlap {
		if overlap {
			tableMinMax.Min -= builder.overlap
			tableMinMax.Max -= builder.overlap
		}
	}
	if builder.grid.LeftEdgeHasOverlap {
		tableMinMax.Min -= builder.overlap
		tableMinMax.Max -= builder.overlap
	}
	if builder.grid.RightEdgeHasOverlap {
		tableMinMax.Min -= builder.overlap
		tableMinMax.Max -= builder.overlap
	}

	tableMinMax.Min += parentDecorX
	tableMinMax.Max += parentDecorX

	node.SetCachedMinMaxSizes(ctx.metrics(), tableMinMax)
	return tableMinMax
}

// TableSectionAlgorithm implements the layout for table header, body, and footer groups.
type TableSectionAlgorithm struct{}

func (a *TableSectionAlgorithm) Layout(ctx *Context, node Node, space ConstraintSpace) *Fragment {
	return a.LayoutWithData(ctx, node, space, nil, nil, nil)
}

type tableCellMeasure struct {
	cell             tableCellGrid
	cellWidth        Unit
	cellAvailWidth   Unit
	effectiveRowSpan int
	xOffset          Unit
	frag             *Fragment
}

type tableSpanEntry struct {
	startRow      int
	endRow        int
	naturalHeight Unit
}

type tableSpannedCell struct {
	frag   *Fragment
	offset Point
}

func computeCellHorizontalGeometry(
	borderOverlap Unit,
	cell tableCellGrid,
	colWidths []Unit,
	overlap []bool,
	rowEdgeFlags []uint8,
	leftEdgeOverlap bool,
	rightEdgeOverlap bool,
) (cellWidth, xOffset Unit) {
	numCols := len(colWidths)
	colStart := cell.ColStart
	colEnd := colStart + cell.ColSpan - 1

	var xStart Unit
	for c := 0; c < colStart && c < numCols; c++ {
		xStart += colWidths[c]
		if c < len(overlap) && overlap[c] {
			xStart -= borderOverlap
		}
	}

	xEnd := xStart
	for c := colStart; c <= colEnd && c < numCols; c++ {
		xEnd += colWidths[c]
	}
	if cell.ColSpan > 1 {
		for j := colStart; j < colEnd && j < len(overlap); j++ {
			if overlap[j] {
				xEnd -= borderOverlap
			}
		}
	}

	var cellEdges style.EdgeValues[bool]
	if cell.Node != nil && cell.Node.Style() != nil {
		cellEdges = cell.Node.Style().Border.Edges
	}

	if colStart == 0 {
		if leftEdgeOverlap && !cellEdges.Left {
			xStart += borderOverlap
		}
	} else if colStart-1 < len(overlap) && overlap[colStart-1] {
		if !cellEdges.Left {
			xStart += borderOverlap
		}
	}

	if colEnd == numCols-1 {
		if rightEdgeOverlap && !cellEdges.Right {
			xEnd -= borderOverlap
		}
	} else if colEnd < numCols-1 && colEnd < len(overlap) && overlap[colEnd] {
		if !cellEdges.Right && colEnd+1 < len(rowEdgeFlags) && (rowEdgeFlags[colEnd+1]&tableCellEdgeLeft != 0) {
			xEnd -= borderOverlap
		}
	}

	return max(0, xEnd-xStart), xStart
}

func tableEdgeOverlaps(tableBuilder *TableFragmentBuilder) (overlap []bool, leftEdgeOverlap, rightEdgeOverlap bool) {
	if tableBuilder == nil {
		return nil, false, false
	}
	overlap = tableBuilder.grid.ColJunctionOverlap
	if tableBuilder.node != nil && tableBuilder.node.Style() != nil {
		pad := edges(tableBuilder.node.Style().Padding)
		leftEdgeOverlap = tableBuilder.grid.LeftEdgeHasOverlap && pad.Left == 0
		rightEdgeOverlap = tableBuilder.grid.RightEdgeHasOverlap && pad.Right == 0
	}
	return overlap, leftEdgeOverlap, rightEdgeOverlap
}

func (a *TableSectionAlgorithm) LayoutWithData(ctx *Context, node Node, space ConstraintSpace, tableBuilder *TableFragmentBuilder, colWidths []Unit, rowsData []*tableRowGrid) *Fragment {
	defer ctx.Begin("Layout(TableSection)")()

	comp := node.Style()
	border := edges(comp.Border.Widths())
	padding := edges(comp.Padding)

	builder := AcquireBoxFragmentBuilder(node, space)
	if space.IsFixedInlineSize {
		builder.SetInlineSize(space.AvailableSize.Width)
	}

	var rowNodesBuf [16]Node
	rowNodes := rowNodesBuf[:0]
	for rowNode := node.FirstLayoutChild(); rowNode != nil; rowNode = node.NextLayoutSibling(rowNode) {
		rowNodes = append(rowNodes, rowNode)
	}
	numRows := len(rowNodes)

	if numRows == 0 {
		builder.AdvanceBlockOffset(border.Bottom + padding.Bottom)
		if space.IsFixedBlockSize {
			builder.SetBlockSize(space.AvailableSize.Height)
		} else {
			builder.SetBlockSize(builder.CurrentBlockOffset())
		}
		frag := builder.ToFragment()
		ctx.storeLayout(node, space, frag)
		return frag
	}

	overlap, leftEdgeOverlap, rightEdgeOverlap := tableEdgeOverlaps(tableBuilder)

	childAvailWidth := max(0, space.AvailableSize.Width-border.Left-border.Right-padding.Left-padding.Right)
	availContentHeight := max(0, space.AvailableSize.Height-(border.Top+border.Bottom+padding.Top+padding.Bottom))

	var rowHeightsBuf [16]Unit
	var rowShiftsBuf [16]Unit
	var rowHasTopBuf [16]bool
	var rowHasBottomBuf [16]bool
	var rowHasSpanTopBuf [16]bool
	var rowPadBottomBuf [16]Unit
	var rowMeasureStartBuf [16]int
	var rowMeasureEndBuf [16]int

	var rowHeights, interRowShifts, rowPadBottom []Unit
	var rowMeasureStart, rowMeasureEnd []int
	var rowHasTop, rowHasBottom, rowHasSpanTop []bool
	if numRows <= len(rowHeightsBuf) {
		rowHeights = rowHeightsBuf[:numRows]
		interRowShifts = rowShiftsBuf[:numRows]
		rowHasTop = rowHasTopBuf[:numRows]
		rowHasBottom = rowHasBottomBuf[:numRows]
		rowHasSpanTop = rowHasSpanTopBuf[:numRows]
		rowPadBottom = rowPadBottomBuf[:numRows]
		rowMeasureStart = rowMeasureStartBuf[:numRows]
		rowMeasureEnd = rowMeasureEndBuf[:numRows]
	} else {
		rowHeights = make([]Unit, numRows)
		interRowShifts = make([]Unit, numRows)
		rowHasTop = make([]bool, numRows)
		rowHasBottom = make([]bool, numRows)
		rowHasSpanTop = make([]bool, numRows)
		rowPadBottom = make([]Unit, numRows)
		rowMeasureStart = make([]int, numRows)
		rowMeasureEnd = make([]int, numRows)
	}

	var measuresBuf [32]tableCellMeasure
	measures := measuresBuf[:0]
	if estCells := numRows * max(1, len(colWidths)); estCells > len(measuresBuf) {
		measures = make([]tableCellMeasure, 0, estCells)
	}

	var spanEntriesBuf [8]tableSpanEntry
	spanEntries := spanEntriesBuf[:0]

	// Pass 1: Measure every cell at its column width and determine natural row heights
	// from RowSpan == 1 cells (so RowSpan > 1 cells do not bloat their starting row).
	var usedHeight Unit
	for r := range numRows {
		rowNode := rowNodes[r]
		rowInsets := tableRowInsets(ctx, rowNode)
		rowPadBottom[r] = rowInsets.Top + rowInsets.Bottom

		if r < len(rowsData) && rowsData[r] != nil {
			rowHasTop[r] = rowsData[r].HasTopBorder
			rowHasBottom[r] = rowsData[r].HasBottomBorder
		} else {
			rs := rowNode.Style()
			rowHasTop[r] = rs.Border.Edges.Top
			rowHasBottom[r] = rs.Border.Edges.Bottom
		}
		if r > 0 && tableBuilder != nil && rowHeights[r-1] > 0 && rowHasBottom[r-1] && rowHasTop[r] {
			usedHeight -= tableBuilder.overlap
		}

		rowMeasureStart[r] = len(measures)
		var maxSingleCellHeight Unit
		rowAvailHeight := max(0, availContentHeight-usedHeight)

		if r < len(rowsData) && rowsData[r] != nil {
			rowEdgeFlags := rowsData[r].EdgeFlags
			var mergedEdgeBuf [16]uint8
			for _, cell := range rowsData[r].Cells {
				effSpan := max(min(cell.RowSpan, numRows-r), 1)
				cellEdgeFlags := rowEdgeFlags
				if effSpan > 1 && len(rowEdgeFlags) > 0 {
					var merged []uint8
					if len(rowEdgeFlags) <= len(mergedEdgeBuf) {
						merged = mergedEdgeBuf[:len(rowEdgeFlags)]
					} else {
						merged = make([]uint8, len(rowEdgeFlags))
					}
					copy(merged, rowEdgeFlags)
					endR := min(r+effSpan, len(rowsData))
					for k := r + 1; k < endR; k++ {
						if rowsData[k] == nil {
							continue
						}
						for c := 0; c < len(merged) && c < len(rowsData[k].EdgeFlags); c++ {
							merged[c] |= rowsData[k].EdgeFlags[c]
						}
					}
					cellEdgeFlags = merged
				}

				cellWidth, xOffset := computeCellHorizontalGeometry(ctx.metrics().overlap(), cell, colWidths, overlap, cellEdgeFlags, leftEdgeOverlap, rightEdgeOverlap)
				childMargin := edges(cell.Node.Style().Margin)
				cellAvailWidth := max(0, cellWidth-childMargin.Left-childMargin.Right)

				cellSpace := ConstraintSpace{
					AvailableSize:     Size{Width: cellAvailWidth, Height: rowAvailHeight},
					ContainingSpace:   Size{Width: cellWidth, Height: rowAvailHeight},
					ContainerSpace:    Size{Width: cellAvailWidth, Height: rowAvailHeight},
					IsFixedInlineSize: true,
				}
				cellFrag := GetAlgorithm(cell.Node).Layout(ctx, cell.Node, cellSpace)

				if effSpan == 1 {
					if cellFrag.Size.Height > maxSingleCellHeight {
						maxSingleCellHeight = cellFrag.Size.Height
					}
				} else {
					if cell.Node.Style().Border.Edges.Top {
						rowHasSpanTop[r] = true
					}
					spanEntries = append(spanEntries, tableSpanEntry{
						startRow:      r,
						endRow:        r + effSpan - 1,
						naturalHeight: cellFrag.Size.Height,
					})
				}

				measures = append(measures, tableCellMeasure{
					cell:             cell,
					cellWidth:        cellWidth,
					cellAvailWidth:   cellAvailWidth,
					effectiveRowSpan: effSpan,
					xOffset:          xOffset,
					frag:             cellFrag,
				})
			}
		}
		rowMeasureEnd[r] = len(measures)
		rowHeights[r] = maxSingleCellHeight + rowPadBottom[r]
		usedHeight += rowHeights[r]
	}

	// Pass 2: Finalize inter-row border-collapse shifts using settled preceding row heights
	// and distribute any excess height from RowSpan > 1 cells onto their last spanned row
	// in endRow-ascending order so earlier spans are accounted for before later ones.
	if len(spanEntries) > 1 {
		slices.SortFunc(spanEntries, func(a, b tableSpanEntry) int {
			if a.endRow != b.endRow {
				return a.endRow - b.endRow
			}
			return a.startRow - b.startRow
		})
	}
	spanIdx := 0
	for r := range numRows {
		if r > 0 && tableBuilder != nil && rowHeights[r-1] > 0 && rowHasBottom[r-1] && rowHasTop[r] &&
			(rowHeights[r] > 0 || rowHasSpanTop[r]) {
			interRowShifts[r] = -tableBuilder.overlap
		}
		for spanIdx < len(spanEntries) && spanEntries[spanIdx].endRow == r {
			se := spanEntries[spanIdx]
			spanIdx++
			if interRowShifts[se.endRow] < 0 && rowHeights[se.endRow] < -interRowShifts[se.endRow] {
				rowHeights[se.endRow] = -interRowShifts[se.endRow]
			}
			var spannedHeight Unit
			for k := se.startRow; k <= se.endRow; k++ {
				spannedHeight += rowHeights[k]
				if k > se.startRow {
					spannedHeight += interRowShifts[k]
				}
			}
			spannedHeight -= rowPadBottom[se.endRow]
			if se.naturalHeight > spannedHeight {
				rowHeights[se.endRow] += se.naturalHeight - spannedHeight
			}
		}
	}

	// Pass 3: Re-layout stretched cells (RowSpan == 1 shorter than row height and all
	// RowSpan > 1 cells whose spanned height differs from natural height) and assemble rows.
	// RowSpan > 1 cells are attached directly to the section fragment at (xOffset, rowY)
	// so span-only zero-height rows cannot frustum-cull them, TR backgrounds/borders do
	// not bleed across spanned rows, and hit-testing/scrolling work on every spanned row.
	var spannedCellsBuf [8]tableSpannedCell
	spannedCells := spannedCellsBuf[:0]

	for r := range numRows {
		rowNode := rowNodes[r]
		rowSpace := ConstraintSpace{
			AvailableSize:     Size{Width: childAvailWidth, Height: rowHeights[r]},
			ContainingSpace:   Size{Width: space.AvailableSize.Width, Height: space.AvailableSize.Height},
			ContainerSpace:    Size{Width: childAvailWidth, Height: rowHeights[r]},
			IsFixedInlineSize: true,
		}

		rowBuilder := AcquireBoxFragmentBuilder(rowNode, rowSpace)
		if rowSpace.IsFixedInlineSize {
			rowBuilder.SetInlineSize(rowSpace.AvailableSize.Width)
		}
		rowInsets := tableRowInsets(ctx, rowNode)

		var shift Unit
		if r == 0 {
			if tableBuilder != nil && (rowHeights[0] > 0 || rowHasSpanTop[0]) {
				hasBottom := rowHasBottom[0] && rowHeights[0] > 0
				shift = tableBuilder.AdjustRowOffset(rowHasTop[0], hasBottom)
			}
		} else {
			shift = interRowShifts[r]
			if tableBuilder != nil && rowHeights[r] > 0 {
				tableBuilder.lastRowBorderBottom = rowHasBottom[r]
			}
		}
		rowY := builder.CurrentBlockOffset() + shift

		for i := rowMeasureStart[r]; i < rowMeasureEnd[r]; i++ {
			cm := &measures[i]
			var targetHeight Unit
			if cm.effectiveRowSpan == 1 {
				targetHeight = max(0, rowHeights[r]-rowPadBottom[r])
			} else {
				endRow := r + cm.effectiveRowSpan - 1
				targetHeight = 0
				for k := r; k <= endRow; k++ {
					targetHeight += rowHeights[k]
					if k > r {
						targetHeight += interRowShifts[k]
					}
				}
				targetHeight = max(0, targetHeight-rowPadBottom[endRow])
			}

			cellFrag := cm.frag
			if cellFrag.Size.Height != targetHeight {
				fixedSpace := ConstraintSpace{
					AvailableSize:     Size{Width: cm.cellAvailWidth, Height: targetHeight},
					ContainingSpace:   Size{Width: cm.cellWidth, Height: targetHeight},
					ContainerSpace:    Size{Width: cm.cellAvailWidth, Height: targetHeight},
					IsFixedInlineSize: true,
					IsFixedBlockSize:  true,
				}
				cellFrag = GetAlgorithm(cm.cell.Node).Layout(ctx, cm.cell.Node, fixedSpace)
			}

			if cm.effectiveRowSpan == 1 {
				rowBuilder.AddChild(cellFrag, Pt(cm.xOffset+rowInsets.Left, rowInsets.Top))
			} else {
				spannedCells = append(spannedCells, tableSpannedCell{
					frag:   cellFrag,
					offset: Pt(cm.xOffset+rowInsets.Left, rowY+rowInsets.Top),
				})
			}
		}

		rowBuilder.SetBlockSize(rowHeights[r])
		rowFrag := rowBuilder.ToFragment()

		builder.AdvanceBlockOffset(shift)
		builder.AddChild(rowFrag, Point{X: 0, Y: rowY})
		builder.AdvanceBlockOffset(rowFrag.Size.Height)
	}

	for _, sc := range spannedCells {
		builder.AddChild(sc.frag, sc.offset)
	}

	builder.AdvanceBlockOffset(border.Bottom + padding.Bottom)

	if space.IsFixedBlockSize {
		builder.SetBlockSize(space.AvailableSize.Height)
	} else {
		builder.SetBlockSize(builder.CurrentBlockOffset())
	}

	frag := builder.ToFragment()
	ctx.storeLayout(node, space, frag)
	return frag
}

func (a *TableSectionAlgorithm) ComputeMinMaxSizes(ctx *Context, node Node) MinMaxSizes {
	return MinMaxSizes{}
}

// TableRowAlgorithm implements the DisplayTableRow layout.
type TableRowAlgorithm struct{}

func (a *TableRowAlgorithm) Layout(ctx *Context, node Node, space ConstraintSpace) *Fragment {
	return a.LayoutWithData(ctx, node, space, nil, nil, nil)
}

func (a *TableRowAlgorithm) LayoutWithData(ctx *Context, node Node, space ConstraintSpace, tableBuilder *TableFragmentBuilder, colWidths []Unit, rowData *tableRowGrid) *Fragment {
	defer ctx.Begin("Layout(TableRow)")()

	builder := AcquireBoxFragmentBuilder(node, space)
	if space.IsFixedInlineSize {
		builder.SetInlineSize(space.AvailableSize.Width)
	}
	rowInsets := tableRowInsets(ctx, node)
	builder.SetBlockOffset(rowInsets.Top)

	var maxCellHeight Unit

	if rowData != nil {
		overlap, leftEdgeOverlap, rightEdgeOverlap := tableEdgeOverlaps(tableBuilder)
		rowEdgeFlags := rowData.EdgeFlags

		var measuresBuf [8]tableCellMeasure
		measures := measuresBuf[:0]
		for _, cell := range rowData.Cells {
			cellWidth, xOffset := computeCellHorizontalGeometry(ctx.metrics().overlap(), cell, colWidths, overlap, rowEdgeFlags, leftEdgeOverlap, rightEdgeOverlap)
			childMargin := edges(cell.Node.Style().Margin)
			cellAvailWidth := max(0, cellWidth-childMargin.Left-childMargin.Right)

			childSpace := ConstraintSpace{
				AvailableSize:     Size{Width: cellAvailWidth, Height: space.AvailableSize.Height},
				ContainingSpace:   Size{Width: cellWidth, Height: space.AvailableSize.Height},
				ContainerSpace:    Size{Width: cellAvailWidth, Height: space.AvailableSize.Height},
				IsFixedInlineSize: true,
			}

			childAlgo := GetAlgorithm(cell.Node)
			childFrag := childAlgo.Layout(ctx, cell.Node, childSpace)

			measures = append(measures, tableCellMeasure{
				cell:           cell,
				cellWidth:      cellWidth,
				cellAvailWidth: cellAvailWidth,
				xOffset:        xOffset,
				frag:           childFrag,
			})
			if childFrag.Size.Height > maxCellHeight {
				maxCellHeight = childFrag.Size.Height
			}
		}

		for _, cm := range measures {
			cellFrag := cm.frag
			if cm.cell.RowSpan == 1 && cellFrag.Size.Height != maxCellHeight {
				fixedSpace := ConstraintSpace{
					AvailableSize:     Size{Width: cm.cellAvailWidth, Height: maxCellHeight},
					ContainingSpace:   Size{Width: cm.cellWidth, Height: maxCellHeight},
					ContainerSpace:    Size{Width: cm.cellAvailWidth, Height: maxCellHeight},
					IsFixedInlineSize: true,
					IsFixedBlockSize:  true,
				}
				cellFrag = GetAlgorithm(cm.cell.Node).Layout(ctx, cm.cell.Node, fixedSpace)
			}
			builder.AddChild(cellFrag, Pt(cm.xOffset+rowInsets.Left, builder.CurrentBlockOffset()))
		}
	}

	builder.AdvanceBlockOffset(maxCellHeight + rowInsets.Bottom)

	if space.IsFixedBlockSize {
		builder.SetBlockSize(space.AvailableSize.Height)
	} else {
		builder.SetBlockSize(builder.CurrentBlockOffset())
	}

	return builder.ToFragment()
}

func (a *TableRowAlgorithm) ComputeMinMaxSizes(ctx *Context, node Node) MinMaxSizes {
	return MinMaxSizes{}
}

// anonymousTableSection and anonymousTableRow Node implementations (omitted, remain same)
// Wait, I should include them to ensure the file is complete.
type anonymousTableSection struct {
	parent      Node
	children    []Node
	display     style.Display
	cachedSpace ConstraintSpace
}

var _ Node = (*anonymousTableSection)(nil)

func (a *anonymousTableSection) Style() *style.Computed {
	s := *a.parent.Style()
	s.Display = a.display
	s.Margin = style.EdgeValues[int]{}
	s.Padding = style.EdgeValues[int]{}
	s.Border = style.Border{}
	s.Width = style.Auto
	s.Height = style.Auto
	return &s
}

func (a *anonymousTableSection) FirstLayoutChild() Node {
	if len(a.children) == 0 {
		return nil
	}
	return a.children[0]
}

func (a *anonymousTableSection) NextLayoutSibling(child Node) Node {
	for i, c := range a.children {
		if c == child {
			if i+1 < len(a.children) {
				return a.children[i+1]
			}
			break
		}
	}
	return nil
}

func (a *anonymousTableSection) LogicalNode() dom.Node    { return nil }
func (a *anonymousTableSection) IsDirtyLayout() bool      { return true }
func (a *anonymousTableSection) IsDirtyPaint() bool       { return true }
func (a *anonymousTableSection) HasChildNeedsPaint() bool { return true }
func (a *anonymousTableSection) ClearDirtyLayout()        {}
func (a *anonymousTableSection) Fragment() *Fragment      { return nil }

func (a *anonymousTableSection) CachedLayout(space ConstraintSpace) *Fragment {
	return nil
}

func (a *anonymousTableSection) Layout(ctx *Context, node Node, space ConstraintSpace) *Fragment {
	return nil
}

func (a *anonymousTableSection) SetCachedLayout(space ConstraintSpace, frag *Fragment) {
	a.cachedSpace = space
}

func (a *anonymousTableSection) CachedMinMaxSizes(metrics LayoutMetrics) (MinMaxSizes, bool) {
	return MinMaxSizes{}, false
}

func (a *anonymousTableSection) SetCachedMinMaxSizes(metrics LayoutMetrics, sizes MinMaxSizes) {}

func (a *anonymousTableSection) CachedBlockSize(metrics LayoutMetrics, width Unit) (Unit, bool) {
	return 0, false
}
func (a *anonymousTableSection) SetCachedBlockSize(metrics LayoutMetrics, width, height Unit) {}

func (a *anonymousTableSection) SetOffset(p Point) {}

func (a *anonymousTableSection) IsAnonymous() bool {
	return true
}

func (a *anonymousTableSection) ComputeMinMaxSizes(ctx *Context, node Node) MinMaxSizes {
	return MinMaxSizes{}
}

type anonymousTableRow struct {
	parent      Node
	children    []Node
	cachedSpace ConstraintSpace
}

var _ Node = (*anonymousTableRow)(nil)

func (a *anonymousTableRow) Style() *style.Computed {
	s := *a.parent.Style()
	s.Display = style.DisplayTableRow
	s.Margin = style.EdgeValues[int]{}
	s.Padding = style.EdgeValues[int]{}
	s.Border = style.Border{}
	s.Width = style.Auto
	s.Height = style.Auto
	return &s
}

func (a *anonymousTableRow) FirstLayoutChild() Node {
	if len(a.children) == 0 {
		return nil
	}
	return a.children[0]
}

func (a *anonymousTableRow) NextLayoutSibling(child Node) Node {
	for i, c := range a.children {
		if c == child {
			if i+1 < len(a.children) {
				return a.children[i+1]
			}
			break
		}
	}
	return nil
}

func (a *anonymousTableRow) LogicalNode() dom.Node    { return nil }
func (a *anonymousTableRow) IsDirtyLayout() bool      { return true }
func (a *anonymousTableRow) IsDirtyPaint() bool       { return true }
func (a *anonymousTableRow) HasChildNeedsPaint() bool { return true }
func (a *anonymousTableRow) ClearDirtyLayout()        {}
func (a *anonymousTableRow) Fragment() *Fragment      { return nil }

func (a *anonymousTableRow) CachedLayout(space ConstraintSpace) *Fragment {
	return nil
}

func (a *anonymousTableRow) Layout(ctx *Context, node Node, space ConstraintSpace) *Fragment {
	return nil
}

func (a *anonymousTableRow) SetCachedLayout(space ConstraintSpace, frag *Fragment) {
	a.cachedSpace = space
}

func (a *anonymousTableRow) CachedMinMaxSizes(metrics LayoutMetrics) (MinMaxSizes, bool) {
	return MinMaxSizes{}, false
}

func (a *anonymousTableRow) SetCachedMinMaxSizes(metrics LayoutMetrics, sizes MinMaxSizes) {}

func (a *anonymousTableRow) CachedBlockSize(metrics LayoutMetrics, width Unit) (Unit, bool) {
	return 0, false
}
func (a *anonymousTableRow) SetCachedBlockSize(metrics LayoutMetrics, width, height Unit) {}

func (a *anonymousTableRow) SetOffset(p Point) {}

func (a *anonymousTableRow) IsAnonymous() bool {
	return true
}

func (a *anonymousTableRow) ComputeMinMaxSizes(ctx *Context, node Node) MinMaxSizes {
	return MinMaxSizes{}
}

func tableRowInsets(ctx *Context, row Node) Edges {
	s := row.Style()
	if ctx.metrics().CollapseCellBorders {
		return Edges{Bottom: Unit(s.Padding.Bottom)}
	}
	return ctx.metrics().ResolveDecorations(row, false, false).Insets
}
