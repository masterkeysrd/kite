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
	baseCache := make(map[any]any)
	for i := 0; i < sel.RangeCount(); i++ {
		rng := sel.GetRangeAt(i)
		if rng == nil || rng.IsCollapsed() {
			continue
		}
		nodeOffsets := make(map[any]int)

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
				rects = append(rects, resolveRange(activeOverlay.Fragment, activeOverlay.Offset, rng, nodeOrder, nodeOffsets, baseCache, scrollScale)...)
			}
		} else {
			rects = append(rects, resolveRange(root, layout.Point{}, rng, nodeOrder, nodeOffsets, baseCache, scrollScale)...)
		}
	}
	return rects
}

func resolveRange(
	root *layout.Fragment,
	origin layout.Point,
	rng SelectionRange,
	nodeOrder map[any]NodeOrder,
	nodeOffsets map[any]int,
	baseCache map[any]any,
	scrollScale float32,
) []SelectionRect {
	var rects []SelectionRect

	startCont := rng.StartContainerAny()
	baseStart, ok := baseCache[startCont]
	if !ok {
		baseStart = getBase(startCont)
		baseCache[startCont] = baseStart
	}

	endCont := rng.EndContainerAny()
	baseEnd, ok := baseCache[endCont]
	if !ok {
		baseEnd = getBase(endCont)
		baseCache[endCont] = baseEnd
	}

	state := &walkState{
		rng:         rng,
		nodeOrder:   nodeOrder,
		nodeOffsets: nodeOffsets,
		baseCache:   baseCache,
		scrollScale: scrollScale,
		rects:       &rects,
		startIndex:  rng.StartIndex(),
		endIndex:    rng.EndIndex(),
		baseStart:   baseStart,
		baseEnd:     baseEnd,
	}

	walkFragments(root, origin, layout.InfiniteRect(), state)
	return rects
}

type walkState struct {
	rng         SelectionRange
	nodeOrder   map[any]NodeOrder
	nodeOffsets map[any]int
	baseCache   map[any]any
	scrollScale float32
	rects       *[]SelectionRect

	startIndex int
	endIndex   int
	baseStart  any
	baseEnd    any

	stopped bool
}

func walkFragments(frag *layout.Fragment, origin layout.Point, clip layout.Rect, s *walkState) {
	if frag == nil || s.stopped {
		return
	}

	// 1. Determine logical node.
	var ln any
	if frag.Node != nil {
		ln = frag.Node.LogicalNode()
	} else if frag.ParentNode != nil {
		ln = frag.ParentNode.LogicalNode()
	}

	// 2. Handle boundary markers and text accumulation.
	if ln != nil {
		base, ok := s.baseCache[ln]
		if !ok {
			base = getBase(ln)
			s.baseCache[ln] = base
		}

		order, hasOrder := s.nodeOrder[base]
		if hasOrder {
			// Check if we should stop: if this node starts at or after endIndex
			if order.First >= s.endIndex {
				s.stopped = true
				return
			}

			// Optimization: skip the entire subtree if it's strictly before the selection start.
			if order.Last < s.startIndex {
				return
			}
		}

		// B. Handle text fragments.
		if len(frag.Text) > 0 {
			sr := calculateTextSelectionRect(frag, origin, clip, ln, s)
			if sr != nil {
				*s.rects = append(*s.rects, *sr)
			}

			if frag.Node != nil && frag.Node.LogicalNode() != nil {
				// Only accumulate nodeOffsets if we actually need them for boundary resolution.
				if base == s.baseStart || base == s.baseEnd {
					count := 0
					for _, c := range frag.Text {
						count += utf8.RuneCount(c.Bytes)
					}
					s.nodeOffsets[base] += count
				}
			}
		}
	}

	// 3. Recurse children.
	childOrigin, newClip := frag.ChildViewportAtScale(origin, clip, s.scrollScale)

	for _, childLink := range frag.Children {
		offset := layout.Point{
			X: childOrigin.X + childLink.Offset.X,
			Y: childOrigin.Y + childLink.Offset.Y,
		}
		walkFragments(childLink.Fragment, offset, newClip, s)

		if s.stopped {
			return
		}
	}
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

func calculateTextSelectionRect(frag *layout.Fragment, origin layout.Point, clip layout.Rect, node any, s *walkState) *SelectionRect {
	baseN, ok := s.baseCache[node]
	if !ok {
		baseN = getBase(node)
		s.baseCache[node] = baseN
	}

	startSel := -1
	if baseN == s.baseStart {
		startSel = s.rng.StartOffset()
	}

	endSel := 1000000000
	if baseN == s.baseEnd {
		endSel = s.rng.EndOffset()
	}

	firstSelectedX := layout.Unit(-1)
	lastSelectedX := layout.Unit(-1)

	// Fast path for fully selected nodes.
	if startSel == -1 && endSel == 1000000000 {
		firstSelectedX = 0
		lastSelectedX = 0
		for _, c := range frag.Text {
			lastSelectedX += c.Advance
		}
	} else {
		var x layout.Unit
		runesSeen := 0
		currentRuneOffset := s.nodeOffsets[baseN]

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

			// If we reached the end boundary in this text node, mark walk as stopped.
			if baseN == s.baseEnd && clusterEnd >= endSel {
				s.stopped = true
			}

			x += cWidth
			runesSeen += cRunes
		}
	}

	if firstSelectedX == -1 {
		return nil
	}

	resRect := layout.Rect{
		Origin: layout.Point{X: origin.X + firstSelectedX, Y: origin.Y},
		Size:   layout.Size{Width: lastSelectedX - firstSelectedX, Height: frag.Size.Height},
	}

	resRect = resRect.Intersect(clip)
	if resRect.Size.Width <= 0 || resRect.Size.Height <= 0 {
		return nil
	}

	ro, ok := frag.Node.(Object)
	if !ok {
		return nil
	}
	colors, ok := ro.Computed().(interface {
		SelectionColors() (color.Color, color.Color)
	})
	if !ok {
		return nil
	}
	fg, bg := colors.SelectionColors()
	return &SelectionRect{Rect: resRect, Fg: fg, Bg: bg}
}
