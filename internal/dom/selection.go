package dom

import "github.com/masterkeysrd/kite/core/dom"

type selection struct {
	doc      *Document
	active   *liveRange
	backward bool
}

var _ dom.Selection = (*selection)(nil)

func newSelection(doc *Document) *selection {
	return &selection{doc: doc}
}

func (s *selection) endpoint(anchor bool) boundary {
	s.doc.assertInTask()
	if s.active == nil {
		return boundary{}
	}
	if anchor == s.backward {
		return s.active.end
	}

	return s.active.start
}

// AnchorNode returns the fixed public container.
func (s *selection) AnchorNode() dom.Node { return Outer(s.endpoint(true).node) }

// AnchorOffset returns the fixed offset.
func (s *selection) AnchorOffset() int { return s.endpoint(true).offset }

// FocusNode returns the moving public container.
func (s *selection) FocusNode() dom.Node { return Outer(s.endpoint(false).node) }

// FocusOffset returns the moving offset.
func (s *selection) FocusOffset() int { return s.endpoint(false).offset }

// Type distinguishes an empty selection, a caret and a nonempty interval.
func (s *selection) Type() dom.SelectionType {
	switch {
	case s.RangeCount() == 0:
		return dom.SelectionTypeNone
	case s.IsCollapsed():
		return dom.SelectionTypeCaret
	default:
		return dom.SelectionTypeRange
	}
}

// SetPosition is the Selection API alias for Collapse.
func (s *selection) SetPosition(node dom.Node, offset int) error {
	return s.Collapse(node, offset)
}

// GetComposedRanges snapshots the selection outside closed control trees.
func (s *selection) GetComposedRanges() []dom.StaticRange {
	if s.RangeCount() == 0 {
		return nil
	}
	start := publicBoundary(s.active.start, false)
	end := publicBoundary(s.active.end, true)
	snapshot, err := dom.NewStaticRange(dom.StaticRangeInit{
		StartContainer: start.node,
		StartOffset:    start.offset,
		EndContainer:   end.node,
		EndOffset:      end.offset,
	})
	if err != nil {
		return nil
	}

	return []dom.StaticRange{snapshot}
}

func publicBoundary(p boundary, end bool) boundary {
	if !IsUANode(p.node) {
		return p
	}
	host := Outer(p.node)
	if host.Parent() == nil {
		return boundary{node: host}
	}
	offset := indexInParent(host)
	if end {
		offset++
	}

	return boundary{node: host.Parent(), offset: offset}
}

// Direction reports how the selection runs through the tree.
func (s *selection) Direction() dom.SelectionDirection {
	if s.IsCollapsed() {
		return dom.SelectionDirectionNone
	}
	if s.backward {
		return dom.SelectionDirectionBackward
	}

	return dom.SelectionDirectionForward
}

// IsCollapsed reports whether the selection is empty or a caret.
func (s *selection) IsCollapsed() bool {
	s.doc.assertInTask()

	return s.active == nil || s.active.IsCollapsed()
}

// RangeCount returns zero or one.
func (s *selection) RangeCount() int {
	s.doc.assertInTask()
	if s.active == nil {
		return 0
	}

	return 1
}

// GetRangeAt returns nil for an absent range.
func (s *selection) GetRangeAt(index int) dom.Range {
	s.doc.assertInTask()
	if index != 0 || s.active == nil {
		return nil
	}

	return s.active
}

// AddRange associates a live range only with an empty selection.
func (s *selection) AddRange(r dom.Range) {
	s.doc.assertMutable()
	live, ok := r.(*liveRange)
	if !ok || live == nil || live.doc != s.doc || s.active != nil {
		return
	}
	s.associate(live, false)
}

// RemoveRange disassociates the given active range.
func (s *selection) RemoveRange(r dom.Range) error {
	s.doc.assertMutable()
	if s.active == nil || s.active != r {
		return dom.NotFoundError
	}
	s.RemoveAllRanges()

	return nil
}

// RemoveAllRanges clears the active range and direction.
func (s *selection) RemoveAllRanges() {
	s.doc.assertMutable()
	if s.active != nil {
		s.associate(nil, false)
	}
}

// Empty clears the selection.
func (s *selection) Empty() { s.RemoveAllRanges() }

// Collapse places a caret or clears the selection for nil.
func (s *selection) Collapse(node dom.Node, offset int) error {
	if node == nil {
		s.RemoveAllRanges()

		return nil
	}
	point := boundary{node: node, offset: offset}
	if err := point.validate(s.doc); err != nil {
		return err
	}
	s.associate(s.doc.newRange(point, point), false)

	return nil
}

// CollapseToStart replaces the range with a caret at its start.
func (s *selection) CollapseToStart() error {
	return s.collapseTo(true)
}

// CollapseToEnd replaces the range with a caret at its end.
func (s *selection) CollapseToEnd() error {
	return s.collapseTo(false)
}

func (s *selection) collapseTo(start bool) error {
	s.doc.assertMutable()
	if s.active == nil {
		return dom.InvalidStateError
	}
	point := s.active.end
	if start {
		point = s.active.start
	}

	return s.Collapse(point.node, point.offset)
}

// Extend keeps the anchor fixed and moves the focus.
func (s *selection) Extend(node dom.Node, offset int) error {
	s.doc.assertMutable()
	if s.active == nil {
		return dom.InvalidStateError
	}
	anchor := s.endpoint(true)

	return s.SetBaseAndExtent(anchor.node, anchor.offset, node, offset)
}

// SetBaseAndExtent associates a new range ordered by the supplied points.
func (s *selection) SetBaseAndExtent(
	anchorNode dom.Node,
	anchorOffset int,
	focusNode dom.Node,
	focusOffset int,
) error {
	anchor := boundary{node: anchorNode, offset: anchorOffset}
	focus := boundary{node: focusNode, offset: focusOffset}
	if err := anchor.validate(s.doc); err != nil {
		return err
	}
	if err := focus.validate(s.doc); err != nil {
		return err
	}
	order, err := anchor.compare(focus)
	if err != nil {
		return err
	}
	if order > 0 {
		s.associate(s.doc.newRange(focus, anchor), true)
	} else {
		s.associate(s.doc.newRange(anchor, focus), false)
	}

	return nil
}

// SelectAllChildren selects all contents of node in tree order.
func (s *selection) SelectAllChildren(node dom.Node) error {
	if err := s.doc.validateNode(node); err != nil {
		return err
	}
	start := boundary{node: node}
	end := boundary{node: node, offset: nodeLength(node)}
	s.associate(s.doc.newRange(start, end), false)

	return nil
}

// ContainsNode checks the selected interval against node's contents.
func (s *selection) ContainsNode(node dom.Node, partial bool) bool {
	s.doc.assertInTask()
	r := s.active
	if r == nil || !r.IntersectsNode(node) {
		return false
	}
	if partial {
		return true
	}
	left, _ := r.IsPointInRange(node, 0)
	right, _ := r.IsPointInRange(node, nodeLength(node))

	return left && right
}

// DeleteFromDocument deletes the active range's contents, if any.
func (s *selection) DeleteFromDocument() error {
	s.doc.assertMutable()
	if s.active == nil {
		return nil
	}

	return s.active.DeleteContents()
}

// String returns the selected text in tree order.
func (s *selection) String() string {
	s.doc.assertInTask()
	if s.active == nil {
		return ""
	}

	var selectable func(dom.Node) bool
	if s.doc.runtime != nil {
		selectable = s.doc.runtime.IsUserSelectable
	}

	return s.active.selectedString(selectable)
}

func (s *selection) associate(r *liveRange, backward bool) {
	s.active, s.backward = r, backward
	s.changed()
}

func (s *selection) changed() {
	s.doc.MarkNeedsSync()
	if runtime := runtimeFor(s.doc); runtime != nil {
		runtime.SelectionChanged(s.doc)
	}
}
