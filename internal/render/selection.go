package render

import (
	"image/color"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/dom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/layout"
)

// SelectionRect represents a physical rectangle of selected content.
type SelectionRect struct {
	Rect layout.Rect
	Fg   color.Color
	Bg   color.Color
}

// SelectionSource is an interface that provides access to selection ranges.
type SelectionSource interface {
	RangeCount() int
	GetRangeAt(index int) SelectionRange
}

// SelectionRange is an interface for a selection range.
type SelectionRange interface {
	StartContainerAny() any
	EndContainerAny() any
	StartOffset() int
	EndOffset() int
	IsCollapsed() bool
	StartIndex() int
	EndIndex() int
}

type NodeOrder = internaldom.NodeOrder

type OverlaySelection struct {
	Element  dom.Element
	Fragment *layout.Fragment
	Offset   layout.Point
}

// NewSelectionSource adapts a dom.Selection and its document's preorder
// orders into a SelectionSource for ResolveSelection.
func NewSelectionSource(sel dom.Selection, nodeOrder map[any]NodeOrder) SelectionSource {
	return &selectionSourceAdapter{sel: sel, nodeOrder: nodeOrder}
}

type selectionSourceAdapter struct {
	sel       dom.Selection
	nodeOrder map[any]NodeOrder
}

func (a *selectionSourceAdapter) RangeCount() int {
	return a.sel.RangeCount()
}

func (a *selectionSourceAdapter) GetRangeAt(idx int) SelectionRange {
	r := a.sel.GetRangeAt(idx)
	if r == nil {
		return nil
	}
	return &selectionRangeAdapter{r: r, nodeOrder: a.nodeOrder}
}

type selectionRangeAdapter struct {
	r         dom.Range
	nodeOrder map[any]NodeOrder
}

func (a *selectionRangeAdapter) StartContainerAny() any {
	return a.r.StartContainer()
}
func (a *selectionRangeAdapter) EndContainerAny() any {
	return a.r.EndContainer()
}
func (a *selectionRangeAdapter) StartOffset() int  { return a.r.StartOffset() }
func (a *selectionRangeAdapter) EndOffset() int    { return a.r.EndOffset() }
func (a *selectionRangeAdapter) IsCollapsed() bool { return a.r.IsCollapsed() }

func (a *selectionRangeAdapter) StartIndex() int {
	startNode := a.r.StartContainer()
	if startNode == nil {
		return 0
	}
	baseStart := getBase(startNode)
	ord, ok := a.nodeOrder[baseStart]
	if !ok {
		return 0
	}
	if _, ok := baseStart.(dom.TextNode); ok {
		return ord.First
	}
	// Element
	var children []dom.Node
	for child := range internaldom.LayoutChildren(startNode) {
		children = append(children, child)
	}
	offset := a.r.StartOffset()
	if offset < len(children) {
		childBase := getBase(children[offset])
		if childOrd, ok := a.nodeOrder[childBase]; ok {
			return childOrd.First
		}
	}
	return ord.Last + 1
}

func (a *selectionRangeAdapter) EndIndex() int {
	endNode := a.r.EndContainer()
	if endNode == nil {
		return 0
	}
	baseEnd := getBase(endNode)
	ord, ok := a.nodeOrder[baseEnd]
	if !ok {
		return 0
	}
	if _, ok := baseEnd.(dom.TextNode); ok {
		return ord.Last + 1
	}
	// Element
	var children []dom.Node
	for child := range internaldom.LayoutChildren(endNode) {
		children = append(children, child)
	}
	offset := a.r.EndOffset()
	if offset < len(children) {
		childBase := getBase(children[offset])
		if childOrd, ok := a.nodeOrder[childBase]; ok {
			return childOrd.First
		}
	}
	return ord.Last + 1
}

func isDescendant(parent dom.Node, child dom.Node) bool {
	if parent == nil || child == nil {
		return false
	}
	baseParent := getBase(parent)
	for curr := child; curr != nil; {
		if getBase(curr) == baseParent {
			return true
		}
		curr = curr.Parent()
	}
	return false
}

// ResolveSelection maps the active selection to physical screen rectangles.
// ScrollScale converts logical element scroll offsets to fragment units when
// descending scroll containers (1 when they already match).
func ResolveSelection(
	root *layout.Fragment,
	overlays []OverlaySelection,
	sel SelectionSource,
	nodeOrder map[any]NodeOrder,
	scrollScale float32,
) []SelectionRect {
	var rects []SelectionRect
	for i := 0; i < sel.RangeCount(); i++ {
		rng := sel.GetRangeAt(i)
		if rng == nil || rng.IsCollapsed() {
			continue
		}

		startNode, _ := rng.StartContainerAny().(dom.Node)

		var activeOverlay *OverlaySelection
		for _, ov := range overlays {
			if isDescendant(ov.Element, startNode) {
				activeOverlay = &ov
				break
			}
		}

		if activeOverlay != nil {
			if activeOverlay.Fragment != nil {
				rects = resolveRangeInto(rects, activeOverlay.Fragment, activeOverlay.Offset, rng, nodeOrder, scrollScale)
			}
		} else {
			rects = resolveRangeInto(rects, root, layout.Point{}, rng, nodeOrder, scrollScale)
		}
	}
	return rects
}

func resolveRangeInto(
	rects []SelectionRect,
	root *layout.Fragment,
	origin layout.Point,
	rng SelectionRange,
	nodeOrder map[any]NodeOrder,
	scrollScale float32,
) []SelectionRect {
	state := walkState{
		rng:         rng,
		nodeOrder:   nodeOrder,
		scrollScale: scrollScale,
		rects:       &rects,
		startIndex:  rng.StartIndex(),
		endIndex:    rng.EndIndex(),
		baseStart:   getBase(rng.StartContainerAny()),
		baseEnd:     getBase(rng.EndContainerAny()),
	}

	walkFragments(root, origin, layout.InfiniteRect(), &state)
	return rects
}

type walkState struct {
	rng         SelectionRange
	nodeOrder   map[any]NodeOrder
	scrollScale float32
	rects       *[]SelectionRect

	startIndex int
	endIndex   int
	baseStart  any
	baseEnd    any
	startSeen  int
	endSeen    int
}

func canStopChildrenInOrder(frag *layout.Fragment) bool {
	if frag == nil || frag.Node == nil {
		return false
	}
	ls := frag.Node.LayoutStyle()
	if ls == nil {
		return true
	}
	switch ls.Display {
	case layout.DisplayTable,
		layout.DisplayTableHeaderGroup,
		layout.DisplayTableRowGroup,
		layout.DisplayTableFooterGroup,
		layout.DisplayFlex,
		layout.DisplayInlineFlex,
		layout.DisplayGrid:
		return false
	default:
		return true
	}
}

func walkFragments(frag *layout.Fragment, origin layout.Point, clip layout.Rect, s *walkState) (afterEnd bool) {
	if frag == nil {
		return false
	}

	// 1. Determine logical node.
	var ln any
	if frag.Node != nil {
		ln = frag.Node.LogicalNode()
	} else if frag.ParentNode != nil {
		ln = frag.ParentNode.LogicalNode()
	}

	// 2. Handle boundary markers and text accumulation.
	recordText := func(base any) {
		if sr, ok := calculateTextSelectionRect(frag, origin, clip, base, s); ok {
			*s.rects = append(*s.rects, sr)
		}

		if frag.Node == nil || frag.Node.LogicalNode() == nil {
			return
		}
		isStart := base == s.baseStart
		isEnd := base == s.baseEnd
		if !isStart && !isEnd {
			return
		}
		count := 0
		for _, c := range frag.Text {
			count += utf8.RuneCount(c.Bytes)
		}
		if isStart {
			s.startSeen += count
		}
		if isEnd {
			s.endSeen += count
		}
	}

	if ln != nil {
		base := getBase(ln)
		order, hasOrder := s.nodeOrder[base]
		if hasOrder && order.First >= s.endIndex {
			return true
		}
		if hasOrder && order.Last < s.startIndex {
			return false
		}

		// B. Handle text fragments.
		if len(frag.Text) > 0 {
			recordText(base)
		}
	}

	// 3. Recurse children.
	childOrigin, newClip := frag.ChildViewportAtScale(origin, clip, s.scrollScale)
	stopInOrder := canStopChildrenInOrder(frag)

	for _, childLink := range frag.Children {
		offset := layout.Point{
			X: childOrigin.X + childLink.Offset.X,
			Y: childOrigin.Y + childLink.Offset.Y,
		}
		if walkFragments(childLink.Fragment, offset, newClip, s) && stopInOrder {
			break
		}
	}
	return false
}

func getBase(n any) any {
	if n == nil {
		return nil
	}
	if dn, ok := n.(dom.Node); ok {
		curr := dn
		for {
			if u := internaldom.Unwrap(curr); u != nil && u != curr {
				curr = u
			} else {
				break
			}
		}
		return curr
	}
	return n
}

func calculateTextSelectionRect(frag *layout.Fragment, origin layout.Point, clip layout.Rect, baseN any, s *walkState) (SelectionRect, bool) {
	startSel := -1
	currentRuneOffset := 0
	if baseN == s.baseStart {
		startSel = s.rng.StartOffset()
		currentRuneOffset = s.startSeen
	}

	endSel := 1000000000
	if baseN == s.baseEnd {
		endSel = s.rng.EndOffset()
		currentRuneOffset = s.endSeen
	}

	firstSelectedX := layout.Unit(-1)
	lastSelectedX := layout.Unit(-1)

	// Fast path for fully selected nodes.

	measureClusters := func() {
		var x layout.Unit
		runesSeen := 0

		for _, c := range frag.Text {
			cRunes := utf8.RuneCount(c.Bytes)
			cWidth := c.Advance

			clusterStart := currentRuneOffset + runesSeen
			clusterEnd := clusterStart + cRunes

			isSelected := true
			if startSel != -1 && clusterEnd <= startSel {
				isSelected = false
			}
			if endSel != 1000000000 && clusterStart >= endSel {
				isSelected = false
			}

			if isSelected {
				if firstSelectedX == -1 {
					firstSelectedX = x
				}
				lastSelectedX = x + cWidth
			}

			if baseN == s.baseEnd && clusterEnd >= endSel {
				break
			}

			x += cWidth
			runesSeen += cRunes
		}
	}

	if startSel == -1 && endSel == 1000000000 {
		firstSelectedX = 0
		lastSelectedX = 0
		for _, c := range frag.Text {
			lastSelectedX += c.Advance
		}
	} else {
		measureClusters()
	}

	if firstSelectedX == -1 {
		return SelectionRect{}, false
	}

	resRect := layout.Rect{
		Origin: layout.Point{X: origin.X + firstSelectedX, Y: origin.Y},
		Size:   layout.Size{Width: lastSelectedX - firstSelectedX, Height: frag.Size.Height},
	}

	resRect = resRect.Intersect(clip)
	if resRect.Size.Width <= 0 || resRect.Size.Height <= 0 {
		return SelectionRect{}, false
	}

	ro, ok := frag.Node.(Object)
	if !ok {
		return SelectionRect{}, false
	}
	colors, ok := ro.Computed().(interface {
		SelectionColors() (color.Color, color.Color)
	})
	if !ok {
		return SelectionRect{}, false
	}
	fg, bg := colors.SelectionColors()
	return SelectionRect{Rect: resRect, Fg: fg, Bg: bg}, true
}
