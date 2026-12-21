package dom

import (
	"cmp"
	"fmt"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

type boundary struct {
	node   dom.Node
	offset int
}

type liveRange struct {
	doc        *Document
	start, end boundary
}

var (
	_ dom.AbstractRange = (*liveRange)(nil)
	_ dom.NodeRange     = (*liveRange)(nil)
	_ dom.Range         = (*liveRange)(nil)
)

func (d *Document) validateNode(node dom.Node) error {
	d.assertMutable()
	if asBase(node) == nil {
		return dom.InvalidNodeTypeError
	}
	if node.OwnerDocument() != d {
		return dom.WrongDocumentError
	}

	return nil
}

func (p boundary) validate(d *Document) error {
	if err := d.validateNode(p.node); err != nil {
		return err
	}
	if length := nodeLength(p.node); p.offset < 0 || p.offset > length {
		return fmt.Errorf("%w: offset %d outside [0, %d]", dom.IndexSizeError, p.offset, length)
	}

	return nil
}

func (p boundary) compare(other boundary) (int, error) {
	if p.node == other.node {
		return cmp.Compare(p.offset, other.offset), nil
	}
	position := p.node.CompareDocumentPosition(other.node)
	switch {
	case position&dom.PositionDisconnected != 0:
		return 0, dom.WrongDocumentError
	case position&dom.PositionContainedBy != 0:
		return p.compareDescendant(other.node), nil
	case position&dom.PositionContains != 0:
		return -other.compareDescendant(p.node), nil
	case position&dom.PositionFollowing != 0:
		return -1, nil
	default:
		return 1, nil
	}
}

func (p boundary) compareDescendant(node dom.Node) int {
	if p.offset <= indexInParent(branchBelow(p.node, node)) {
		return -1
	}

	return 1
}

// LayoutRangeContainers resolves the private endpoints used to paint controls.
func LayoutRangeContainers(r dom.NodeRange) (dom.Node, dom.Node) {
	if live, ok := r.(*liveRange); ok {
		live.doc.assertInTask()

		return live.start.node, live.end.node
	}

	return r.StartContainer(), r.EndContainer()
}

// StartContainer returns the public start node.
func (r *liveRange) StartContainer() dom.Node {
	r.doc.assertInTask()

	return Outer(r.start.node)
}

// StartOffset returns the start offset.
func (r *liveRange) StartOffset() int {
	r.doc.assertInTask()

	return r.start.offset
}

// EndContainer returns the public end node.
func (r *liveRange) EndContainer() dom.Node {
	r.doc.assertInTask()

	return Outer(r.end.node)
}

// EndOffset returns the end offset.
func (r *liveRange) EndOffset() int {
	r.doc.assertInTask()

	return r.end.offset
}

// CommonAncestorContainer returns the nearest shared public ancestor.
func (r *liveRange) CommonAncestorContainer() dom.Node {
	return Outer(r.commonAncestor())
}

func (r *liveRange) commonAncestor() dom.Node {
	n := r.start.node
	for !n.Contains(r.end.node) {
		n = n.Parent()
	}

	return n
}

func (r *liveRange) update(start, end boundary) {
	if r.start == start && r.end == end {
		return
	}
	r.start, r.end = start, end
	if s := r.doc.selection; s.active == r {
		s.changed()
	}
}

// SetStart places the start and advances the end if necessary.
func (r *liveRange) SetStart(node dom.Node, offset int) error {
	start := boundary{node: node, offset: offset}
	if err := start.validate(r.doc); err != nil {
		return err
	}
	end := r.end
	if order, err := start.compare(end); err != nil || order > 0 {
		end = start
	}
	r.update(start, end)

	return nil
}

// SetEnd places the end and retreats the start if necessary.
func (r *liveRange) SetEnd(node dom.Node, offset int) error {
	end := boundary{node: node, offset: offset}
	if err := end.validate(r.doc); err != nil {
		return err
	}
	start := r.start
	if order, err := start.compare(end); err != nil || order > 0 {
		start = end
	}
	r.update(start, end)

	return nil
}

func (r *liveRange) relative(node dom.Node, delta int, set func(dom.Node, int) error) error {
	if node == nil || node.Parent() == nil {
		return dom.InvalidNodeTypeError
	}

	return set(node.Parent(), indexInParent(node)+delta)
}

// SetStartBefore places the start before node.
func (r *liveRange) SetStartBefore(node dom.Node) error {
	return r.relative(node, 0, r.SetStart)
}

// SetStartAfter places the start after node.
func (r *liveRange) SetStartAfter(node dom.Node) error {
	return r.relative(node, 1, r.SetStart)
}

// SetEndBefore places the end before node.
func (r *liveRange) SetEndBefore(node dom.Node) error {
	return r.relative(node, 0, r.SetEnd)
}

// SetEndAfter places the end after node.
func (r *liveRange) SetEndAfter(node dom.Node) error {
	return r.relative(node, 1, r.SetEnd)
}

// SelectNode surrounds a single child.
func (r *liveRange) SelectNode(node dom.Node) error {
	if err := r.doc.validateNode(node); err != nil {
		return err
	}
	if node.Parent() == nil {
		return dom.InvalidNodeTypeError
	}
	start := boundary{node: node.Parent(), offset: indexInParent(node)}
	end := start
	end.offset++
	r.update(start, end)

	return nil
}

// SelectNodeContents selects all public children or text.
func (r *liveRange) SelectNodeContents(node dom.Node) error {
	if err := r.doc.validateNode(node); err != nil {
		return err
	}
	r.update(boundary{node: node}, boundary{node: node, offset: nodeLength(node)})

	return nil
}

// Collapse moves both boundaries to the chosen endpoint.
func (r *liveRange) Collapse(toStart bool) {
	r.doc.assertMutable()
	point := r.end
	if toStart {
		point = r.start
	}
	r.update(point, point)
}

// IsCollapsed reports whether both boundaries coincide.
func (r *liveRange) IsCollapsed() bool {
	r.doc.assertInTask()

	return r.start == r.end
}

// CompareBoundaryPoints compares two endpoints in their shared tree.
func (r *liveRange) CompareBoundaryPoints(
	how dom.BoundaryComparison,
	source dom.Range,
) (int, error) {
	r.doc.assertInTask()
	if source == nil {
		return 0, dom.TypeError
	}
	start, end := LayoutRangeContainers(source)
	switch how {
	case dom.StartToStart:
		return r.start.compare(boundary{node: start, offset: source.StartOffset()})
	case dom.StartToEnd:
		return r.end.compare(boundary{node: start, offset: source.StartOffset()})
	case dom.EndToEnd:
		return r.end.compare(boundary{node: end, offset: source.EndOffset()})
	case dom.EndToStart:
		return r.start.compare(boundary{node: end, offset: source.EndOffset()})
	default:
		return 0, dom.NotSupportedError
	}
}

// Detach is a no-op under DOM §5.2; the range remains live.
func (r *liveRange) Detach() { r.doc.assertInTask() }

// ComparePoint orders a public point against the inclusive range.
func (r *liveRange) ComparePoint(node dom.Node, offset int) (int, error) {
	r.doc.assertInTask()
	if node == nil || IsUANode(node) || node.GetRootNode() != r.start.node.GetRootNode() {
		return 0, dom.WrongDocumentError
	}
	if offset < 0 || offset > nodeLength(node) {
		return 0, dom.IndexSizeError
	}

	point := boundary{node: node, offset: offset}
	if order, err := point.compare(r.start); err != nil || order < 0 {
		return order, err
	}
	order, err := point.compare(r.end)

	return max(order, 0), err
}

// IsPointInRange includes both endpoints and excludes disconnected points.
func (r *liveRange) IsPointInRange(node dom.Node, offset int) (bool, error) {
	order, err := r.ComparePoint(node, offset)
	if err == dom.WrongDocumentError {
		return false, nil
	}

	return err == nil && order == 0, err
}

// IntersectsNode tests overlap with the node's interval in its parent.
func (r *liveRange) IntersectsNode(node dom.Node) bool {
	r.doc.assertInTask()
	if node == nil || node.GetRootNode() != r.start.node.GetRootNode() {
		return false
	}
	if node.Parent() == nil {
		return true
	}
	before := boundary{node: node.Parent(), offset: indexInParent(node)}
	after := before
	after.offset++
	left, _ := r.start.compare(after)
	right, _ := r.end.compare(before)

	return left < 0 && right > 0
}

// CloneRange copies both points into a new live range.
func (r *liveRange) CloneRange() dom.Range {
	return r.doc.newRange(r.start, r.end)
}

func nodeLength(node dom.Node) int {
	if node.Kind() == dom.KindText {
		return utf8.RuneCountInString(node.(dom.TextNode).Data())
	}
	length := 0
	for range node.ChildNodes() {
		length++
	}

	return length
}

func indexInParent(node dom.Node) int {
	index := 0
	for prev := node.PreviousSibling(); prev != nil; prev = prev.PreviousSibling() {
		index++
	}

	return index
}

func branchBelow(parent, node dom.Node) dom.Node {
	for node.Parent() != parent {
		node = node.Parent()
	}

	return node
}

// GetBoundingClientRect returns the union of the range's client rectangles,
// or the caret rectangle of a collapsed range.
func (r *liveRange) GetBoundingClientRect() (geom.Rect, bool) {
	r.doc.assertInTask()

	if g := r.doc.geometry(); g != nil {
		return g.RangeBoundingClientRect(r)
	}

	return geom.Rect{}, false
}

// GetClientRects returns one rectangle per selected line or leaf element.
func (r *liveRange) GetClientRects() []geom.Rect {
	r.doc.assertInTask()

	if g := r.doc.geometry(); g != nil {
		return g.RangeClientRects(r)
	}

	return nil
}
