package focus

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

// Reason describes how focus was acquired on the current element. It is used
// by painters to decide whether to draw a visible focus indicator (ring).
type Reason uint8

const (
	// ReasonProgrammatic means the application called Focus() directly.
	ReasonProgrammatic Reason = iota
	// ReasonPointer means the element was focused via mouse or touch.
	ReasonPointer
	// ReasonKeyboard means the element was focused via the keyboard (Tab,
	// arrow keys, keyboard shortcut). Painters should show a focus ring.
	ReasonKeyboard
	// ReasonRestore means focus was restored automatically when a Scope was
	// popped (e.g. a modal was closed).
	ReasonRestore
)

// SpatialNavigateFunc is registered by the spatial focus package to avoid circular package dependencies.
var SpatialNavigateFunc func(m *Manager, dir dom.Direction) bool

// Manager directs focus transitions and navigation on the owning document loop.
type Manager struct {
	doc              dom.Document
	recordActive     func(dom.Element)
	readFocus        func() dom.Element
	isRendered       func(dom.Node) bool
	reason           Reason
	scopes           []*dom.FocusScope
	initialFocusDone bool
}

var _ internaldom.Focus = (*Manager)(nil)

// NewManager uses a live rendered check. A nil check treats every element as
// rendered, but still checks logical focusability, disabled state and scope
// membership. Bind the host before operating on focus.
func NewManager(doc dom.Document, isRendered func(dom.Node) bool) *Manager {
	return &Manager{
		doc:        doc,
		isRendered: isRendered,
		scopes:     []*dom.FocusScope{{Root: doc}},
	}
}

// BindHost binds the runtime and keeps both focus callbacks private to the manager.
func (m *Manager) BindHost(runtime internaldom.Runtime) {
	m.recordActive, m.readFocus = internaldom.BindHost(m.doc, runtime)
}

// Document returns the logical document root.
func (m *Manager) Document() dom.Document { return m.doc }

// Reason returns the reason the current focus was acquired.
func (m *Manager) Reason() Reason { return m.reason }

// IsFocusVisible reports whether el is focused AND focus was acquired via the
// keyboard. Painters consult this to decide whether to draw a focus ring,
// matching the web :focus-visible heuristic.
func (m *Manager) IsFocusVisible(el dom.Element) bool {
	return el != nil && m.readFocus() == el && m.reason == ReasonKeyboard
}

// ActiveScopeInternal returns the top of the scope stack, or nil if the stack is
// empty (should not happen after NewManager).
func (m *Manager) ActiveScopeInternal() *dom.FocusScope {
	for len(m.scopes) > 1 {
		top := m.scopes[len(m.scopes)-1]
		if top.Root == nil || !top.Root.IsConnected() {
			m.scopes = m.scopes[:len(m.scopes)-1]
			continue
		}
		break
	}
	if len(m.scopes) == 0 {
		return nil
	}
	return m.scopes[len(m.scopes)-1]
}

// ActiveScope returns the innermost connected focus scope.
func (m *Manager) ActiveScope() *dom.FocusScope {
	return m.ActiveScopeInternal()
}

// --- Mutation -----------------------------------------------------------------

// SetFocus attempts to move keyboard focus to el with the supplied reason.
// It returns false (and is a no-op) if el does not pass the focusable filter:
//
//   - el's IsFocusable() must be true
//   - if el implements dom.Disableable, IsDisabled() must be false
//   - the host's rendered check must accept el when supplied
//   - el must be a descendant of (or equal to) the active scope's Root
//
// When the focus changes, blur/focusout are dispatched on the previous
// target and focus/focusin are dispatched on el. DirtyPaint is marked on
// both the old and new nodes so painters can update focus rings.
func (m *Manager) SetFocus(el dom.Element, reason Reason) bool {
	if el == nil {
		m.setFocus(nil, reason)
		return true
	}
	if !m.IsFocusable(el, m.ActiveScopeInternal()) {
		return false
	}
	m.setFocus(el, reason)
	return true
}

// RequestFocus applies a programmatic focus request, with nil clearing focus.
func (m *Manager) RequestFocus(el dom.Element) {
	if el == nil {
		m.Blur()

		return
	}
	m.SetFocus(el, ReasonProgrammatic)
}

// FocusLeaving restores focus to the nearest eligible ancestor before unlinking.
func (m *Manager) FocusLeaving(subtree dom.Node) {
	for n := subtree.Parent(); n != nil; n = n.Parent() {
		el, ok := n.(dom.Element)
		if ok && el.TabIndex() >= 0 && m.SetFocus(el, ReasonProgrammatic) {
			return
		}
	}

	m.Blur()
}

// Blur clears the current focus without moving it to another element.
// blur/focusout event are dispatched on the previously focused node.
func (m *Manager) Blur() {
	if m.readFocus() == nil {
		return
	}
	m.setFocus(nil, ReasonProgrammatic)
}

// setFocus is the single point through which all focus state changes flow.
// It emits focus event and marks paint-dirty on the affected nodes.
func (m *Manager) setFocus(next dom.Element, reason Reason) {
	if next != nil {
		next = internaldom.Outer(next).(dom.Element)
	}
	old := m.readFocus()
	if old == next {
		// Re-focusing the same element still updates the reason. Styles
		// keyed on the reason (focus-visible) must be re-resolved.
		if m.reason != reason && next != nil {
			if de := internaldom.AsDirtyElement(next); de != nil {
				de.MarkStyleDirty()
			}
		}
		m.reason = reason
		return
	}

	if next != nil {
		m.initialFocusDone = true
	}

	m.recordActive(next)
	m.reason = reason

	// Dispatch lose-focus event on old node.
	if old != nil {
		if d := internaldom.AsDirty(old); d != nil {
			d.MarkNeedsSync()
		}
		for cur := dom.Node(old); cur != nil; cur = cur.Parent() {
			if de := internaldom.AsDirtyElement(cur); de != nil {
				de.MarkStyleDirty()
			}
		}
		path := internaldom.AppendEventPath(nil, old)
		etNext := event.EventTarget(nil)
		if next != nil {
			etNext = next
		}
		internaldom.Dispatch(m.doc, event.NewFocusEvent(event.EventBlur, etNext), path)
		internaldom.Dispatch(m.doc, event.NewFocusEvent(event.EventFocusOut, etNext), path)
	}

	// Dispatch gain-focus event on new node.
	if next != nil {
		if d := internaldom.AsDirty(next); d != nil {
			d.MarkNeedsSync()
		}
		for cur := dom.Node(next); cur != nil; cur = cur.Parent() {
			if de := internaldom.AsDirtyElement(cur); de != nil {
				de.MarkStyleDirty()
			}
		}
		path := internaldom.AppendEventPath(nil, next)
		etOld := event.EventTarget(nil)
		if old != nil {
			etOld = old
		}
		internaldom.Dispatch(m.doc, event.NewFocusEvent(event.EventFocus, etOld), path)
		internaldom.Dispatch(m.doc, event.NewFocusEvent(event.EventFocusIn, etOld), path)
	}
}

// --- Tab navigation -----------------------------------------------------------

// FocusNext moves focus to the next focusable node in DOM tree order
// (depth-first, left-to-right) within the active scope, wrapping to the first
// focusable if at the end. Returns false if no focusable candidate exists.
func (m *Manager) FocusNext() bool {
	return m.advance(ReasonKeyboard)
}

func (m *Manager) advance(reason Reason) bool {
	scope := m.ActiveScopeInternal()
	if scope == nil {
		return false
	}
	candidates := m.collectFocusable(scope)
	if len(candidates) == 0 {
		return false
	}
	next := findNext(candidates, m.readFocus())
	m.setFocus(next, reason)
	return true
}

// FocusPrev moves focus to the previous focusable node in DOM tree order within
// the active scope, wrapping to the last focusable if at the beginning. Returns
// false if no focusable candidate exists.
func (m *Manager) FocusPrev() bool {
	scope := m.ActiveScopeInternal()
	if scope == nil {
		return false
	}
	candidates := m.collectFocusable(scope)
	if len(candidates) == 0 {
		return false
	}
	prev := findPrev(candidates, m.readFocus())
	m.setFocus(prev, ReasonKeyboard)
	return true
}

// --- Scope stack -------------------------------------------------------------

// PushScope saves focus and confines navigation to s, trying its autofocus target.
func (m *Manager) PushScope(s *dom.FocusScope) {
	s.PreviousFocus = m.readFocus()
	m.scopes = append(m.scopes, s)
	if s.Autofocus != nil {
		if m.IsFocusable(s.Autofocus, s) {
			m.setFocus(s.Autofocus, ReasonProgrammatic)
		} else {
			m.focusDescendant(s)
		}
	}
}

// PopScope removes the top scope from the stack. If the captured
// PreviousFocus is still focusable (passes the new active scope's filter after
// the pop), focus is restored to it with ReasonRestore; otherwise Blur is
// called.
//
// PopScope is a no-op when only the root scope remains.
func (m *Manager) PopScope() {
	if len(m.scopes) <= 1 {
		// Never pop the root scope.
		return
	}
	top := m.scopes[len(m.scopes)-1]
	m.scopes = m.scopes[:len(m.scopes)-1]

	prev := top.PreviousFocus
	if prev != nil && m.IsFocusable(prev, m.ActiveScopeInternal()) {
		m.setFocus(prev, ReasonRestore)
	} else {
		m.setFocus(nil, ReasonProgrammatic)
	}
}

// ResetScope clears all scopes except the root, and restores focus to the root's PreviousFocus if possible. This is useful for recovering from unexpected states
// (e.g. focus trapped in a modal that failed to close).
func (m *Manager) ResetScope() {
	if len(m.scopes) == 0 {
		return
	}
	root := m.scopes[0]
	m.scopes = []*dom.FocusScope{root}
	m.setFocus(root.PreviousFocus, ReasonRestore)
	m.initialFocusDone = false
}

// SetInitialFocus establishes the initial focus on startup or mount.
// It is a no-op if initial focus has already been set since the last reset.
// The focus is programmatic, so focus-visible styles stay hidden until the
// user navigates with the keyboard.
func (m *Manager) SetInitialFocus() {
	if m.initialFocusDone {
		return
	}
	m.initialFocusDone = true
	if m.readFocus() == nil {
		m.advance(ReasonProgrammatic)
	}
}

// --- Focusable filter --------------------------------------------------------

// IsFocusable reports whether el is a valid focus target within scope.
// An element is focusable iff all four conditions hold:
//
//  1. el's IsFocusable() returns true.
//  2. If the element implements dom.Disableable, IsDisabled() must be false.
//  3. The host's rendered check, if supplied, accepts el.
//  4. el is a descendant of (or equal to) scope.Root
//
// IsFocusable is the single source of truth; all callers (Focus, Next,
// Previous, PushScope Autofocus) delegate to it.
func (m *Manager) IsFocusable(el dom.Element, scope *dom.FocusScope) bool {
	if el == nil {
		return false
	}

	// 1. Check IsFocusable()
	if !el.IsFocusable() {
		return false
	}

	// 2. Check Disableable interface
	if d, ok := el.(dom.Disableable); ok && d.IsDisabled() {
		return false
	}

	if m.isRendered != nil && !m.isRendered(el) {
		return false
	}

	if scope == nil {
		return true
	}
	return isDescendantOrEqual(el, scope.Root)
}

// --- Helpers -----------------------------------------------------------------

// isDescendantOrEqual reports whether n is scope.Root or a descendant of it.
func isDescendantOrEqual(n, root dom.Node) bool {
	if root == nil {
		return true
	}

	for cur := n; cur != nil; cur = cur.Parent() {
		if cur == root {
			return true
		}
	}
	return false
}

// collectFocusable returns all focusable elements within scope in DOM tree order
// (depth-first, left-to-right pre-order walk of the scope's subtree).
func (m *Manager) collectFocusable(scope *dom.FocusScope) []dom.Element {
	if scope == nil || scope.Root == nil {
		return nil
	}
	var out []dom.Element
	walkPreOrder(scope.Root, func(n dom.Node) {
		if el, ok := n.(dom.Element); ok {
			if m.IsFocusable(el, scope) && el.TabIndex() >= 0 {
				out = append(out, el)
			}
		}
	})
	return out
}

// walkPreOrder performs a depth-first pre-order walk of the subtree rooted at
// root, calling fn on every node including root.
func walkPreOrder(root dom.Node, fn func(dom.Node)) {
	if root == nil {
		return
	}
	fn(root)
	for c := root.FirstChild(); c != nil; c = c.NextSibling() {
		walkPreOrder(c, fn)
	}
}

// findNext returns the element that follows current in candidates (wrapping
// around). If current is nil or not in the list, it returns the first element.
func findNext(candidates []dom.Element, current dom.Element) dom.Element {
	if current == nil {
		return candidates[0]
	}
	for i, c := range candidates {
		if c == current {
			return candidates[(i+1)%len(candidates)]
		}
	}
	// current not in candidates (moved outside scope) — start from beginning.
	return candidates[0]
}

// findPrev returns the element that precedes current in candidates (wrapping
// around). If current is nil or not in the list, it returns the last element.
func findPrev(candidates []dom.Element, current dom.Element) dom.Element {
	if current == nil {
		return candidates[len(candidates)-1]
	}
	for i, c := range candidates {
		if c == current {
			idx := (i - 1 + len(candidates)) % len(candidates)
			return candidates[idx]
		}
	}
	// current not in candidates — start from the end.
	return candidates[len(candidates)-1]
}

// NavigateFocus moves focus to a candidate in dir within the active scope.
func (m *Manager) NavigateFocus(dir dom.Direction) bool {
	if SpatialNavigateFunc != nil {
		return SpatialNavigateFunc(m, dir)
	}
	return false
}

func (m *Manager) focusDescendant(s *dom.FocusScope) {
	// If the autofocus target itself is not focusable, walk its descendants
	// in pre-order to find the first focusable element.
	var firstFocusable dom.Element
	walkPreOrder(s.Autofocus, func(n dom.Node) {
		if firstFocusable != nil {
			return
		}
		if el, ok := n.(dom.Element); ok && el != s.Autofocus {
			if m.IsFocusable(el, s) {
				firstFocusable = el
			}
		}
	})
	if firstFocusable != nil {
		m.setFocus(firstFocusable, ReasonProgrammatic)
	}
}
