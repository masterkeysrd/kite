package engine

import (
	"math"
	"strconv"
	"sync"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// AccessibilityProjector turns the public logical DOM into [a11y.Tree]
// snapshots and routes assistive-technology requests back to elements. It
// belongs to one document and runs on that document's loop.
type AccessibilityProjector struct {
	ids      map[dom.Element]a11y.NodeID
	byID     map[a11y.NodeID]dom.Element
	next     a11y.NodeID
	lastHash treeFingerprint
	hasLast  bool
	version  uint64
}

// elementBoundsCollector computes viewport bounds for every rendered element
// in one top-down pass.
type elementBoundsCollector interface {
	CollectElementBounds(out map[dom.Element]geom.Rect)
}

// projectionScratch holds reusable buffers for one Project call. Pooling them
// avoids retaining megabytes per window while keeping steady-state projection
// allocation-light.
type projectionScratch struct {
	bounds   map[dom.Element]geom.Rect
	seen     map[dom.Element]a11y.NodeID
	nodes    []a11y.Node
	emitted  []emittedNode
	childBuf []a11y.NodeID
	kidStack []a11y.NodeID
}

var projectionPool = sync.Pool{
	New: func() any {
		return &projectionScratch{
			bounds: map[dom.Element]geom.Rect{},
			seen:   map[dom.Element]a11y.NodeID{},
		}
	},
}

func acquireProjectionScratch() *projectionScratch {
	s := projectionPool.Get().(*projectionScratch)
	clear(s.bounds)
	clear(s.seen)
	clear(s.nodes)
	clear(s.emitted)
	s.nodes = s.nodes[:0]
	s.emitted = s.emitted[:0]
	s.childBuf = s.childBuf[:0]
	s.kidStack = s.kidStack[:0]

	return s
}

func releaseProjectionScratch(s *projectionScratch) {
	clear(s.bounds)
	clear(s.seen)
	clear(s.nodes)
	clear(s.emitted)
	s.nodes = s.nodes[:0]
	s.emitted = s.emitted[:0]
	s.childBuf = s.childBuf[:0]
	s.kidStack = s.kidStack[:0]
	projectionPool.Put(s)
}

// maskedText is implemented by text controls that display a password mask.
type maskedText interface{ MaskedText() bool }

// projection is the state of one Project call.
type projection struct {
	owner     *AccessibilityProjector
	layout    internaldom.Geometry
	scratch   *projectionScratch
	hasBounds bool
	active    dom.Element
	modalOpen bool
}

// emittedNode remembers an element's node and ARIA snapshot so ID references
// resolve once every node has an ID.
type emittedNode struct {
	el    dom.Element
	index int
	aria  dom.AriaState
}

// NewAccessibilityProjector returns a projector with no assigned IDs.
func NewAccessibilityProjector() *AccessibilityProjector {
	return &AccessibilityProjector{
		ids:  map[dom.Element]a11y.NodeID{},
		byID: map[a11y.NodeID]dom.Element{},
	}
}

// Project snapshots doc's accessible elements. It returns the tree and true
// only when the snapshot differs from the last one returned, so unchanged
// frames cost no platform update. The caller owns the returned tree.
func (p *AccessibilityProjector) Project(
	doc dom.Document,
	layout internaldom.Geometry,
) (a11y.Tree, bool) {
	scratch := acquireProjectionScratch()
	defer releaseProjectionScratch(scratch)

	hasBounds := false
	if collector, ok := layout.(elementBoundsCollector); ok {
		collector.CollectElementBounds(scratch.bounds)
		hasBounds = true
	}

	proj := projection{
		owner:     p,
		layout:    layout,
		scratch:   scratch,
		hasBounds: hasBounds,
		active:    focusedElement(doc),
		modalOpen: internaldom.TopModal(doc) != nil,
	}

	root := proj.rootOf(doc)
	if root != nil {
		proj.visit(root, 0, false)
	}

	proj.resolveRefs()

	tree := a11y.Tree{Nodes: scratch.nodes}
	if len(scratch.nodes) > 0 {
		tree.Root = scratch.nodes[0].ID
	}

	if proj.active != nil {
		tree.Focused = scratch.seen[proj.active]
	}

	p.retain(scratch.seen)

	fp := fingerprintTree(tree)
	if p.hasLast && fp == p.lastHash {
		return a11y.Tree{}, false
	}

	p.version++
	tree.Version = p.version
	p.lastHash = fp
	p.hasLast = true

	return tree.Clone(), true
}

// Invalidate forgets the last snapshot, so the next Project reports a change
// even if nothing differs. Use it when the receiver of the snapshots lost
// them.
func (p *AccessibilityProjector) Invalidate() { p.hasLast = false }

// Resolve returns the element projected as id in the last snapshot, or nil.
func (p *AccessibilityProjector) Resolve(id a11y.NodeID) dom.Element {
	if id == 0 {
		return nil
	}

	return p.byID[id]
}

// HandleAction runs req on its element and reports whether it was applied.
// It runs on the document loop.
func (p *AccessibilityProjector) HandleAction(
	doc dom.Document,
	req a11y.ActionRequest,
) bool {
	el := p.Resolve(req.NodeID)
	if el == nil || !el.IsConnected() {
		return false
	}

	if req.Action == a11y.ActionKindScrollIntoView {
		el.ScrollIntoView(dom.ScrollIntoViewOptions{
			Block:  dom.ScrollLogicalNearest,
			Inline: dom.ScrollLogicalNearest,
		})

		return true
	}

	state := dom.AriaOf(el)
	if state.Disabled {
		return false
	}

	switch req.Action {
	case a11y.ActionKindFocus:
		return focusElement(doc, el)
	case a11y.ActionKindPress:
		return pressElement(el)
	case a11y.ActionKindExpand:
		return toggleExpanded(el, state, dom.ExpandedFalse)
	case a11y.ActionKindCollapse:
		return toggleExpanded(el, state, dom.ExpandedTrue)
	}

	return false
}

// retain keeps only the IDs of seen elements and indexes them for Resolve.
func (p *AccessibilityProjector) retain(seen map[dom.Element]a11y.NodeID) {
	for el := range p.ids {
		if _, ok := seen[el]; !ok {
			delete(p.ids, el)
		}
	}

	clear(p.byID)

	for el, id := range seen {
		p.byID[id] = el
	}
}

// idFor returns el's stable ID, assigning one on first sight.
func (p *AccessibilityProjector) idFor(el dom.Element) a11y.NodeID {
	if id, ok := p.ids[el]; ok {
		return id
	}

	p.next++
	p.ids[el] = p.next

	return p.next
}

// rootOf picks the element the tree starts at.
func (j *projection) rootOf(doc dom.Document) dom.Element {
	root := doc.Body()
	if root == nil {
		root = doc.DocumentElement()
	}

	if root == nil || dom.IsAriaHidden(root) {
		return nil
	}

	return root
}

// visit emits el under parent, or flattens it into parent. Direct emitted
// child IDs are pushed onto scratch.kidStack and copied into one contiguous
// scratch.childBuf slab after children finish, avoiding per-node slice allocs.
func (j *projection) visit(el dom.Element, parent a11y.NodeID, collect bool) {
	state := dom.AriaOf(el)
	if state.Hidden {
		return
	}

	inert, prune := nodeInert(el, j.modalOpen)
	if prune {
		return
	}
	if inert {
		j.visitChildren(el, parent, collect)

		return
	}

	var bounds geom.Rect
	var rendered bool
	if j.hasBounds {
		bounds, rendered = j.scratch.bounds[el]
	} else {
		bounds, rendered = j.layout.BoundingClientRect(el)
	}
	if !rendered {
		return
	}

	if flattened(state.Role, el) {
		j.visitChildren(el, parent, collect)

		return
	}

	id := j.owner.idFor(el)
	index := len(j.scratch.nodes)

	j.scratch.seen[el] = id
	j.scratch.nodes = append(j.scratch.nodes, j.nodeOf(el, state, id, parent, bounds))
	if state.ActiveDescendant != nil ||
		len(state.LabelledBy) > 0 ||
		len(state.DescribedBy) > 0 ||
		len(state.Controls) > 0 {
		j.scratch.emitted = append(j.scratch.emitted, emittedNode{
			el:    el,
			index: index,
			aria:  state,
		})
	}

	if collect {
		j.scratch.kidStack = append(j.scratch.kidStack, id)
	}

	mark := len(j.scratch.kidStack)
	j.visitChildren(el, id, true)
	if len(j.scratch.kidStack) > mark {
		start := len(j.scratch.childBuf)
		j.scratch.childBuf = append(j.scratch.childBuf, j.scratch.kidStack[mark:]...)
		j.scratch.kidStack = j.scratch.kidStack[:mark]
		j.scratch.nodes[index].Children = j.scratch.childBuf[start:len(j.scratch.childBuf)]
	}
}

// visitChildren visits the public child elements of el without allocating an
// iterator closure.
func (j *projection) visitChildren(el dom.Element, parent a11y.NodeID, collect bool) {
	for child := el.FirstElementChild(); child != nil; child = child.NextElementSibling() {
		j.visit(child, parent, collect)
	}
}

// nodeOf builds the flat node for el without ID references.
func (j *projection) nodeOf(
	el dom.Element,
	state dom.AriaState,
	id a11y.NodeID,
	parent a11y.NodeID,
	bounds geom.Rect,
) a11y.Node {
	focusable := el.IsFocusable()
	focused := j.active == el

	node := a11y.Node{
		ID:              id,
		ParentID:        parent,
		Role:            string(state.Role),
		Name:            nameOf(el, state.Role),
		Description:     dom.AccessibleDescription(el),
		Value:           valueOf(el, state),
		RoleDescription: state.RoleDescription,
		Placeholder:     state.Placeholder,
		KeyShortcuts:    state.KeyShortcuts,
		Live:            liveOf(state.Live),
		ValueText:       state.ValueText,
		Bounds:          bounds,
		States:          statesOf(state, focusable, focused),
		Actions:         actionsOf(state, focusable),
		HasValueNow:     state.HasValueNow,
		HasValueMin:     state.HasValueMin,
		HasValueMax:     state.HasValueMax,
		ValueNow:        state.ValueNow,
		ValueMin:        state.ValueMin,
		ValueMax:        state.ValueMax,
		Level:           state.Level,
		PosInSet:        state.PosInSet,
		SetSize:         state.SetSize,
		RowCount:        state.RowCount,
		ColCount:        state.ColCount,
		RowIndex:        state.RowIndex,
		ColIndex:        state.ColIndex,
	}

	return node
}

// resolveRefs maps ID-reference elements to the NodeIDs of emitted nodes.
// References to elements that are not in the tree are dropped.
func (j *projection) resolveRefs() {
	for _, item := range j.scratch.emitted {
		node := &j.scratch.nodes[item.index]

		if item.aria.ActiveDescendant != nil {
			node.ActiveDescendant = j.scratch.seen[item.aria.ActiveDescendant]
		}

		node.LabelledBy = j.idsOf(item.aria.LabelledBy)
		node.DescribedBy = j.idsOf(item.aria.DescribedBy)
		node.Controls = j.idsOf(item.aria.Controls)
	}
}

// idsOf returns the IDs of the listed elements that were emitted.
func (j *projection) idsOf(els []dom.Element) []a11y.NodeID {
	var ids []a11y.NodeID

	for _, el := range els {
		if id, ok := j.scratch.seen[el]; ok {
			ids = append(ids, id)
		}
	}

	return ids
}

// nameOf computes the accessible name. Computing a name walks the whole
// document for associated labels, so structural nodes that carry no naming
// attribute skip it; they have no name to announce.
func nameOf(el dom.Element, role dom.Role) string {
	if role == dom.RoleGeneric || role == "" {
		_, labelled := el.Attribute("aria-labelledby")
		_, labelText := el.Attribute("aria-label")

		if !labelled && !labelText {
			return ""
		}
	}

	return dom.AccessibleName(el)
}

// focusedElement returns the element holding real focus, or nil.
func focusedElement(doc dom.Document) dom.Element {
	active := doc.ActiveElement()
	if active == nil || !doc.IsElementFocused(active) {
		return nil
	}

	return active
}

// flattened reports whether an element with role adds no node of its own. A
// focusable element keeps its node so focus has a target.
func flattened(role dom.Role, el dom.Element) bool {
	if role != dom.RolePresentation && role != dom.RoleNone {
		return false
	}

	return !el.IsFocusable()
}

// liveOf names the aria-live politeness, or "" when updates are not announced.
func liveOf(mode dom.LiveMode) string {
	switch mode {
	case dom.LivePolite:
		return "polite"
	case dom.LiveAssertive:
		return "assertive"
	}

	return ""
}

// valueOf reads the value of a form control that is not a toggle. Password
// text never leaves the document.
func valueOf(el dom.Element, state dom.AriaState) string {
	control, ok := el.(dom.FormControl)
	if !ok || state.Checked != dom.CheckedUnset {
		return ""
	}

	if isPassword(el) {
		return ""
	}

	switch value := control.Value().(type) {
	case string:
		return value
	case int:
		return strconv.Itoa(value)
	case float32:
		return strconv.FormatFloat(float64(value), 'g', -1, 32)
	case float64:
		return strconv.FormatFloat(value, 'g', -1, 64)
	}

	return ""
}

// isPassword reports whether el hides its text from the screen.
func isPassword(el dom.Element) bool {
	if kind, _ := el.Attribute("type"); kind == "password" {
		return true
	}

	masked, ok := el.(maskedText)

	return ok && masked.MaskedText()
}

// statesOf converts an ARIA snapshot into the state bitmask.
func statesOf(state dom.AriaState, focusable, focused bool) a11y.StateMask {
	var mask a11y.StateMask

	mask |= flag(focused, a11y.StateFocused)
	mask |= flag(focusable, a11y.StateFocusable)
	mask |= flag(state.Disabled, a11y.StateDisabled)
	mask |= flag(state.Checked == dom.CheckedTrue, a11y.StateChecked)
	mask |= flag(state.Checked == dom.CheckedMixed, a11y.StateMixed)
	mask |= flag(state.Pressed == dom.PressedTrue, a11y.StatePressed)
	mask |= flag(state.Pressed == dom.PressedMixed, a11y.StatePressed|a11y.StateMixed)
	mask |= flag(state.Expanded == dom.ExpandedTrue, a11y.StateExpanded)
	mask |= flag(state.Expanded == dom.ExpandedFalse, a11y.StateCollapsed)
	mask |= flag(state.Selected == dom.SelectedTrue, a11y.StateSelected)
	mask |= flag(state.Modal, a11y.StateModal)
	mask |= flag(state.ReadOnly, a11y.StateReadOnly)
	mask |= flag(state.Required, a11y.StateRequired)
	mask |= flag(state.Invalid != dom.AriaInvalidFalse, a11y.StateInvalid)
	mask |= flag(state.Busy, a11y.StateBusy)
	mask |= flag(state.Multiline, a11y.StateMultiline)
	mask |= flag(state.Multiselectable, a11y.StateMultiselectable)

	return mask
}

// flag returns bit when on holds, and zero otherwise.
func flag(on bool, bit a11y.StateMask) a11y.StateMask {
	if on {
		return bit
	}

	return 0
}

// actionsOf lists what assistive technology may ask of an element.
func actionsOf(state dom.AriaState, focusable bool) a11y.ActionMask {
	mask := a11y.ActionScrollIntoView

	if state.Disabled {
		return mask
	}

	if focusable {
		mask |= a11y.ActionFocus
	}

	if pressable(state.Role) {
		mask |= a11y.ActionPress
	}

	switch state.Expanded {
	case dom.ExpandedTrue:
		mask |= a11y.ActionCollapse
	case dom.ExpandedFalse:
		mask |= a11y.ActionExpand
	}

	return mask
}

// pressable reports whether role is activated by a press.
func pressable(role dom.Role) bool {
	switch role {
	case dom.RoleButton, dom.RoleCheckbox, dom.RoleRadio, dom.RoleSwitch,
		dom.RoleLink, dom.RoleTab, dom.RoleMenuItem, dom.RoleMenuItemCheckbox,
		dom.RoleMenuItemRadio, dom.RoleOption, dom.RoleCombobox:
		return true
	}

	return false
}

// focusElement focuses el when it can take focus.
func focusElement(doc dom.Document, el dom.Element) bool {
	if !el.IsFocusable() {
		return false
	}

	el.Focus()

	return doc.IsElementFocused(el)
}

// pressElement focuses el when possible, then sends it a trusted click as a
// keyboard activation would.
func pressElement(el dom.Element) bool {
	if el.IsFocusable() {
		el.Focus()
	}

	return click(el)
}

// toggleExpanded clicks el when it is in the from state. An element already
// in the requested state is left alone and counts as handled.
func toggleExpanded(
	el dom.Element,
	state dom.AriaState,
	from dom.ExpandedState,
) bool {
	switch state.Expanded {
	case dom.ExpandedUnset:
		return false
	case from:
		return click(el)
	}

	return true
}

// click fires a trusted primary click at the center of el.
func click(el dom.Element) bool {
	var center geom.Point

	if bounds, ok := el.GetBoundingClientRect(); ok {
		center = geom.Point{
			X: bounds.Origin.X + bounds.Size.Width/2,
			Y: bounds.Origin.Y + bounds.Size.Height/2,
		}
	}

	ev := event.NewMouseEvent(event.EventClick, center, event.ButtonNone, 0)
	internaldom.Fire(el, ev)

	return true
}

// treeFingerprint identifies an [a11y.Tree] without keeping a duplicate copy
// of every projected node in memory.
type treeFingerprint struct {
	h1, h2  uint64
	nodes   int
	root    a11y.NodeID
	focused a11y.NodeID
}

const (
	fnvOffset1 uint64 = 14695981039346656037
	fnvOffset2 uint64 = 0x6c62272e07bb0142
	fnvPrime   uint64 = 1099511628211
)

type pairHash struct{ h1, h2 uint64 }

func (h *pairHash) u64(v uint64) {
	h.h1 = (h.h1 ^ v) * fnvPrime
	h.h2 = (h.h2 ^ (v*0x9e3779b97f4a7c15 + 1)) * fnvPrime
}

func (h *pairHash) str(s string) {
	h.u64(uint64(len(s)))
	for i := range len(s) {
		b := uint64(s[i])
		h.h1 = (h.h1 ^ b) * fnvPrime
		h.h2 = (h.h2 ^ (b + uint64(i)*31)) * fnvPrime
	}
}

func (h *pairHash) ids(list []a11y.NodeID) {
	h.u64(uint64(len(list)))
	for _, id := range list {
		h.u64(uint64(id))
	}
}

func (h *pairHash) optFloat(set bool, v float64) {
	if !set {
		h.u64(0)

		return
	}

	h.u64(1)
	h.u64(math.Float64bits(v))
}

func fingerprintTree(tree a11y.Tree) treeFingerprint {
	h := pairHash{h1: fnvOffset1, h2: fnvOffset2}
	h.u64(uint64(tree.Root))
	h.u64(uint64(tree.Focused))
	h.u64(uint64(len(tree.Nodes)))

	for i := range tree.Nodes {
		n := &tree.Nodes[i]
		h.u64(uint64(n.ID))
		h.u64(uint64(n.ParentID))
		h.ids(n.Children)
		h.str(n.Role)
		h.str(n.Name)
		h.str(n.Description)
		h.str(n.Value)
		h.str(n.RoleDescription)
		h.str(n.Placeholder)
		h.str(n.KeyShortcuts)
		h.str(n.Live)
		h.str(n.ValueText)
		h.u64(uint64(math.Float32bits(n.Bounds.Origin.X)))
		h.u64(uint64(math.Float32bits(n.Bounds.Origin.Y)))
		h.u64(uint64(math.Float32bits(n.Bounds.Size.Width)))
		h.u64(uint64(math.Float32bits(n.Bounds.Size.Height)))
		h.u64(uint64(n.States))
		h.u64(uint64(n.Actions))
		h.optFloat(n.HasValueNow, n.ValueNow)
		h.optFloat(n.HasValueMin, n.ValueMin)
		h.optFloat(n.HasValueMax, n.ValueMax)
		h.u64(uint64(n.Level))
		h.u64(uint64(n.PosInSet))
		h.u64(uint64(n.SetSize))
		h.u64(uint64(n.RowCount))
		h.u64(uint64(n.ColCount))
		h.u64(uint64(n.RowIndex))
		h.u64(uint64(n.ColIndex))
		h.u64(uint64(n.ActiveDescendant))
		h.ids(n.LabelledBy)
		h.ids(n.DescribedBy)
		h.ids(n.Controls)
	}

	return treeFingerprint{
		h1:      h.h1,
		h2:      h.h2,
		nodes:   len(tree.Nodes),
		root:    tree.Root,
		focused: tree.Focused,
	}
}
