package layout

import (
	"math"
	"sync"
)

type borderEdge struct {
	width Unit
	prec  uint8
}

func borderEdgeOf(s *Style, side EdgeMask) borderEdge {
	if s == nil {
		return borderEdge{}
	}
	switch side {
	case EdgeTop:
		return borderEdge{width: s.BorderWidth.Top, prec: s.BorderPrecedence.Top}
	case EdgeRight:
		return borderEdge{width: s.BorderWidth.Right, prec: s.BorderPrecedence.Right}
	case EdgeBottom:
		return borderEdge{width: s.BorderWidth.Bottom, prec: s.BorderPrecedence.Bottom}
	case EdgeLeft:
		return borderEdge{width: s.BorderWidth.Left, prec: s.BorderPrecedence.Left}
	default:
		return borderEdge{}
	}
}

func borderWins(a, b borderEdge) bool {
	if a.width != b.width {
		return a.width > b.width
	}
	if a.prec != b.prec {
		return a.prec > b.prec
	}
	return true
}

func borderWinsStrictly(a, b borderEdge) bool {
	if a.width != b.width {
		return a.width > b.width
	}
	return a.prec > b.prec
}

func maxBorderEdge(a, b borderEdge) borderEdge {
	if b.width > a.width || (b.width == a.width && b.prec > a.prec) {
		return b
	}
	return a
}

// TableFragmentBuilder manages the mutable state during the two-pass
// table layout algorithm. It handles section grouping, column matrix math,
// and CSS border-collapse overlapping calculations.
type TableFragmentBuilder struct {
	collapsed  bool
	node       Node
	space      ConstraintSpace
	boxBuilder *BoxFragmentBuilder

	// Grouping
	headers         []Node
	bodies          []Node
	footers         []Node
	sections        []Node
	currentAnonBody *anonymousTableSection

	// Sizing and Grid
	grid          tableGrid
	colMinMax     []MinMaxSizes
	colPercent    []float32 // per-column percentage width hint; -1 means no hint
	resolvedWidth Unit
	colWidths     []Unit

	// Pooled scratch buffers reused across table layouts.
	colOccupiedUntil   []int
	allCells           []tableCellGrid
	allLeftEdges       []borderEdge
	allRightEdges      []borderEdge
	secRowNodes        []Node
	secRowHeights      []Unit
	secInterRowShifts  []Unit
	secRowPadBottom    []Unit
	secRowTopEdge      []borderEdge
	secRowBottomEdge   []borderEdge
	secRowHasSpanTop   []bool
	secRowMeasureStart []int
	secRowMeasureEnd   []int
	secMeasures        []tableCellMeasure
	secSpanEntries     []tableSpanEntry

	// Overlap & suppression tracking across sections
	lastRowBottomEdge       borderEdge
	lastNonEmptyRow         *tableRowGrid
	atTableTop              bool
	prevSectionHasBottomGap bool
	tableSuppressed         EdgeMask
}

func growSlice[T any](s []T, n int) []T {
	if cap(s) >= n {
		return s[:n]
	}
	return make([]T, n)
}

func extendSlice[T any](s []T, n int) []T {
	if cap(s) >= n {
		return s[:n]
	}
	next := make([]T, n)
	copy(next, s)
	return next
}

func reuseSlice[T any](s []T, n int) []T {
	if cap(s) >= n {
		s = s[:n]
		clear(s)
		return s
	}
	return make([]T, n)
}

var tableBuilderPool = sync.Pool{
	New: func() any {
		return &TableFragmentBuilder{
			headers:    make([]Node, 0, 1),
			bodies:     make([]Node, 0, 1),
			footers:    make([]Node, 0, 1),
			colMinMax:  make([]MinMaxSizes, 0, 8),
			colPercent: make([]float32, 0, 8),
			colWidths:  make([]Unit, 0, 8),
		}
	},
}

// AcquireTableFragmentBuilder gets a builder from the pool and initializes it.
func AcquireTableFragmentBuilder(node Node, space ConstraintSpace) *TableFragmentBuilder {
	comp := node.LayoutStyle()
	collapsed := comp.BorderCollapse == BorderCollapse

	b := tableBuilderPool.Get().(*TableFragmentBuilder)
	b.node = node
	b.collapsed = collapsed
	b.space = space
	b.boxBuilder = AcquireBoxFragmentBuilder(node, space)

	b.headers = b.headers[:0]
	b.bodies = b.bodies[:0]
	b.footers = b.footers[:0]
	b.sections = b.sections[:0]
	b.currentAnonBody = nil

	b.colMinMax = b.colMinMax[:0]
	b.colPercent = b.colPercent[:0]
	b.resolvedWidth = 0
	b.colWidths = b.colWidths[:0]
	b.allCells = b.allCells[:0]
	b.grid.Reset()

	b.lastRowBottomEdge = borderEdge{}
	if collapsed && comp.Padding.Top == 0 {
		b.lastRowBottomEdge = borderEdgeOf(comp, EdgeTop)
	}
	b.lastNonEmptyRow = nil
	b.atTableTop = true
	b.prevSectionHasBottomGap = false
	b.tableSuppressed = 0

	return b
}

// ReleaseTableFragmentBuilder returns a builder to the pool.
func ReleaseTableFragmentBuilder(b *TableFragmentBuilder) {
	b.node = nil
	b.boxBuilder = nil
	b.currentAnonBody = nil
	b.lastNonEmptyRow = nil
	clear(b.headers)
	b.headers = b.headers[:0]
	clear(b.bodies)
	b.bodies = b.bodies[:0]
	clear(b.footers)
	b.footers = b.footers[:0]
	clear(b.sections)
	b.sections = b.sections[:0]
	clear(b.allCells)
	b.allCells = b.allCells[:0]
	clear(b.secRowNodes)
	b.secRowNodes = b.secRowNodes[:0]
	clear(b.secMeasures)
	b.secMeasures = b.secMeasures[:0]
	b.grid.Reset()
	tableBuilderPool.Put(b)
}

func NewTableFragmentBuilder(node Node, space ConstraintSpace) *TableFragmentBuilder {
	return AcquireTableFragmentBuilder(node, space)
}

// -- Grouping --

func (b *TableFragmentBuilder) flushAnon() {
	if b.currentAnonBody != nil {
		b.bodies = append(b.bodies, b.currentAnonBody)
		b.currentAnonBody = nil
	}
}

func (b *TableFragmentBuilder) AddHeaderChild(node Node) {
	b.flushAnon()
	b.headers = append(b.headers, node)
}

func (b *TableFragmentBuilder) AddFooterChild(node Node) {
	b.flushAnon()
	b.footers = append(b.footers, node)
}

func (b *TableFragmentBuilder) AddBodyChild(node Node) {
	b.flushAnon()
	b.bodies = append(b.bodies, node)
}

func (b *TableFragmentBuilder) AddRowChild(node Node) {
	if b.currentAnonBody == nil {
		b.currentAnonBody = &anonymousTableSection{
			style: anonymousStyle(b.node, DisplayTableRowGroup, Auto()),
		}
	}
	b.currentAnonBody.children = append(b.currentAnonBody.children, node)
}

func (b *TableFragmentBuilder) AddNonRowChild(node Node) {
	if b.currentAnonBody == nil {
		b.currentAnonBody = &anonymousTableSection{
			style: anonymousStyle(b.node, DisplayTableRowGroup, Auto()),
		}
	}
	var anonRow *anonymousTableRow
	if len(b.currentAnonBody.children) > 0 {
		if last, ok := b.currentAnonBody.children[len(b.currentAnonBody.children)-1].(*anonymousTableRow); ok {
			anonRow = last
		}
	}
	if anonRow == nil {
		anonRow = &anonymousTableRow{style: anonymousStyle(b.currentAnonBody, DisplayTableRow, Auto())}
		b.currentAnonBody.children = append(b.currentAnonBody.children, anonRow)
	}
	anonRow.children = append(anonRow.children, node)
}

func (b *TableFragmentBuilder) Sections() []Node {
	b.flushAnon()
	b.sections = b.sections[:0]
	b.sections = append(b.sections, b.headers...)
	b.sections = append(b.sections, b.bodies...)
	b.sections = append(b.sections, b.footers...)
	return b.sections
}

// -- Grid Sizing --

func (b *TableFragmentBuilder) BuildGrid(ctx *Context) {
	sections := b.Sections()

	b.buildTableGrid(sections)
	b.tableSuppressed = b.grid.TableSuppressed

	numCols := b.grid.NumCols
	b.colMinMax = reuseSlice(b.colMinMax, numCols)
	b.colPercent = growSlice(b.colPercent, numCols)
	for i := range b.colPercent {
		b.colPercent[i] = -1 // no hint
	}

	// First pass: single-column cells (intrinsic sizing + percentage hints in one walk).
	for ri := range b.grid.Rows {
		row := &b.grid.Rows[ri]
		for _, cell := range row.Cells {
			if cell.ColSpan != 1 {
				continue
			}
			minMax := effectiveCellMinMax(ctx, cell.Node)
			b.colMinMax[cell.ColStart].Encompass(minMax)
			w := cell.Node.LayoutStyle().Width
			if w.Kind() == KindPercent {
				if pct := w.PercentValue(); b.colPercent[cell.ColStart] < pct {
					b.colPercent[cell.ColStart] = pct
				}
			}
		}
	}

	// Second pass: multi-column spanning cells (skipped when no ColSpan > 1 exists).
	if b.grid.MaxColSpan > 1 {
		for span := 2; span <= b.grid.MaxColSpan; span++ {
			for ri := range b.grid.Rows {
				row := &b.grid.Rows[ri]
				for _, cell := range row.Cells {
					if cell.ColSpan == span {
						b.DistributeSpan(ctx, cell.Node, cell.ColStart, cell.ColSpan)
					}
				}
			}
		}
	}
}

// effectiveCellMinMax computes the cell's MinMaxSizes for table column sizing.
// Flexible cells (non-KindLength Width) may shrink to their chrome width (borders,
// padding, reserved scrollbars) when MinWidth is an explicit KindLength value or
// when MinWidth is Auto() and OverflowX is non-visible, matching CSS Flexbox/Table
// shrinkability so TextOverflowEllipsis works natively on TD.
func effectiveCellMinMax(ctx *Context, cell Node) MinMaxSizes {
	minMax := IntrinsicMinMaxSizes(ctx, cell)
	comp := cell.LayoutStyle()
	if comp == nil {
		return minMax
	}

	if comp.Width.Kind() == KindLength {
		if comp.MinWidth.Kind() == KindLength {
			minW := comp.MinWidth.LengthValue()
			if minW > minMax.Min {
				minMax.Min = minW
				minMax.Max = max(minMax.Max, minW)
			}
		}
		return minMax
	}

	hasScrollbarX, hasScrollbarY := ShouldReserveScrollbar(comp)
	decor := ctx.metrics().ResolveDecorations(cell, hasScrollbarX, hasScrollbarY)
	chromeWidth := decor.Insets.Left + decor.Insets.Right

	if comp.MinWidth.Kind() == KindLength {
		minW := max(comp.MinWidth.LengthValue(), chromeWidth)
		minMax.Min = minW
		minMax.Max = max(minMax.Max, minW)
	} else if comp.MinWidth.Kind() == KindAuto && comp.OverflowX != OverflowVisible {
		minMax.Min = chromeWidth
	}

	return minMax
}

// DistributeSpan handles the complex math of stretching minimum widths across multiple columns.
func (b *TableFragmentBuilder) DistributeSpan(ctx *Context, cell Node, colIndex int, colSpan int) {
	minMax := effectiveCellMinMax(ctx, cell)

	var currentMin Unit
	var currentMax Unit
	for c := colIndex; c < colIndex+colSpan; c++ {
		currentMin += b.colMinMax[c].Min
		currentMax += b.colMinMax[c].Max
	}
	if b.collapsed {
		for j := colIndex; j < colIndex+colSpan-1 && j < len(b.grid.ColJunctionOverlap); j++ {
			ov := b.grid.ColJunctionOverlap[j]
			currentMin -= ov
			currentMax -= ov
		}
	}

	if minMax.Min > currentMin {
		extra := minMax.Min - currentMin
		for i := range colSpan {
			b.colMinMax[colIndex+i].Min += equalShare(extra, colSpan, i)
		}
	}

	if minMax.Max > currentMax {
		extra := minMax.Max - currentMax
		for i := range colSpan {
			b.colMinMax[colIndex+i].Max += equalShare(extra, colSpan, i)
		}
	}
}

func (b *TableFragmentBuilder) ResolveWidths(resolvedInlineSize Unit, parentDecorX Unit) {
	distributableWidth := max(0, resolvedInlineSize-parentDecorX)

	// Add back the collapsed border widths so the distributable budget reflects
	// the actual number of columns that the cells can fill.
	for _, ov := range b.grid.ColJunctionOverlap {
		distributableWidth += ov
	}
	distributableWidth += b.grid.LeftEdgeOverlap + b.grid.RightEdgeOverlap

	b.resolvedWidth = resolvedInlineSize
	b.colWidths = b.distributeTableWidth(b.colMinMax, b.colPercent, distributableWidth)
	b.boxBuilder.SetInlineSize(resolvedInlineSize)
}

func (b *TableFragmentBuilder) SetBlockSize(size Unit) {
	b.boxBuilder.SetBlockSize(size)
}

func (b *TableFragmentBuilder) CurrentBlockOffset() Unit {
	return b.boxBuilder.CurrentBlockOffset()
}

func (b *TableFragmentBuilder) AdvanceBlockOffset(amount Unit) {
	b.boxBuilder.AdvanceBlockOffset(amount)
}

// -- Overlap Math & Layout --

// AdjustRowOffset handles the negative Y coordinate adjustment for intersecting row borders.
func (b *TableFragmentBuilder) AdjustRowOffset(topEdge, bottomEdge borderEdge) Unit {
	if !b.collapsed {
		return 0
	}
	var shift Unit
	if b.lastRowBottomEdge.width > 0 && topEdge.width > 0 {
		shift = -min(b.lastRowBottomEdge.width, topEdge.width)
	}
	b.lastRowBottomEdge = bottomEdge
	b.atTableTop = false
	return shift
}

func (b *TableFragmentBuilder) ToFragment() *Fragment {
	return b.boxBuilder.ToFragment()
}

type tableCellGrid struct {
	Node              Node
	ColStart          int
	ColSpan           int
	RowSpan           int
	SuppressedBorders EdgeMask
	perimeter         EdgeMask
}

type tableRowGrid struct {
	Node                Node
	GlobalRow           int
	SectionIndex        int
	SectionHasTopGap    bool
	SectionHasBottomGap bool
	cellStart           int
	cellEnd             int
	Cells               []tableCellGrid
	ColLeftEdges        []borderEdge
	ColRightEdges       []borderEdge
	TopEdge             borderEdge
	BottomEdge          borderEdge
	SuppressedBorders   EdgeMask
}

type cellRef struct {
	row int
	idx int
}

// tableGrid is the resolved cell-placement grid for a table.
type tableGrid struct {
	Rows               []tableRowGrid
	NumCols            int
	MaxColSpan         int
	HasRowSpan         bool
	CellAt             []cellRef // numRows * NumCols
	IsEmptyRow         []bool
	ColJunctionOverlap []Unit // len = NumCols-1
	LeftEdgeOverlap    Unit
	RightEdgeOverlap   Unit
	TableSuppressed    EdgeMask
}

func (g *tableGrid) Reset() {
	clear(g.Rows)
	g.Rows = g.Rows[:0]
	g.NumCols = 0
	g.MaxColSpan = 1
	g.HasRowSpan = false
	g.CellAt = g.CellAt[:0]
	g.IsEmptyRow = g.IsEmptyRow[:0]
	g.ColJunctionOverlap = g.ColJunctionOverlap[:0]
	g.LeftEdgeOverlap = 0
	g.RightEdgeOverlap = 0
	g.TableSuppressed = 0
}

func isRowStructurallyEmpty(row *tableRowGrid) bool {
	if len(row.Cells) == 0 {
		return true
	}
	for _, cell := range row.Cells {
		s := cell.Node.LayoutStyle()
		if s.BorderWidth != (Edges{}) || s.Padding != (Edges{}) {
			return false
		}
		if s.Height.Kind() == KindLength && s.Height.LengthValue() > 0 {
			return false
		}
		if s.MinHeight.Kind() == KindLength && s.MinHeight.LengthValue() > 0 {
			return false
		}
		if cell.Node.FirstLayoutChild() != nil {
			return false
		}
	}
	return true
}

func (b *TableFragmentBuilder) buildTableGrid(sections []Node) {
	grid := &b.grid
	grid.Reset()
	b.allCells = b.allCells[:0]

	rowIdx := 0
	maxColSpan := 1
	hasRowSpan := false
	for secIdx, section := range sections {
		sectionStart := rowIdx
		sectionRows := 0
		for rowNode := section.FirstLayoutChild(); rowNode != nil; rowNode = section.NextLayoutSibling(rowNode) {
			sectionRows++
		}
		if sectionRows == 0 {
			continue
		}
		sectionEnd := sectionStart + sectionRows
		secStyle := section.LayoutStyle()
		secTopGap := secStyle.BorderWidth.Top > 0 || secStyle.Padding.Top > 0
		secBottomGap := secStyle.BorderWidth.Bottom > 0 || secStyle.Padding.Bottom > 0

		startLen := len(grid.Rows)
		grid.Rows = extendSlice(grid.Rows, startLen+sectionRows)
		for i := range sectionRows {
			grid.Rows[startLen+i] = tableRowGrid{
				SectionIndex:        secIdx,
				SectionHasTopGap:    secTopGap,
				SectionHasBottomGap: secBottomGap,
			}
		}

		// RowSpan is scoped to a single table section.
		clear(b.colOccupiedUntil)
		secHasRowSpan := false

		for rowNode := section.FirstLayoutChild(); rowNode != nil; rowNode = section.NextLayoutSibling(rowNode) {
			row := &grid.Rows[rowIdx]
			row.Node = rowNode
			row.GlobalRow = rowIdx
			row.cellStart = len(b.allCells)

			rowStyle := rowNode.LayoutStyle()
			row.TopEdge = maxBorderEdge(row.TopEdge, borderEdgeOf(rowStyle, EdgeTop))
			row.BottomEdge = maxBorderEdge(row.BottomEdge, borderEdgeOf(rowStyle, EdgeBottom))

			colIdx := 0
			for cellNode := rowNode.FirstLayoutChild(); cellNode != nil; cellNode = rowNode.NextLayoutSibling(cellNode) {
				cellStyle := cellNode.LayoutStyle()
				if cellStyle.Display != DisplayTableCell {
					continue
				}

				if secHasRowSpan {
					for colIdx < len(b.colOccupiedUntil) && b.colOccupiedUntil[colIdx] > rowIdx {
						colIdx++
					}
				}

				colSpan := getColSpan(cellNode)
				rowSpan := min(getRowSpan(cellNode), sectionEnd-rowIdx)
				if colSpan > maxColSpan {
					maxColSpan = colSpan
				}

				row.TopEdge = maxBorderEdge(row.TopEdge, borderEdgeOf(cellStyle, EdgeTop))
				endRow := &grid.Rows[rowIdx+rowSpan-1]
				endRow.BottomEdge = maxBorderEdge(endRow.BottomEdge, borderEdgeOf(cellStyle, EdgeBottom))

				b.allCells = append(b.allCells, tableCellGrid{
					Node:     cellNode,
					ColStart: colIdx,
					ColSpan:  colSpan,
					RowSpan:  rowSpan,
				})

				if rowSpan > 1 {
					hasRowSpan = true
					secHasRowSpan = true
					endR := rowIdx + rowSpan
					need := colIdx + colSpan
					if need > len(b.colOccupiedUntil) {
						oldLen := len(b.colOccupiedUntil)
						b.colOccupiedUntil = extendSlice(b.colOccupiedUntil, need)
						clear(b.colOccupiedUntil[oldLen:need])
					}
					for c := colIdx; c < need; c++ {
						if endR > b.colOccupiedUntil[c] {
							b.colOccupiedUntil[c] = endR
						}
					}
				}

				colIdx += colSpan
				if colIdx > grid.NumCols {
					grid.NumCols = colIdx
				}
			}
			row.cellEnd = len(b.allCells)
			rowIdx++
		}
	}

	grid.MaxColSpan = maxColSpan
	grid.HasRowSpan = hasRowSpan
	for i := range grid.Rows {
		r := &grid.Rows[i]
		r.Cells = b.allCells[r.cellStart:r.cellEnd:r.cellEnd]
	}

	if !b.collapsed {
		return
	}

	numRows := len(grid.Rows)
	numCols := grid.NumCols
	if numRows == 0 || numCols == 0 {
		return
	}

	grid.IsEmptyRow = reuseSlice(grid.IsEmptyRow, numRows)
	totalGridCells := numRows * numCols
	cellAt := growSlice(grid.CellAt, totalGridCells)
	for i := range cellAt {
		cellAt[i] = cellRef{row: -1, idx: -1}
	}
	grid.CellAt = cellAt

	b.allLeftEdges = reuseSlice(b.allLeftEdges, totalGridCells)
	b.allRightEdges = reuseSlice(b.allRightEdges, totalGridCells)

	// Single pass: row emptiness, cellAt matrix, and per-row column border edges.
	for ri := range grid.Rows {
		row := &grid.Rows[ri]
		grid.IsEmptyRow[ri] = isRowStructurallyEmpty(row)
		base := ri * numCols
		row.ColLeftEdges = b.allLeftEdges[base : base+numCols]
		row.ColRightEdges = b.allRightEdges[base : base+numCols]
	}
	for ri := range grid.Rows {
		row := &grid.Rows[ri]
		for ci := range row.Cells {
			cell := &row.Cells[ci]
			cs := cell.Node.LayoutStyle()
			lEdge := borderEdgeOf(cs, EdgeLeft)
			rEdge := borderEdgeOf(cs, EdgeRight)
			endR := min(ri+cell.RowSpan, numRows)
			endC := min(cell.ColStart+cell.ColSpan, numCols)
			if ri == 0 && cs.BorderWidth.Top > 0 {
				cell.perimeter |= EdgeTop
			}
			if endR == numRows && cs.BorderWidth.Bottom > 0 {
				cell.perimeter |= EdgeBottom
			}
			if cell.ColStart == 0 && lEdge.width > 0 {
				cell.perimeter |= EdgeLeft
			}
			if endC == numCols && rEdge.width > 0 {
				cell.perimeter |= EdgeRight
			}
			rightCol := min(cell.ColStart+cell.ColSpan-1, numCols-1)
			for r := ri; r < endR; r++ {
				rowBase := r * numCols
				for c := cell.ColStart; c < endC; c++ {
					cellAt[rowBase+c] = cellRef{row: ri, idx: ci}
				}
				if lEdge.width > 0 {
					grid.Rows[r].ColLeftEdges[cell.ColStart] = maxBorderEdge(grid.Rows[r].ColLeftEdges[cell.ColStart], lEdge)
				}
				if rEdge.width > 0 {
					grid.Rows[r].ColRightEdges[rightCol] = maxBorderEdge(grid.Rows[r].ColRightEdges[rightCol], rEdge)
				}
			}
		}
	}

	// Horizontal internal junctions (col j | col j+1) and cell-vs-cell suppression.

	resolveJunctions := func() {
		grid.ColJunctionOverlap = reuseSlice(grid.ColJunctionOverlap, numCols-1)
		for ri := range grid.Rows {
			row := &grid.Rows[ri]
			for ci := range row.Cells {
				cell := &row.Cells[ci]
				cs := cell.Node.LayoutStyle()
				lEdge := borderEdgeOf(cs, EdgeLeft)
				rEdge := borderEdgeOf(cs, EdgeRight)
				rightCol := cell.ColStart + cell.ColSpan - 1
				endR := min(ri+cell.RowSpan, numRows)

				compareLeft := func() {
					allBeatenLeft := true
					for r := ri; r < endR; r++ {
						lRef := cellAt[r*numCols+cell.ColStart-1]
						if lRef.idx < 0 {
							allBeatenLeft = false
							break
						}
						leftNeighbor := &grid.Rows[lRef.row].Cells[lRef.idx]
						neighborEdge := borderEdgeOf(leftNeighbor.Node.LayoutStyle(), EdgeRight)
						if neighborEdge.width == 0 {
							allBeatenLeft = false
							break
						}
						ov := min(neighborEdge.width, lEdge.width)
						if ov > grid.ColJunctionOverlap[cell.ColStart-1] {
							grid.ColJunctionOverlap[cell.ColStart-1] = ov
						}
						if !borderWins(neighborEdge, lEdge) {
							allBeatenLeft = false
						}
					}
					if allBeatenLeft {
						cell.SuppressedBorders |= EdgeLeft
					}
				}

				if cell.ColStart > 0 && lEdge.width > 0 {
					compareLeft()
				}

				compareRight := func() {
					allBeatenRight := true
					for r := ri; r < endR; r++ {
						rRef := cellAt[r*numCols+rightCol+1]
						if rRef.idx < 0 {
							allBeatenRight = false
							break
						}
						rightNeighbor := &grid.Rows[rRef.row].Cells[rRef.idx]
						neighborEdge := borderEdgeOf(rightNeighbor.Node.LayoutStyle(), EdgeLeft)
						if neighborEdge.width == 0 {
							allBeatenRight = false
							break
						}
						ov := min(rEdge.width, neighborEdge.width)
						if ov > grid.ColJunctionOverlap[rightCol] {
							grid.ColJunctionOverlap[rightCol] = ov
						}
						if borderWins(rEdge, neighborEdge) {
							allBeatenRight = false
						}
					}
					if allBeatenRight {
						cell.SuppressedBorders |= EdgeRight
					}
				}

				if rightCol < numCols-1 && rEdge.width > 0 {
					compareRight()
				}
			}
		}

		// Secondary pass for mixed RowSpan cases where one neighbor had to keep its edge
		// because of another row while the sibling cell on this row doesn't strictly beat it.
		if hasRowSpan {
			for r := range numRows {
				for j := 0; j < numCols-1; j++ {
					lRef := cellAt[r*numCols+j]
					rRef := cellAt[r*numCols+j+1]
					if lRef.idx < 0 || rRef.idx < 0 || (lRef.row == rRef.row && lRef.idx == rRef.idx) {
						continue
					}
					leftCell := &grid.Rows[lRef.row].Cells[lRef.idx]
					rightCell := &grid.Rows[rRef.row].Cells[rRef.idx]
					lEdge := borderEdgeOf(leftCell.Node.LayoutStyle(), EdgeRight)
					rEdge := borderEdgeOf(rightCell.Node.LayoutStyle(), EdgeLeft)
					if lEdge.width == 0 || rEdge.width == 0 {
						continue
					}
					if leftCell.SuppressedBorders&EdgeRight != 0 ||
						rightCell.SuppressedBorders&EdgeLeft != 0 {
						continue
					}
					if leftCell.RowSpan == 1 && !borderWinsStrictly(lEdge, rEdge) {
						leftCell.SuppressedBorders |= EdgeRight
					} else if rightCell.RowSpan == 1 && !borderWinsStrictly(rEdge, lEdge) {
						rightCell.SuppressedBorders |= EdgeLeft
					}
				}
			}
		}
	}

	if numCols > 1 {
		resolveJunctions()
	}

	// Table outer left / right edges vs col 0 / col numCols-1 cells (only when table padding == 0).
	tableComp := b.node.LayoutStyle()

	resolveLeftEdge := func() {
		tLeft := borderEdgeOf(tableComp, EdgeLeft)
		allCovered := true
		anyNonEmpty := false
		for r := range numRows {
			if grid.IsEmptyRow[r] {
				continue
			}
			anyNonEmpty = true
			ref := cellAt[r*numCols]
			if ref.idx < 0 {
				allCovered = false
				continue
			}
			cLeft := borderEdgeOf(grid.Rows[ref.row].Cells[ref.idx].Node.LayoutStyle(), EdgeLeft)
			if cLeft.width > 0 {
				ov := min(tLeft.width, cLeft.width)
				if ov > grid.LeftEdgeOverlap {
					grid.LeftEdgeOverlap = ov
				}
				if !borderWins(cLeft, tLeft) {
					allCovered = false
				}
			} else {
				allCovered = false
			}
		}
		if anyNonEmpty && allCovered {
			grid.TableSuppressed |= EdgeLeft
		} else {
			for ri := range grid.Rows {
				for ci := range grid.Rows[ri].Cells {
					cell := &grid.Rows[ri].Cells[ci]
					if cell.ColStart != 0 {
						continue
					}
					cLeft := borderEdgeOf(cell.Node.LayoutStyle(), EdgeLeft)
					if cLeft.width > 0 && !borderWinsStrictly(cLeft, tLeft) {
						cell.SuppressedBorders |= EdgeLeft
					}
				}
			}
		}
	}

	if tableComp.Padding.Left == 0 && tableComp.BorderWidth.Left > 0 {
		resolveLeftEdge()
	}

	resolveRightEdge := func() {
		tRight := borderEdgeOf(tableComp, EdgeRight)
		allCovered := true
		anyNonEmpty := false
		for r := range numRows {
			if grid.IsEmptyRow[r] {
				continue
			}
			anyNonEmpty = true
			ref := cellAt[r*numCols+numCols-1]
			if ref.idx < 0 {
				allCovered = false
				continue
			}
			cRight := borderEdgeOf(grid.Rows[ref.row].Cells[ref.idx].Node.LayoutStyle(), EdgeRight)
			if cRight.width > 0 {
				ov := min(tRight.width, cRight.width)
				if ov > grid.RightEdgeOverlap {
					grid.RightEdgeOverlap = ov
				}
				if !borderWins(cRight, tRight) {
					allCovered = false
				}
			} else {
				allCovered = false
			}
		}
		if anyNonEmpty && allCovered {
			grid.TableSuppressed |= EdgeRight
		} else {
			for ri := range grid.Rows {
				for ci := range grid.Rows[ri].Cells {
					cell := &grid.Rows[ri].Cells[ci]
					if cell.ColStart+cell.ColSpan-1 != numCols-1 {
						continue
					}
					cRight := borderEdgeOf(cell.Node.LayoutStyle(), EdgeRight)
					if cRight.width > 0 && !borderWinsStrictly(cRight, tRight) {
						cell.SuppressedBorders |= EdgeRight
					}
				}
			}
		}
	}

	if tableComp.Padding.Right == 0 && tableComp.BorderWidth.Right > 0 {
		resolveRightEdge()
	}

	// Pre-resolve vertical (top/bottom) and row-level SuppressedBorders before cell
	// layout so cells receive their final EdgeMask via ConstraintSpace without copying
	// fragments afterward.
	b.preResolveVerticalSuppression()
}

func (b *TableFragmentBuilder) preResolveVerticalSuppression() {
	grid := &b.grid
	numRows := len(grid.Rows)
	if numRows == 0 || grid.NumCols == 0 {
		return
	}

	tableComp := b.node.LayoutStyle()
	atTop := true
	var lastBottom borderEdge
	if tableComp.Padding.Top == 0 {
		lastBottom = borderEdgeOf(tableComp, EdgeTop)
	}
	var lastNonEmpty *tableRowGrid
	prevSecBottomGap := false
	prevSecIdx := -1

	for r := range numRows {
		rowData := &grid.Rows[r]
		if rowData.SectionIndex != prevSecIdx {
			if prevSecIdx >= 0 {
				prevSecBottomGap = grid.Rows[r-1].SectionHasBottomGap
			}
			prevSecIdx = rowData.SectionIndex
		}
		if grid.IsEmptyRow[r] {
			continue
		}

		isFirstInSection := r == 0 || grid.Rows[r-1].SectionIndex != rowData.SectionIndex
		var prevRow *tableRowGrid
		var collapsedAgainstTableTop bool

		meetsPrevious := !isFirstInSection || (!prevSecBottomGap && !rowData.SectionHasTopGap)
		if meetsPrevious && lastBottom.width > 0 && rowData.TopEdge.width > 0 {
			if isFirstInSection && atTop {
				collapsedAgainstTableTop = true
			} else {
				prevRow = lastNonEmpty
			}
		}

		resolveRowSuppression(b, rowData, prevRow, collapsedAgainstTableTop, true)
		lastBottom = rowData.BottomEdge
		lastNonEmpty = rowData
		atTop = false
	}
	grid.TableSuppressed |= b.tableSuppressed
}

// distributeTableWidth allocates availableWidth among columns using a three-phase algorithm
// that mirrors the CSS table-layout:auto behaviour for percentage-hinted columns:
//
//  1. Content phase: bring every column up to its max-content width (proportionally if
//     the budget is too small).
//  2. Grow phase: any space that remains after the content phase is handed entirely to
//     "grow" columns — those whose percentage hint resolves to more than their
//     max-content width — distributed proportionally by percentage weight.
//  3. Equal fallback: when there are no grow columns the leftover is split equally,
//     preserving the original behaviour for tables without percentage hints.
func (b *TableFragmentBuilder) distributeTableWidth(colMinMax []MinMaxSizes, colPercent []float32, availableWidth Unit) []Unit {
	n := len(colMinMax)
	widths := growSlice(b.colWidths, n)

	var totalMin Unit
	var totalMax Unit
	for i, m := range colMinMax {
		widths[i] = m.Min
		totalMin += m.Min
		totalMax += m.Max
	}

	extra := availableWidth - totalMin
	if extra <= 0 {
		return widths
	}

	// Phase 1: bring all columns up to their content max.
	contentPhase := totalMax - totalMin
	if contentPhase >= extra {
		// Not enough room for full content-max — distribute proportionally.
		totalExtra := extra
		for i, m := range colMinMax {
			maxDiff := m.Max - m.Min
			if maxDiff > 0 && extra > 0 {
				weighted := int64(totalExtra) * int64(maxDiff)
				portion := Unit((weighted + int64(contentPhase)/2) / int64(contentPhase))
				added := min(portion, maxDiff, extra)
				widths[i] += added
				extra -= added
			}
		}
		// Assign any rounding remainder to the first column that still has headroom.
		for i, m := range colMinMax {
			if extra <= 0 {
				break
			}
			if gap := m.Max - widths[i]; gap > 0 {
				add := min(extra, gap)
				widths[i] += add
				extra -= add
			}
		}
		return widths
	}

	// Everyone gets their content max.
	for i, m := range colMinMax {
		widths[i] = m.Max
	}
	extra -= contentPhase

	if extra <= 0 || len(colPercent) == 0 {
		if extra > 0 {
			// No percent hints — fall back to equal distribution.
			b.distributeEqually(widths, extra)
		}
		return widths
	}

	// Phase 2: distribute remaining space to "grow" percent columns.
	// A grow column is one whose percentage target exceeds its content max.
	type growEntry struct {
		idx    int
		weight float64
	}
	var growCols []growEntry
	var totalWeight float64
	for i, pct := range colPercent {
		if pct < 0 {
			continue
		}
		hint := float64(pct) / 100.0 * float64(availableWidth)
		if hint > float64(colMinMax[i].Max) {
			growCols = append(growCols, growEntry{i, float64(pct)})
			totalWeight += float64(pct)
		}
	}

	if len(growCols) > 0 {
		var allocated Unit
		for _, gc := range growCols {
			portion := Unit(math.Round(float64(extra) * gc.weight / totalWeight))
			widths[gc.idx] += portion
			allocated += portion
		}
		// Assign rounding remainder to the first grow column.
		if rem := extra - allocated; rem != 0 {
			widths[growCols[0].idx] += rem
		}
		return widths
	}

	// Phase 3: no grow columns — distribute equally.
	b.distributeEqually(widths, extra)
	return widths
}

// distributeEqually adds extra cells to widths one per column in round-robin order.
func (b *TableFragmentBuilder) distributeEqually(widths []Unit, extra Unit) {
	n := len(widths)
	if n == 0 {
		return
	}
	for i := range widths {
		widths[i] += equalShare(extra, n, i)
	}
}

func equalShare(extra Unit, count, index int) Unit {
	share := extra / Unit(count)
	if Unit(index) < extra%Unit(count) {
		return share + 1
	}
	return share
}
