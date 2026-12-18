package layout

import (
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
)

// TableAlgorithm implements the DisplayTable layout.
type TableAlgorithm struct{}

// Layout executes the two-pass table layout algorithm and returns an immutable Fragment.
func (a *TableAlgorithm) Layout(ctx *Context, node Node, space ConstraintSpace) *Fragment {
	if cached := ctx.cachedLayout(node, space); cached != nil {
		return cached
	}
	defer ctx.Begin("Layout(Table)")()

	comp := node.LayoutStyle()
	border := comp.BorderWidth
	padding := comp.Padding
	parentDecorX := border.Left + border.Right + padding.Left + padding.Right

	// Pass 1: Grid Sizing
	builder := AcquireTableFragmentBuilder(node, space)
	defer ReleaseTableFragmentBuilder(builder)
	for child := node.FirstLayoutChild(); child != nil; child = node.NextLayoutSibling(child) {
		display := child.LayoutStyle().Display
		switch display {
		case DisplayTableHeaderGroup:
			builder.AddHeaderChild(child)
		case DisplayTableFooterGroup:
			builder.AddFooterChild(child)
		case DisplayTableRowGroup:
			builder.AddBodyChild(child)
		case DisplayTableRow:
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
	for _, ov := range builder.grid.ColJunctionOverlap {
		tableMinMax.Min -= ov
		tableMinMax.Max -= ov
	}
	tableMinMax.Min -= builder.grid.LeftEdgeOverlap + builder.grid.RightEdgeOverlap
	tableMinMax.Max -= builder.grid.LeftEdgeOverlap + builder.grid.RightEdgeOverlap

	// Add padding and borders.
	tableMinMax.Min += parentDecorX
	tableMinMax.Max += parentDecorX

	if space.IsFixedInlineSize {
		resolvedInlineSize = space.AvailableSize.Width
	} else {
		switch comp.Width.Kind() {
		case KindPercent:
			resolvedInlineSize = space.ContainerSpace.Width.Percent(comp.Width.PercentValue())
		case KindLength:
			resolvedInlineSize = comp.Width.LengthValue()
		case KindAuto:
			resolvedInlineSize = min(max(tableMinMax.Min, space.AvailableSize.Width), tableMinMax.Max)
		case KindContent:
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
	sectionInsetX := border.Left + padding.Left - builder.grid.LeftEdgeOverlap
	childAvailWidthBase := resolvedInlineSize - parentDecorX + builder.grid.LeftEdgeOverlap + builder.grid.RightEdgeOverlap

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

		if sectionNode.LayoutStyle().Display == DisplayTableRow {
			var rowData *tableRowGrid
			if rowIdx < len(builder.grid.Rows) {
				rowData = &builder.grid.Rows[rowIdx]
			}
			childFrag = tableRowAlgo.LayoutWithData(ctx, sectionNode, childSpace, builder, builder.colWidths, rowData)
			rowIdx++
		} else {
			var rowsData []tableRowGrid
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

	bottomDecor := border.Bottom + padding.Bottom
	if builder.collapsed && padding.Bottom == 0 && !builder.atTableTop && builder.lastRowBottomEdge.width > 0 && border.Bottom > 0 {
		bottomDecor -= min(builder.lastRowBottomEdge.width, border.Bottom)
		if builder.lastNonEmptyRow != nil && allColsBeatTableBottom(builder.grid, builder.lastNonEmptyRow, borderEdgeOf(comp, EdgeBottom)) {
			builder.tableSuppressed |= EdgeBottom
		}
	}
	builder.AdvanceBlockOffset(bottomDecor)
	builder.boxBuilder.SetSuppressedBorders(builder.tableSuppressed)

	if space.IsFixedBlockSize {
		builder.SetBlockSize(space.AvailableSize.Height)
	} else {
		resolvedHeight := builder.CurrentBlockOffset()
		if comp.Height.Kind() == KindLength {
			resolvedHeight = max(resolvedHeight, comp.Height.LengthValue())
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
		display := child.LayoutStyle().Display
		switch display {
		case DisplayTableHeaderGroup:
			builder.AddHeaderChild(child)
		case DisplayTableFooterGroup:
			builder.AddFooterChild(child)
		case DisplayTableRowGroup:
			builder.AddBodyChild(child)
		case DisplayTableRow:
			builder.AddRowChild(child)
		default:
			builder.AddNonRowChild(child)
		}
	}
	builder.BuildGrid(ctx)

	comp := node.LayoutStyle()
	colMinMax := builder.colMinMax
	borderX := comp.BorderWidth
	parentDecorX := borderX.Left + borderX.Right + comp.Padding.Left + comp.Padding.Right
	var tableMinMax MinMaxSizes
	for _, m := range colMinMax {
		tableMinMax.Min += m.Min
		tableMinMax.Max += m.Max
	}

	for _, ov := range builder.grid.ColJunctionOverlap {
		tableMinMax.Min -= ov
		tableMinMax.Max -= ov
	}
	tableMinMax.Min -= builder.grid.LeftEdgeOverlap + builder.grid.RightEdgeOverlap
	tableMinMax.Max -= builder.grid.LeftEdgeOverlap + builder.grid.RightEdgeOverlap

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
	cellIdx          int
	cellWidth        Unit
	cellAvailWidth   Unit
	effectiveRowSpan int
	xOffset          Unit
	space            ConstraintSpace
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
	cell tableCellGrid,
	colWidths []Unit,
	overlap []Unit,
	colLeftEdges []borderEdge,
	colRightEdges []borderEdge,
	leftEdgeOverlap Unit,
	rightEdgeOverlap Unit,
) (cellWidth, xOffset Unit) {
	numCols := len(colWidths)
	colStart := cell.ColStart
	colEnd := colStart + cell.ColSpan - 1

	var xStart Unit
	for c := 0; c < colStart && c < numCols; c++ {
		xStart += colWidths[c]
		if c < len(overlap) {
			xStart -= overlap[c]
		}
	}

	xEnd := xStart
	for c := colStart; c <= colEnd && c < numCols; c++ {
		xEnd += colWidths[c]
	}
	if cell.ColSpan > 1 {
		for j := colStart; j < colEnd && j < len(overlap); j++ {
			xEnd -= overlap[j]
		}
	}

	var cellEdges Edges
	if cell.Node != nil && cell.Node.LayoutStyle() != nil {
		cellEdges = cell.Node.LayoutStyle().BorderWidth
	}

	switch {
	case colStart == 0:
		if leftEdgeOverlap > 0 && cellEdges.Left < leftEdgeOverlap {
			xStart += leftEdgeOverlap - cellEdges.Left
		}
	case colStart-1 < len(overlap) && overlap[colStart-1] > 0:
		ov := overlap[colStart-1]
		if cellEdges.Left == 0 {
			xStart += ov
		} else if colStart-1 < len(colRightEdges) {
			neighborRight := colRightEdges[colStart-1].width
			if neighborRight > 0 {
				rowOv := min(neighborRight, cellEdges.Left)
				xStart += max(0, ov-rowOv)
			}
		}
	}

	if colEnd == numCols-1 {
		if rightEdgeOverlap > 0 && cellEdges.Right < rightEdgeOverlap {
			xEnd -= rightEdgeOverlap - cellEdges.Right
		}
	} else if colEnd < numCols-1 && colEnd < len(overlap) && overlap[colEnd] > 0 {
		ov := overlap[colEnd]
		if cellEdges.Right == 0 && colEnd+1 < len(colLeftEdges) && colLeftEdges[colEnd+1].width > 0 {
			xEnd -= ov
		}
	}

	return max(0, xEnd-xStart), xStart
}

func tableEdgeOverlaps(tableBuilder *TableFragmentBuilder) (overlap []Unit, leftEdgeOverlap, rightEdgeOverlap Unit) {
	if tableBuilder == nil || !tableBuilder.collapsed {
		return nil, 0, 0
	}
	return tableBuilder.grid.ColJunctionOverlap, tableBuilder.grid.LeftEdgeOverlap, tableBuilder.grid.RightEdgeOverlap
}

func (a *TableSectionAlgorithm) LayoutWithData(ctx *Context, node Node, space ConstraintSpace, tableBuilder *TableFragmentBuilder, colWidths []Unit, rowsData []tableRowGrid) *Fragment {
	defer ctx.Begin("Layout(TableSection)")()

	comp := node.LayoutStyle()
	border := comp.BorderWidth
	padding := comp.Padding

	builder := AcquireBoxFragmentBuilder(node, space)
	if space.IsFixedInlineSize {
		builder.SetInlineSize(space.AvailableSize.Width)
	}

	var rowNodesBuf [16]Node
	var rowNodes []Node
	if tableBuilder != nil {
		rowNodes = tableBuilder.secRowNodes[:0]
	} else {
		rowNodes = rowNodesBuf[:0]
	}
	for rowNode := node.FirstLayoutChild(); rowNode != nil; rowNode = node.NextLayoutSibling(rowNode) {
		rowNodes = append(rowNodes, rowNode)
	}
	if tableBuilder != nil {
		tableBuilder.secRowNodes = rowNodes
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

	collapsed := tableBuilder != nil && tableBuilder.collapsed
	overlap, leftEdgeOverlap, rightEdgeOverlap := tableEdgeOverlaps(tableBuilder)

	childAvailWidth := max(0, space.AvailableSize.Width-border.Left-border.Right-padding.Left-padding.Right)
	availContentHeight := max(0, space.AvailableSize.Height-(border.Top+border.Bottom+padding.Top+padding.Bottom))

	var rowHeightsBuf [16]Unit
	var rowShiftsBuf [16]Unit
	var rowTopEdgeBuf [16]borderEdge
	var rowBottomEdgeBuf [16]borderEdge
	var rowHasSpanTopBuf [16]bool
	var rowPadBottomBuf [16]Unit
	var rowMeasureStartBuf [16]int
	var rowMeasureEndBuf [16]int

	var rowHeights, interRowShifts, rowPadBottom []Unit
	var rowTopEdge, rowBottomEdge []borderEdge
	var rowMeasureStart, rowMeasureEnd []int
	var rowHasSpanTop []bool
	if tableBuilder != nil {
		rowHeights = reuseSlice(tableBuilder.secRowHeights, numRows)
		interRowShifts = reuseSlice(tableBuilder.secInterRowShifts, numRows)
		rowTopEdge = reuseSlice(tableBuilder.secRowTopEdge, numRows)
		rowBottomEdge = reuseSlice(tableBuilder.secRowBottomEdge, numRows)
		rowHasSpanTop = reuseSlice(tableBuilder.secRowHasSpanTop, numRows)
		rowPadBottom = reuseSlice(tableBuilder.secRowPadBottom, numRows)
		rowMeasureStart = reuseSlice(tableBuilder.secRowMeasureStart, numRows)
		rowMeasureEnd = reuseSlice(tableBuilder.secRowMeasureEnd, numRows)
		tableBuilder.secRowHeights = rowHeights
		tableBuilder.secInterRowShifts = interRowShifts
		tableBuilder.secRowTopEdge = rowTopEdge
		tableBuilder.secRowBottomEdge = rowBottomEdge
		tableBuilder.secRowHasSpanTop = rowHasSpanTop
		tableBuilder.secRowPadBottom = rowPadBottom
		tableBuilder.secRowMeasureStart = rowMeasureStart
		tableBuilder.secRowMeasureEnd = rowMeasureEnd
	} else if numRows <= len(rowHeightsBuf) {
		rowHeights = rowHeightsBuf[:numRows]
		interRowShifts = rowShiftsBuf[:numRows]
		rowTopEdge = rowTopEdgeBuf[:numRows]
		rowBottomEdge = rowBottomEdgeBuf[:numRows]
		rowHasSpanTop = rowHasSpanTopBuf[:numRows]
		rowPadBottom = rowPadBottomBuf[:numRows]
		rowMeasureStart = rowMeasureStartBuf[:numRows]
		rowMeasureEnd = rowMeasureEndBuf[:numRows]
	} else {
		rowHeights = make([]Unit, numRows)
		interRowShifts = make([]Unit, numRows)
		rowTopEdge = make([]borderEdge, numRows)
		rowBottomEdge = make([]borderEdge, numRows)
		rowHasSpanTop = make([]bool, numRows)
		rowPadBottom = make([]Unit, numRows)
		rowMeasureStart = make([]int, numRows)
		rowMeasureEnd = make([]int, numRows)
	}

	var measuresBuf [32]tableCellMeasure
	var measures []tableCellMeasure
	estCells := numRows * max(1, len(colWidths))
	if tableBuilder != nil {
		if cap(tableBuilder.secMeasures) < estCells {
			tableBuilder.secMeasures = make([]tableCellMeasure, 0, estCells)
		}
		measures = tableBuilder.secMeasures[:0]
	} else if estCells > len(measuresBuf) {
		measures = make([]tableCellMeasure, 0, estCells)
	} else {
		measures = measuresBuf[:0]
	}

	var spanEntriesBuf [8]tableSpanEntry
	var spanEntries []tableSpanEntry
	if tableBuilder != nil {
		spanEntries = tableBuilder.secSpanEntries[:0]
	} else {
		spanEntries = spanEntriesBuf[:0]
	}

	// Pass 1: Measure every cell at its column width and determine natural row heights
	// from RowSpan == 1 cells (so RowSpan > 1 cells do not bloat their starting row).
	var usedHeight Unit
	for r := range numRows {
		rowNode := rowNodes[r]
		rowInsets := tableRowInsets(ctx, rowNode, collapsed)
		rowPadBottom[r] = rowInsets.Top + rowInsets.Bottom

		if r < len(rowsData) {
			rowTopEdge[r] = rowsData[r].TopEdge
			rowBottomEdge[r] = rowsData[r].BottomEdge
		} else {
			rs := rowNode.LayoutStyle()
			rowTopEdge[r] = borderEdgeOf(rs, EdgeTop)
			rowBottomEdge[r] = borderEdgeOf(rs, EdgeBottom)
		}
		if collapsed && r > 0 && rowHeights[r-1] > 0 && rowBottomEdge[r-1].width > 0 && rowTopEdge[r].width > 0 {
			usedHeight -= min(rowBottomEdge[r-1].width, rowTopEdge[r].width)
		}

		rowMeasureStart[r] = len(measures)
		var maxSingleCellHeight Unit
		rowAvailHeight := max(0, availContentHeight-usedHeight)

		measureRowCells := func() {
			rowLeftEdges := rowsData[r].ColLeftEdges
			rowRightEdges := rowsData[r].ColRightEdges
			var mergedLeftBuf [16]borderEdge
			var mergedRightBuf [16]borderEdge
			for ci, cell := range rowsData[r].Cells {
				effSpan := max(min(cell.RowSpan, numRows-r), 1)
				cellLeftEdges := rowLeftEdges
				cellRightEdges := rowRightEdges
				if effSpan > 1 && len(rowLeftEdges) > 0 {
					var mLeft, mRight []borderEdge
					if len(rowLeftEdges) <= len(mergedLeftBuf) {
						mLeft = mergedLeftBuf[:len(rowLeftEdges)]
						mRight = mergedRightBuf[:len(rowRightEdges)]
					} else {
						mLeft = make([]borderEdge, len(rowLeftEdges))
						mRight = make([]borderEdge, len(rowRightEdges))
					}
					copy(mLeft, rowLeftEdges)
					copy(mRight, rowRightEdges)
					endR := min(r+effSpan, len(rowsData))
					for k := r + 1; k < endR; k++ {
						for c := 0; c < len(mLeft) && c < len(rowsData[k].ColLeftEdges); c++ {
							mLeft[c] = maxBorderEdge(mLeft[c], rowsData[k].ColLeftEdges[c])
						}
						for c := 0; c < len(mRight) && c < len(rowsData[k].ColRightEdges); c++ {
							mRight[c] = maxBorderEdge(mRight[c], rowsData[k].ColRightEdges[c])
						}
					}
					cellLeftEdges = mLeft
					cellRightEdges = mRight
				}

				cellWidth, xOffset := computeCellHorizontalGeometry(cell, colWidths, overlap, cellLeftEdges, cellRightEdges, leftEdgeOverlap, rightEdgeOverlap)
				childMargin := cell.Node.LayoutStyle().Margin
				cellAvailWidth := max(0, cellWidth-childMargin.Left-childMargin.Right)

				var cellSuppressed EdgeMask
				if collapsed {
					cellSuppressed = cell.SuppressedBorders
				}
				cellSpace := ConstraintSpace{
					AvailableSize:     Size{Width: cellAvailWidth, Height: rowAvailHeight},
					ContainingSpace:   Size{Width: cellWidth, Height: rowAvailHeight},
					ContainerSpace:    Size{Width: cellAvailWidth, Height: rowAvailHeight},
					IsFixedInlineSize: true,
					SuppressedBorders: cellSuppressed,
					TablePerimeter:    cell.perimeter,
				}
				cellFrag := GetAlgorithm(cell.Node).Layout(ctx, cell.Node, cellSpace)

				if effSpan == 1 {
					if cellFrag.Size.Height > maxSingleCellHeight {
						maxSingleCellHeight = cellFrag.Size.Height
					}
				} else {
					if cell.Node.LayoutStyle().BorderWidth.Top > 0 {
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
					cellIdx:          ci,
					cellWidth:        cellWidth,
					cellAvailWidth:   cellAvailWidth,
					effectiveRowSpan: effSpan,
					xOffset:          xOffset,
					space:            cellSpace,
					frag:             cellFrag,
				})
			}
		}

		if r < len(rowsData) {
			measureRowCells()
		}
		rowMeasureEnd[r] = len(measures)
		rowHeights[r] = maxSingleCellHeight + rowPadBottom[r]
		usedHeight += rowHeights[r]
	}
	if tableBuilder != nil {
		tableBuilder.secMeasures = measures
		tableBuilder.secSpanEntries = spanEntries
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
		if collapsed && r > 0 && rowHeights[r-1] > 0 && rowBottomEdge[r-1].width > 0 && rowTopEdge[r].width > 0 &&
			(rowHeights[r] > 0 || rowHasSpanTop[r]) {
			interRowShifts[r] = -min(rowBottomEdge[r-1].width, rowTopEdge[r].width)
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
	// RowSpan > 1 cells whose spanned height differs from natural height), resolve
	// vertical & row-level SuppressedBorders if row emptiness changed after layout,
	// and assemble rows.
	needReResolveSuppression := false
	if collapsed && tableBuilder != nil {
		for r := range numRows {
			if r < len(rowsData) {
				gr := rowsData[r].GlobalRow
				hasVisualRow := rowHeights[r] > 0 || rowHasSpanTop[r]
				if gr < len(tableBuilder.grid.IsEmptyRow) && hasVisualRow == tableBuilder.grid.IsEmptyRow[gr] {
					needReResolveSuppression = true
					break
				}
			}
		}
	}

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

		if collapsed && r < len(rowsData) {
			row := &rowsData[r]
			if row.GlobalRow == 0 && row.TopEdge.width > 0 {
				rowSpace.TablePerimeter |= EdgeTop
			}
			if row.GlobalRow+1 == len(tableBuilder.grid.Rows) && row.BottomEdge.width > 0 {
				rowSpace.TablePerimeter |= EdgeBottom
			}
			if len(row.ColLeftEdges) > 0 && row.ColLeftEdges[0].width > 0 {
				rowSpace.TablePerimeter |= EdgeLeft
			}
			if n := len(row.ColRightEdges); n > 0 && row.ColRightEdges[n-1].width > 0 {
				rowSpace.TablePerimeter |= EdgeRight
			}
		}
		rowBuilder := AcquireBoxFragmentBuilder(rowNode, rowSpace)
		if rowSpace.IsFixedInlineSize {
			rowBuilder.SetInlineSize(rowSpace.AvailableSize.Width)
		}
		rowInsets := tableRowInsets(ctx, rowNode, collapsed)

		var shift Unit
		var prevRow *tableRowGrid
		var collapsedAgainstTableTop bool

		collapseFirstRow := func() {
			var botEdge borderEdge
			if rowHeights[0] > 0 {
				botEdge = rowBottomEdge[0]
			}
			wasAtTop := tableBuilder.atTableTop
			shift = tableBuilder.AdjustRowOffset(rowTopEdge[0], botEdge)
			if shift < 0 {
				if wasAtTop {
					collapsedAgainstTableTop = true
				} else {
					prevRow = tableBuilder.lastNonEmptyRow
				}
			}
		}

		positionFirstRow := func() {
			if tableBuilder != nil && (rowHeights[0] > 0 || rowHasSpanTop[0]) {
				if !tableBuilder.prevSectionHasBottomGap && border.Top == 0 && padding.Top == 0 {
					collapseFirstRow()
				} else if rowHeights[0] > 0 {
					tableBuilder.lastRowBottomEdge = rowBottomEdge[0]
					tableBuilder.atTableTop = false
				}
			}
		}

		if r == 0 {
			positionFirstRow()
		} else {
			shift = interRowShifts[r]
			if shift < 0 && rowHeights[r-1] > 0 && r-1 < len(rowsData) {
				prevRow = &rowsData[r-1]
			}
			if tableBuilder != nil && rowHeights[r] > 0 {
				tableBuilder.lastRowBottomEdge = rowBottomEdge[r]
				tableBuilder.atTableTop = false
			}
		}
		rowY := builder.CurrentBlockOffset() + shift

		var rowData *tableRowGrid
		if r < len(rowsData) {
			rowData = &rowsData[r]
		}
		if collapsed && rowData != nil && (rowHeights[r] > 0 || rowHasSpanTop[r]) {
			if needReResolveSuppression {
				rowData.SuppressedBorders &^= EdgeTop | EdgeBottom
				for ci := range rowData.Cells {
					rowData.Cells[ci].SuppressedBorders &^= EdgeTop | EdgeBottom
				}
				resolveRowSuppression(tableBuilder, rowData, prevRow, collapsedAgainstTableTop, rowHeights[r] > 0)
			}
			rowBuilder.SetSuppressedBorders(rowData.SuppressedBorders)
		}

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

			var cellMask EdgeMask
			if collapsed && rowData != nil && cm.cellIdx < len(rowData.Cells) {
				cellMask = rowData.Cells[cm.cellIdx].SuppressedBorders
			}

			cellFrag := cm.frag
			usedSpace := cm.space
			if cellFrag.Size.Height != targetHeight {
				usedSpace = ConstraintSpace{
					AvailableSize:     Size{Width: cm.cellAvailWidth, Height: targetHeight},
					ContainingSpace:   Size{Width: cm.cellWidth, Height: targetHeight},
					ContainerSpace:    Size{Width: cm.cellAvailWidth, Height: targetHeight},
					IsFixedInlineSize: true,
					IsFixedBlockSize:  true,
					SuppressedBorders: cellMask,
					TablePerimeter:    cm.space.TablePerimeter,
				}
				cellFrag = GetAlgorithm(cm.cell.Node).Layout(ctx, cm.cell.Node, usedSpace)
			}

			if collapsed && cellFrag.SuppressedBorders != cellMask {
				copied := *cellFrag
				copied.SuppressedBorders = cellMask
				cellFrag = &copied
				if cm.cell.Node != nil {
					ctx.storeLayout(cm.cell.Node, usedSpace, cellFrag)
				}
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

		if tableBuilder != nil && rowHeights[r] > 0 && rowData != nil {
			tableBuilder.lastNonEmptyRow = rowData
		}

		builder.AdvanceBlockOffset(shift)
		builder.AddChild(rowFrag, Point{X: 0, Y: rowY})
		builder.AdvanceBlockOffset(rowFrag.Size.Height)
	}

	if tableBuilder != nil {
		tableBuilder.prevSectionHasBottomGap = border.Bottom > 0 || padding.Bottom > 0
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

func resolveRowSuppression(
	tb *TableFragmentBuilder,
	rowData *tableRowGrid,
	prevRow *tableRowGrid,
	collapsedAgainstTableTop bool,
	rowHasHeight bool,
) {
	if tb == nil || rowData == nil {
		return
	}
	grid := tb.grid
	numCols := grid.NumCols
	numRows := len(grid.Rows)
	if numCols == 0 || numRows == 0 {
		return
	}
	tableComp := tb.node.LayoutStyle()
	rowComp := rowData.Node.LayoutStyle()
	gr := rowData.GlobalRow

	// 1. Top seam of rowData: against table.Top or prevRow.Bottom.

	resolvePreviousRow := func() {
		// Top neighbor is prevRow.
		for ci := range rowData.Cells {
			cell := &rowData.Cells[ci]
			cTop := borderEdgeOf(cell.Node.LayoutStyle(), EdgeTop)
			if cTop.width == 0 {
				continue
			}
			allBeaten := true
			for c := cell.ColStart; c < cell.ColStart+cell.ColSpan && c < numCols; c++ {
				topRef := grid.CellAt[prevRow.GlobalRow*numCols+c]
				var tEdge borderEdge
				if topRef.idx >= 0 {
					topCell := &grid.Rows[topRef.row].Cells[topRef.idx]
					if topRef.row+topCell.RowSpan-1 == prevRow.GlobalRow {
						tEdge = borderEdgeOf(topCell.Node.LayoutStyle(), EdgeBottom)
					}
				}
				if tEdge.width == 0 {
					tEdge = borderEdgeOf(prevRow.Node.LayoutStyle(), EdgeBottom)
				}
				if tEdge.width == 0 || !borderWins(tEdge, cTop) {
					allBeaten = false
					break
				}
			}
			if allBeaten {
				cell.SuppressedBorders |= EdgeTop
			}
		}
		if rowComp.BorderWidth.Top > 0 && prevRow.BottomEdge.width > 0 && borderWins(prevRow.BottomEdge, borderEdgeOf(rowComp, EdgeTop)) {
			rowData.SuppressedBorders |= EdgeTop
		}
	}

	resolveTableTop := func() {
		tTop := borderEdgeOf(tableComp, EdgeTop)
		allCovered := true
		for c := range numCols {
			ref := grid.CellAt[gr*numCols+c]
			if ref.idx < 0 || ref.row != gr {
				allCovered = false

				continue
			}
			cTop := borderEdgeOf(grid.Rows[ref.row].Cells[ref.idx].Node.LayoutStyle(), EdgeTop)
			if cTop.width == 0 || !borderWins(cTop, tTop) {
				allCovered = false
			}
		}
		if allCovered {
			tb.tableSuppressed |= EdgeTop
		} else if rowComp.BorderWidth.Top > 0 && borderWins(borderEdgeOf(rowComp, EdgeTop), tTop) &&
			rowBottomOrTopCoversAll(rowComp, true) {
			// A bordered row with no gaps beats table.Top when cells didn't cover it.
			tb.tableSuppressed |= EdgeTop
		} else {
			for ci := range rowData.Cells {
				cell := &rowData.Cells[ci]
				cTop := borderEdgeOf(cell.Node.LayoutStyle(), EdgeTop)
				if cTop.width > 0 && !borderWinsStrictly(cTop, tTop) {
					cell.SuppressedBorders |= EdgeTop
				}
			}
			if rowComp.BorderWidth.Top > 0 &&
				!borderWinsStrictly(borderEdgeOf(rowComp, EdgeTop), tTop) {
				rowData.SuppressedBorders |= EdgeTop
			}
		}
	}

	if collapsedAgainstTableTop && tableComp.Padding.Top == 0 && tableComp.BorderWidth.Top > 0 {
		resolveTableTop()
	} else if prevRow != nil {
		resolvePreviousRow()
	}

	// 2. Row (TR) vs its own cells (cell beats row on tie).

	resolveRowTop := func() {
		rTop := borderEdgeOf(rowComp, EdgeTop)
		allCovered := true
		for c := range numCols {
			ref := grid.CellAt[gr*numCols+c]
			if ref.idx < 0 || ref.row != gr {
				allCovered = false
				break
			}
			cTop := borderEdgeOf(grid.Rows[ref.row].Cells[ref.idx].Node.LayoutStyle(), EdgeTop)
			if cTop.width == 0 || !borderWins(cTop, rTop) {
				allCovered = false
				break
			}
		}
		if allCovered {
			rowData.SuppressedBorders |= EdgeTop
		} else if rowData.SuppressedBorders&EdgeTop == 0 {
			for ci := range rowData.Cells {
				cell := &rowData.Cells[ci]
				cTop := borderEdgeOf(cell.Node.LayoutStyle(), EdgeTop)
				if cTop.width > 0 && !borderWinsStrictly(cTop, rTop) {
					cell.SuppressedBorders |= EdgeTop
				}
			}
		}
	}

	if rowComp.BorderWidth.Top > 0 {
		resolveRowTop()
	}

	resolveRowBottom := func() {
		rBot := borderEdgeOf(rowComp, EdgeBottom)
		allCovered := true
		for c := range numCols {
			ref := grid.CellAt[gr*numCols+c]
			if ref.idx < 0 {
				allCovered = false
				break
			}
			cNode := grid.Rows[ref.row].Cells[ref.idx]
			if ref.row+cNode.RowSpan-1 != gr {
				allCovered = false
				break
			}
			cBot := borderEdgeOf(cNode.Node.LayoutStyle(), EdgeBottom)
			if cBot.width == 0 || !borderWins(cBot, rBot) {
				allCovered = false
				break
			}
		}
		if allCovered {
			rowData.SuppressedBorders |= EdgeBottom
		} else {
			for ci := range rowData.Cells {
				cell := &rowData.Cells[ci]
				if cell.RowSpan > 1 {
					continue
				}
				cBot := borderEdgeOf(cell.Node.LayoutStyle(), EdgeBottom)
				if cBot.width > 0 && !borderWinsStrictly(cBot, rBot) {
					cell.SuppressedBorders |= EdgeBottom
				}
			}
		}
	}

	if rowComp.BorderWidth.Bottom > 0 {
		resolveRowBottom()
	}

	resolveRowLeft := func() {
		rLeft := borderEdgeOf(rowComp, EdgeLeft)
		ref := grid.CellAt[gr*numCols]
		covered := false
		if ref.idx >= 0 {
			cLeft := borderEdgeOf(grid.Rows[ref.row].Cells[ref.idx].Node.LayoutStyle(), EdgeLeft)
			if cLeft.width > 0 && borderWins(cLeft, rLeft) {
				covered = true
			}
		}
		if covered || (tableComp.Padding.Left == 0 && tableComp.BorderWidth.Left > 0 && borderWins(borderEdgeOf(tableComp, EdgeLeft), rLeft)) {
			rowData.SuppressedBorders |= EdgeLeft
		} else {
			for ci := range rowData.Cells {
				cell := &rowData.Cells[ci]
				if cell.ColStart != 0 {
					continue
				}
				cLeft := borderEdgeOf(cell.Node.LayoutStyle(), EdgeLeft)
				if cLeft.width > 0 && !borderWinsStrictly(cLeft, rLeft) {
					cell.SuppressedBorders |= EdgeLeft
				}
			}
		}
	}

	if rowComp.BorderWidth.Left > 0 {
		resolveRowLeft()
	}

	resolveRowRight := func() {
		rRight := borderEdgeOf(rowComp, EdgeRight)
		ref := grid.CellAt[gr*numCols+numCols-1]
		covered := false
		if ref.idx >= 0 {
			cRight := borderEdgeOf(grid.Rows[ref.row].Cells[ref.idx].Node.LayoutStyle(), EdgeRight)
			if cRight.width > 0 && borderWins(cRight, rRight) {
				covered = true
			}
		}
		if covered || (tableComp.Padding.Right == 0 && tableComp.BorderWidth.Right > 0 && borderWins(borderEdgeOf(tableComp, EdgeRight), rRight)) {
			rowData.SuppressedBorders |= EdgeRight
		} else {
			for ci := range rowData.Cells {
				cell := &rowData.Cells[ci]
				if cell.ColStart+cell.ColSpan-1 != numCols-1 {
					continue
				}
				cRight := borderEdgeOf(cell.Node.LayoutStyle(), EdgeRight)
				if cRight.width > 0 && !borderWinsStrictly(cRight, rRight) {
					cell.SuppressedBorders |= EdgeRight
				}
			}
		}
	}

	if rowComp.BorderWidth.Right > 0 {
		resolveRowRight()
	}

	// 3. Bottom seam of cells ending in rowData (or spanned cells starting here) against next non-empty row or table.Bottom.
	for ci := range rowData.Cells {
		cell := &rowData.Cells[ci]
		cBot := borderEdgeOf(cell.Node.LayoutStyle(), EdgeBottom)
		if cBot.width == 0 {
			continue
		}
		endGlobalRow := gr + cell.RowSpan - 1
		if endGlobalRow >= numRows {
			endGlobalRow = numRows - 1
		}
		nextRow := findNextCollapsedRow(grid, endGlobalRow)

		compareNextRow := func() {
			allBeaten := true
			for c := cell.ColStart; c < cell.ColStart+cell.ColSpan && c < numCols; c++ {
				botRef := grid.CellAt[nextRow.GlobalRow*numCols+c]
				var bEdge borderEdge
				if botRef.idx >= 0 && botRef.row == nextRow.GlobalRow {
					bEdge = borderEdgeOf(grid.Rows[botRef.row].Cells[botRef.idx].Node.LayoutStyle(), EdgeTop)
				}
				if bEdge.width == 0 {
					bEdge = borderEdgeOf(nextRow.Node.LayoutStyle(), EdgeTop)
				}
				if bEdge.width == 0 || borderWins(cBot, bEdge) {
					allBeaten = false
					break
				}
			}
			if allBeaten {
				cell.SuppressedBorders |= EdgeBottom
			}
		}

		if nextRow != nil {
			compareNextRow()
		} else if rowHasHeight || cell.RowSpan > 1 {
			if isLastNonEmptyTableRow(grid, endGlobalRow) && tableComp.Padding.Bottom == 0 && tableComp.BorderWidth.Bottom > 0 {
				tBot := borderEdgeOf(tableComp, EdgeBottom)
				if !allColsBeatTableBottom(grid, &grid.Rows[endGlobalRow], tBot) && !borderWinsStrictly(cBot, tBot) {
					cell.SuppressedBorders |= EdgeBottom
				}
			}
		}
	}

	// Bottom seam of rowData itself against nextRow or table.Bottom.

	resolveBottomSeam := func() {
		nextRow := findNextCollapsedRow(grid, gr)
		if nextRow != nil {
			if nextRow.TopEdge.width > 0 && !borderWins(borderEdgeOf(rowComp, EdgeBottom), nextRow.TopEdge) {
				rowData.SuppressedBorders |= EdgeBottom
			}
		} else if isLastNonEmptyTableRow(grid, gr) && tableComp.Padding.Bottom == 0 && tableComp.BorderWidth.Bottom > 0 {
			tBot := borderEdgeOf(tableComp, EdgeBottom)
			if !allColsBeatTableBottom(grid, rowData, tBot) && !borderWinsStrictly(borderEdgeOf(rowComp, EdgeBottom), tBot) {
				rowData.SuppressedBorders |= EdgeBottom
			}
		}
	}

	if rowHasHeight && rowComp.BorderWidth.Bottom > 0 && rowData.SuppressedBorders&EdgeBottom == 0 {
		resolveBottomSeam()
	}
}

func rowBottomOrTopCoversAll(rowComp *Style, isTop bool) bool {
	if isTop {
		return rowComp.BorderWidth.Top > 0
	}
	return rowComp.BorderWidth.Bottom > 0
}

func findNextCollapsedRow(grid tableGrid, afterGlobalRow int) *tableRowGrid {
	if afterGlobalRow < 0 || afterGlobalRow >= len(grid.Rows) {
		return nil
	}
	cur := &grid.Rows[afterGlobalRow]
	for idx := afterGlobalRow + 1; idx < len(grid.Rows); idx++ {
		cand := &grid.Rows[idx]
		if cand.SectionIndex != cur.SectionIndex && (cur.SectionHasBottomGap || cand.SectionHasTopGap) {
			return nil
		}
		if idx < len(grid.IsEmptyRow) && grid.IsEmptyRow[idx] {
			continue
		}
		return cand
	}
	return nil
}

func isLastNonEmptyTableRow(grid tableGrid, globalRow int) bool {
	for idx := globalRow + 1; idx < len(grid.Rows); idx++ {
		if idx >= len(grid.IsEmptyRow) || !grid.IsEmptyRow[idx] {
			return false
		}
	}
	return true
}

func allColsBeatTableBottom(grid tableGrid, lastRow *tableRowGrid, tBot borderEdge) bool {
	numCols := grid.NumCols
	if lastRow == nil || numCols == 0 || tBot.width == 0 {
		return false
	}
	gr := lastRow.GlobalRow
	rowStyle := lastRow.Node.LayoutStyle()
	for c := range numCols {
		ref := grid.CellAt[gr*numCols+c]
		if ref.idx >= 0 {
			cell := grid.Rows[ref.row].Cells[ref.idx]
			if ref.row+cell.RowSpan-1 == gr {
				cBot := borderEdgeOf(cell.Node.LayoutStyle(), EdgeBottom)
				if cBot.width > 0 && borderWins(cBot, tBot) {
					continue
				}
			}
		}
		if rowStyle != nil && rowStyle.BorderWidth.Bottom > 0 && borderWins(borderEdgeOf(rowStyle, EdgeBottom), tBot) {
			continue
		}
		return false
	}
	return true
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

	collapsed := tableBuilder != nil && tableBuilder.collapsed
	builder := AcquireBoxFragmentBuilder(node, space)
	if space.IsFixedInlineSize {
		builder.SetInlineSize(space.AvailableSize.Width)
	}
	rowInsets := tableRowInsets(ctx, node, collapsed)
	builder.SetBlockOffset(rowInsets.Top)

	var maxCellHeight Unit

	layoutCells := func() {
		overlap, leftEdgeOverlap, rightEdgeOverlap := tableEdgeOverlaps(tableBuilder)
		colLeftEdges := rowData.ColLeftEdges
		colRightEdges := rowData.ColRightEdges

		var measuresBuf [8]tableCellMeasure
		measures := measuresBuf[:0]
		for ci, cell := range rowData.Cells {
			cellWidth, xOffset := computeCellHorizontalGeometry(cell, colWidths, overlap, colLeftEdges, colRightEdges, leftEdgeOverlap, rightEdgeOverlap)
			childMargin := cell.Node.LayoutStyle().Margin
			cellAvailWidth := max(0, cellWidth-childMargin.Left-childMargin.Right)

			var cellSuppressed EdgeMask
			if collapsed {
				cellSuppressed = cell.SuppressedBorders
			}
			childSpace := ConstraintSpace{
				AvailableSize:     Size{Width: cellAvailWidth, Height: space.AvailableSize.Height},
				ContainingSpace:   Size{Width: cellWidth, Height: space.AvailableSize.Height},
				ContainerSpace:    Size{Width: cellAvailWidth, Height: space.AvailableSize.Height},
				IsFixedInlineSize: true,
				SuppressedBorders: cellSuppressed,
				TablePerimeter:    cell.perimeter,
			}

			childAlgo := GetAlgorithm(cell.Node)
			childFrag := childAlgo.Layout(ctx, cell.Node, childSpace)

			measures = append(measures, tableCellMeasure{
				cell:           cell,
				cellIdx:        ci,
				cellWidth:      cellWidth,
				cellAvailWidth: cellAvailWidth,
				xOffset:        xOffset,
				space:          childSpace,
				frag:           childFrag,
			})
			if childFrag.Size.Height > maxCellHeight {
				maxCellHeight = childFrag.Size.Height
			}
		}

		for _, cm := range measures {
			cellFrag := cm.frag
			usedSpace := cm.space
			var cellMask EdgeMask
			if collapsed && cm.cellIdx < len(rowData.Cells) {
				cellMask = rowData.Cells[cm.cellIdx].SuppressedBorders
			}
			if cm.cell.RowSpan == 1 && cellFrag.Size.Height != maxCellHeight {
				usedSpace = ConstraintSpace{
					AvailableSize:     Size{Width: cm.cellAvailWidth, Height: maxCellHeight},
					ContainingSpace:   Size{Width: cm.cellWidth, Height: maxCellHeight},
					ContainerSpace:    Size{Width: cm.cellAvailWidth, Height: maxCellHeight},
					IsFixedInlineSize: true,
					IsFixedBlockSize:  true,
					SuppressedBorders: cellMask,
					TablePerimeter:    cm.space.TablePerimeter,
				}
				cellFrag = GetAlgorithm(cm.cell.Node).Layout(ctx, cm.cell.Node, usedSpace)
			}
			if collapsed && cellFrag.SuppressedBorders != cellMask {
				copied := *cellFrag
				copied.SuppressedBorders = cellMask
				cellFrag = &copied
				if cm.cell.Node != nil {
					ctx.storeLayout(cm.cell.Node, usedSpace, cellFrag)
				}
			}
			builder.AddChild(cellFrag, Pt(cm.xOffset+rowInsets.Left, builder.CurrentBlockOffset()))
		}
	}

	if rowData != nil {
		layoutCells()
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
	style Style

	children []Node

	cachedSpace ConstraintSpace
}

var _ Node = (*anonymousTableSection)(nil)

func (a *anonymousTableSection) LayoutStyle() *Style {
	return &a.style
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
	style Style

	children    []Node
	cachedSpace ConstraintSpace
}

var _ Node = (*anonymousTableRow)(nil)

func (a *anonymousTableRow) LayoutStyle() *Style {
	return &a.style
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

func tableRowInsets(ctx *Context, row Node, collapsed bool) Edges {
	s := row.LayoutStyle()
	if collapsed {
		return Edges{Bottom: Unit(s.Padding.Bottom)}
	}
	return ctx.metrics().ResolveDecorations(row, false, false).Insets
}
