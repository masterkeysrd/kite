package dom

import (
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
)

type lineBreak interface{ IsBr() bool }

type contentWalk struct {
	start, end boundary
	remove     bool
	text       *strings.Builder
	// selectable, when set, drops text nodes it rejects from the string
	// output while the walk still visits their siblings and descendants.
	selectable func(dom.Node) bool
}

// String returns selected text, preserving control line breaks.
func (r *liveRange) String() string {
	if r.IsCollapsed() {
		return ""
	}
	var text strings.Builder
	walk := contentWalk{start: r.start, end: r.end, text: &text}
	walk.partial(r.commonAncestor(), nil)

	return text.String()
}

// selectedString is String limited to text the host reports as user
// selectable. The range itself stays pure DOM; only Selection applies this.
func (r *liveRange) selectedString(selectable func(dom.Node) bool) string {
	if selectable == nil {
		return r.String()
	}
	if r.IsCollapsed() {
		return ""
	}

	var text strings.Builder
	walk := contentWalk{start: r.start, end: r.end, text: &text, selectable: selectable}
	walk.partial(r.commonAncestor(), nil)

	return text.String()
}

// CloneContents copies selected public nodes into a detached fragment.
func (r *liveRange) CloneContents() (dom.DocumentFragment, error) {
	return r.contents(false, true)
}

// ExtractContents transfers whole nodes and copies partial branches.
func (r *liveRange) ExtractContents() (dom.DocumentFragment, error) {
	return r.contents(true, true)
}

// DeleteContents removes selected content without constructing a fragment.
func (r *liveRange) DeleteContents() error {
	_, err := r.contents(true, false)

	return err
}

// InsertNode inserts at the start and expands a collapsed range over the result.
func (r *liveRange) InsertNode(node dom.Node) error {
	parent, err := r.insertionParent(node)
	if err != nil {
		return err
	}

	var ref dom.Node
	if text, ok := r.start.node.(dom.TextNode); ok {
		ref, err = text.SplitText(r.start.offset)
		if err != nil {
			return err
		}
	} else {
		ref = parent.FirstChild()
		for range r.start.offset {
			ref = ref.NextSibling()
		}
	}
	if ref == node {
		ref = ref.NextSibling()
	}
	if old := node.Parent(); old != nil {
		old.RemoveChild(node)
	}

	var offset int
	if ref == nil {
		offset = nodeLength(parent)
	} else {
		offset = indexInParent(ref)
	}
	if node.Kind() == dom.KindDocumentFragment {
		offset += nodeLength(node)
	} else {
		offset++
	}
	parent.InsertBefore(node, ref)
	if r.IsCollapsed() {
		r.update(r.start, boundary{node: parent, offset: offset})
	}

	return nil
}

func (r *liveRange) insertionParent(node dom.Node) (dom.Node, error) {
	r.doc.assertMutable()
	if asBase(node) == nil {
		return nil, dom.InvalidNodeTypeError
	}
	if node.Kind() == dom.KindDocument || IsUANode(node) || IsUANode(r.start.node) {
		return nil, dom.HierarchyRequestError
	}
	if owner := node.OwnerDocument(); owner != nil && owner != r.doc {
		return nil, dom.WrongDocumentError
	}
	parent := r.start.node
	if parent.Kind() == dom.KindText {
		parent = parent.Parent()
	}
	if parent == nil || node.Contains(r.start.node) {
		return nil, dom.HierarchyRequestError
	}
	if parent.Kind() == dom.KindDocument && !validDocumentInsertion(parent, node) {
		return nil, dom.HierarchyRequestError
	}

	return parent, nil
}

func validDocumentInsertion(parent, node dom.Node) bool {
	if node.Kind() == dom.KindDocumentFragment {
		if !node.HasChildNodes() {
			return true
		}
		if node.FirstChild() != node.LastChild() {
			return false
		}
		node = node.FirstChild()
	}

	return node.Kind() == dom.KindElement && !parent.HasChildNodes()
}

// SurroundContents wraps a selection that only partially contains text nodes.
func (r *liveRange) SurroundContents(newParent dom.Node) error {
	r.doc.assertMutable()
	ancestor := r.commonAncestor()
	for _, node := range []dom.Node{r.start.node, r.end.node} {
		if node != ancestor && (node.Kind() != dom.KindText || node.Parent() != ancestor) {
			return dom.InvalidStateError
		}
	}
	wrapper, ok := newParent.(dom.Element)
	if !ok {
		if newParent != nil && newParent.Kind() == dom.KindText {
			return dom.HierarchyRequestError
		}

		return dom.InvalidNodeTypeError
	}
	if _, err := r.insertionParent(wrapper); err != nil {
		return err
	}
	if r.IntersectsNode(wrapper) {
		return dom.HierarchyRequestError
	}

	fragment, err := r.ExtractContents()
	if err != nil {
		return err
	}
	wrapper.ReplaceChildren()
	if err := r.InsertNode(wrapper); err != nil {
		return err
	}
	wrapper.AppendChild(fragment)

	return r.SelectNode(wrapper)
}

func (r *liveRange) contents(remove, collect bool) (dom.DocumentFragment, error) {
	r.doc.assertMutable()
	var fragment dom.DocumentFragment
	if collect {
		fragment = r.doc.CreateDocumentFragment()
	}
	if r.IsCollapsed() || IsUANode(r.start.node) {
		return fragment, nil
	}

	ancestor := r.commonAncestor()
	collapse := r.start
	if remove && ancestor != r.start.node {
		branch := branchBelow(ancestor, r.start.node)
		collapse = boundary{node: ancestor, offset: indexInParent(branch) + 1}
	}

	walk := contentWalk{start: r.start, end: r.end, remove: remove}
	walk.partial(ancestor, fragment)
	if remove {
		r.update(collapse, collapse)
	}

	return fragment, nil
}

func (w contentWalk) partial(node, dst dom.Node) {
	if node.Kind() == dom.KindText {
		w.characters(node.(dom.TextNode), dst)

		return
	}

	first, last := 0, nodeLength(node)
	var left, right dom.Node
	if node == w.start.node {
		first = w.start.offset
	} else if node.Contains(w.start.node) {
		left = branchBelow(node, w.start.node)
		first = indexInParent(left)
	}
	if node == w.end.node {
		last = w.end.offset
	} else if node.Contains(w.end.node) {
		right = branchBelow(node, w.end.node)
		last = indexInParent(right) + 1
	}

	index := 0
	for child := range node.ChildNodes() {
		if index >= last {
			break
		}
		index++
		if index <= first {
			continue
		}
		if child == left || child == right {
			w.branch(child, dst)
		} else {
			w.whole(child, dst)
		}
	}
}

func (w contentWalk) branch(node, dst dom.Node) {
	if dst != nil && node.Kind() != dom.KindText {
		dst = dst.AppendChild(node.CloneNode(false))
	}
	w.partial(node, dst)
}

func (w contentWalk) whole(node, dst dom.Node) {
	switch {
	case w.text != nil:
		writeSelectedText(w.text, node, w.selectable)
	case !w.remove:
		dst.AppendChild(node.CloneNode(true))
	case dst != nil:
		dst.AppendChild(node)
	default:
		node.Parent().RemoveChild(node)
	}
}

func (w contentWalk) characters(node dom.TextNode, dst dom.Node) {
	runes := []rune(node.Data())
	start, end := 0, len(runes)
	if w.start.node == node {
		start = min(w.start.offset, end)
	}
	if w.end.node == node {
		end = min(w.end.offset, end)
	}
	if w.text != nil {
		if w.selectable == nil || w.selectable(node) {
			w.text.WriteString(string(runes[start:end]))
		}

		return
	}

	doc := node.OwnerDocument().(*Document)
	if dst != nil {
		dst.AppendChild(doc.CreateTextNode(string(runes[start:end])))
	}
	if w.remove && end > start {
		doc.ranges.deleteText(node, start, end)
		node.SetData(string(append(runes[:start], runes[end:]...)))
	}
}

func writeSelectedText(text *strings.Builder, node dom.Node, selectable func(dom.Node) bool) {
	if node.Kind() == dom.KindText {
		if selectable == nil || selectable(node) {
			text.WriteString(node.(dom.TextNode).Data())
		}

		return
	}
	if br, ok := node.(lineBreak); ok && br.IsBr() {
		if selectable == nil || selectable(node) {
			text.WriteByte('\n')
		}
	}
	for child := range node.ChildNodes() {
		writeSelectedText(text, child, selectable)
	}
}
