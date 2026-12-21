//go:build js && wasm

package web

import (
	"fmt"
	"syscall/js"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// mirrorContainerCSS hides the mirror from sight and pointer input while
// leaving it in the browser's accessibility tree: opacity does not remove an
// element from that tree, and pointer-events keeps it from covering the canvas.
const mirrorContainerCSS = `
position: fixed;
overflow: hidden;
opacity: 0;
pointer-events: none;
z-index: -1;
margin: 0;
padding: 0;
border: 0;
`

// mirrorElementCSS places one mirror element over the canvas.
const mirrorElementCSS = `
position: absolute;
overflow: hidden;
margin: 0;
padding: 0;
border: 0;
pointer-events: none;
`

// ariaMirror is the hidden DOM subtree that shows a window's accessibility
// tree to the browser. It is created on the first update.
type ariaMirror struct {
	container js.Value
	polite    js.Value
	assertive js.Value
	prefix    string
	nodes     map[a11y.NodeID]*mirrorNode
	focused   a11y.NodeID
	liveText  map[string]string
	// syncing is set while the mirror moves DOM focus itself, so the focus
	// listener does not report that move back as a request.
	syncing bool
	ready   bool
}

// mirrorNode is the DOM element of one accessibility node and the listeners
// attached to it.
type mirrorNode struct {
	el    js.Value
	spec  mirrorSpec
	click js.Func
	focus js.Func
}

// UpdateAccessibility reconciles the hidden ARIA mirror with tree and moves
// DOM focus to the focused node.
func (w *Window) UpdateAccessibility(tree a11y.Tree) {
	if w.closed {
		return
	}

	m := &w.mirror
	m.ensure(w)
	m.place(w)
	m.reconcile(w, tree)
	m.syncFocus(w, tree.Focused)
}

// AnnounceAccessibility speaks msg through the polite or assertive live
// region.
func (w *Window) AnnounceAccessibility(msg a11y.Announcement) {
	if w.closed || msg.Text == "" {
		return
	}

	m := &w.mirror
	m.ensure(w)

	politeness := liveRegionFor(msg)
	region := m.polite

	if politeness == liveAssertive {
		region = m.assertive
	}

	text := liveText(m.liveText[politeness], msg.Text)
	m.liveText[politeness] = text
	region.Set("textContent", text)
}

// closeAccessibility removes the mirror and releases its listeners.
func (w *Window) closeAccessibility() {
	m := &w.mirror
	if !m.ready {
		return
	}

	for id := range m.nodes {
		m.remove(id)
	}

	m.container.Call("remove")
	*m = ariaMirror{}
}

// ensure creates the container and the live regions on first use.
func (m *ariaMirror) ensure(w *Window) {
	if m.ready {
		return
	}

	doc := w.document
	m.prefix = mirrorPrefixOf(uint64(w.winID))
	m.nodes = map[a11y.NodeID]*mirrorNode{}
	m.liveText = map[string]string{}

	m.container = doc.Call("createElement", "div")
	m.container.Get("style").Set("cssText", mirrorContainerCSS)
	m.container.Call("setAttribute", "data-kite-accessibility", "mirror")

	m.polite = newLiveRegion(doc, livePolite)
	m.assertive = newLiveRegion(doc, liveAssertive)
	m.container.Call("appendChild", m.polite)
	m.container.Call("appendChild", m.assertive)

	parent := w.canvas.Get("parentNode")
	if !parent.Truthy() {
		parent = doc.Get("body")
	}

	parent.Call("appendChild", m.container)
	m.ready = true
}

// newLiveRegion returns an element that speaks changes to its text.
func newLiveRegion(doc js.Value, politeness string) js.Value {
	region := doc.Call("createElement", "div")
	region.Call("setAttribute", "aria-live", politeness)
	region.Call("setAttribute", "aria-atomic", ariaTrue)
	region.Call("setAttribute", "role", liveRole(politeness))

	return region
}

// liveRole returns the role that matches a live region's politeness.
func liveRole(politeness string) string {
	if politeness == liveAssertive {
		return "alert"
	}

	return "status"
}

// place lays the container over the canvas.
func (m *ariaMirror) place(w *Window) {
	bounds := w.canvas.Call("getBoundingClientRect")
	style := m.container.Get("style")

	style.Set("left", fmt.Sprintf("%gpx", bounds.Get("left").Float()))
	style.Set("top", fmt.Sprintf("%gpx", bounds.Get("top").Float()))
	style.Set("width", fmt.Sprintf("%gpx", bounds.Get("width").Float()))
	style.Set("height", fmt.Sprintf("%gpx", bounds.Get("height").Float()))
}

// reconcile creates, updates and removes elements so they match tree.
func (m *ariaMirror) reconcile(w *Window, tree a11y.Tree) {
	present := make(map[a11y.NodeID]bool, len(tree.Nodes))

	for i := range tree.Nodes {
		node := &tree.Nodes[i]
		present[node.ID] = true

		spec := mirrorSpecOf(node, m.prefix)

		if existing := m.nodes[node.ID]; existing != nil && existing.spec.Tag != spec.Tag {
			m.remove(node.ID)
		}

		mirrored := m.nodes[node.ID]
		if mirrored == nil {
			mirrored = m.create(w, node.ID, spec.Tag)
		}

		mirrored.apply(&spec)
	}

	for id := range m.nodes {
		if !present[id] {
			m.remove(id)
		}
	}

	m.arrange(tree)
}

// create makes the element for id and attaches its listeners.
func (m *ariaMirror) create(w *Window, id a11y.NodeID, tag string) *mirrorNode {
	el := w.document.Call("createElement", tag)
	el.Get("style").Set("cssText", mirrorElementCSS)

	mirrored := &mirrorNode{el: el}

	mirrored.click = js.FuncOf(func(js.Value, []js.Value) any {
		w.emit(&backend.RawAccessibilityActionEvent{
			Request: a11y.ActionRequest{NodeID: id, Action: a11y.ActionKindPress},
		})

		return nil
	})

	mirrored.focus = js.FuncOf(func(js.Value, []js.Value) any {
		if m.syncing || m.focused == id {
			return nil
		}

		w.emit(&backend.RawAccessibilityActionEvent{
			Request: a11y.ActionRequest{NodeID: id, Action: a11y.ActionKindFocus},
		})

		return nil
	})

	el.Call("addEventListener", "click", mirrored.click)
	el.Call("addEventListener", "focus", mirrored.focus)
	m.nodes[id] = mirrored

	return mirrored
}

// remove detaches the element of id and releases its listeners.
func (m *ariaMirror) remove(id a11y.NodeID) {
	mirrored := m.nodes[id]
	if mirrored == nil {
		return
	}

	mirrored.el.Call("removeEventListener", "click", mirrored.click)
	mirrored.el.Call("removeEventListener", "focus", mirrored.focus)
	mirrored.click.Release()
	mirrored.focus.Release()
	mirrored.el.Call("remove")
	delete(m.nodes, id)
}

// apply brings the element in line with spec, touching only what changed.
func (n *mirrorNode) apply(spec *mirrorSpec) {
	if n.spec.equal(spec) {
		return
	}

	set, remove := attrChanges(n.spec.Attrs, spec.Attrs)
	for name, value := range set {
		n.el.Call("setAttribute", name, value)
	}

	for _, name := range remove {
		n.el.Call("removeAttribute", name)
	}

	if spec.Tag == tagInput || spec.Tag == tagTextarea {
		n.el.Set("value", spec.Value)
	} else if spec.Text != n.spec.Text {
		n.el.Set("textContent", spec.Text)
	}

	style := n.el.Get("style")
	style.Set("left", fmt.Sprintf("%gpx", spec.Left))
	style.Set("top", fmt.Sprintf("%gpx", spec.Top))
	style.Set("width", fmt.Sprintf("%gpx", spec.Width))
	style.Set("height", fmt.Sprintf("%gpx", spec.Height))

	n.spec = *spec
}

// arrange nests the elements as tree nests the nodes and keeps sibling order.
func (m *ariaMirror) arrange(tree a11y.Tree) {
	if root := m.nodes[tree.Root]; root != nil {
		m.container.Call("appendChild", root.el)
	}

	for i := range tree.Nodes {
		node := &tree.Nodes[i]
		parent := m.nodes[node.ID]

		if parent == nil {
			continue
		}

		for index, childID := range node.Children {
			child := m.nodes[childID]
			if child == nil {
				continue
			}

			current := parent.el.Get("children").Index(index)
			if current.Equal(child.el) {
				continue
			}

			parent.el.Call("insertBefore", child.el, current)
		}
	}
}

// syncFocus moves DOM focus to the focused node when assistive technology is
// already navigating the mirror or nothing holds focus. It never takes focus
// from the canvas, which would route keyboard input away from the app.
func (m *ariaMirror) syncFocus(w *Window, focused a11y.NodeID) {
	previous := m.focused
	m.focused = focused

	if focused == previous {
		return
	}

	target := m.nodes[focused]
	if target == nil || !m.mayMoveFocus(w) {
		return
	}

	m.syncing = true
	target.el.Call("focus", map[string]any{"preventScroll": true})
	m.syncing = false
}

// mayMoveFocus reports whether DOM focus sits in the mirror or nowhere.
func (m *ariaMirror) mayMoveFocus(w *Window) bool {
	active := w.document.Get("activeElement")
	if !active.Truthy() || active.Equal(w.document.Get("body")) {
		return true
	}

	return m.container.Call("contains", active).Bool()
}
