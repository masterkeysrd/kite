package tui

import (
	"reflect"
	"sync"
	"unsafe"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/ports/tui/element"
)

// --- Event Subscription Registry ----------------------------------------------

const eventPressSubKey event.EventType = "__kitex_button_press"

type subKey struct {
	typ     event.EventType
	capture bool
}

var (
	subMutex      sync.Mutex
	subscriptions = make(map[dom.Node]map[subKey]event.Subscription)
)

func setSubscription(node dom.Node, key subKey, sub event.Subscription) {
	subMutex.Lock()
	defer subMutex.Unlock()
	m, ok := subscriptions[node]
	if !ok {
		m = make(map[subKey]event.Subscription)
		subscriptions[node] = m
	}
	if oldSub, ok := m[key]; ok {
		oldSub.Cancel()
	}
	m[key] = sub
}

func clearSubscription(node dom.Node, key subKey) {
	subMutex.Lock()
	defer subMutex.Unlock()
	if m, ok := subscriptions[node]; ok {
		if oldSub, ok := m[key]; ok {
			oldSub.Cancel()
			delete(m, key)
		}
	}
}

// ClearAllSubscriptions cancels all event subscriptions associated with a DOM node
// and removes the node (and all its descendants) from the tracking map. Reconcilers should invoke this when deleting a node.
func ClearAllSubscriptions(node dom.Node) {
	subMutex.Lock()
	defer subMutex.Unlock()
	clearAllSubscriptionsRec(node)
}

func clearAllSubscriptionsRec(node dom.Node) {
	if node == nil {
		return
	}
	if m, ok := subscriptions[node]; ok {
		for _, sub := range m {
			sub.Cancel()
		}
		delete(subscriptions, node)
	}
	for child := node.FirstChild(); child != nil; child = child.NextSibling() {
		clearAllSubscriptionsRec(child)
	}
}

type eface struct {
	_type unsafe.Pointer
	data  unsafe.Pointer
}

func funcEquals(f1, f2 any) bool {
	n1 := isNilFunc(f1)
	n2 := isNilFunc(f2)
	if n1 || n2 {
		return n1 == n2
	}

	// Two functions are only equal if both their code (entry point) and
	// closure context (captured variables data pointer) are identical.
	// Since reflect.ValueOf(f).Pointer() returns the entry point of the function,
	// and the eface data pointer points to the closure block containing captured
	// values, we must compare both to detect stale/updated closures.
	d1 := (*eface)(unsafe.Pointer(&f1)).data
	d2 := (*eface)(unsafe.Pointer(&f2)).data
	if d1 != d2 {
		return false
	}

	return reflect.ValueOf(f1).Pointer() == reflect.ValueOf(f2).Pointer()
}

func isNilFunc(f any) bool {
	if f == nil {
		return true
	}
	v := reflect.ValueOf(f)
	return v.Kind() == reflect.Func && v.IsNil()
}

func updateTypedListener[E event.Event](el element.Element, typ event.EventType, capture bool, oldFn, newFn func(E)) {
	if oldFn == nil && newFn == nil {
		return
	}
	if oldFn != nil && newFn != nil && funcEquals(oldFn, newFn) {
		return
	}
	key := subKey{typ: typ, capture: capture}
	clearSubscription(el, key)
	if newFn != nil {
		var opts []event.Option
		if capture {
			opts = []event.Option{event.Capture()}
		}
		sub := el.AddEventListener(typ, func(ev event.Event) {
			if typed, ok := ev.(E); ok {
				newFn(typed)
			}
		}, opts...)
		setSubscription(el, key, sub)
	}
}

func updatePressListener(el element.Element, oldFn, newFn func()) {
	if oldFn == nil && newFn == nil {
		return
	}
	if oldFn != nil && newFn != nil && funcEquals(oldFn, newFn) {
		return
	}
	key := subKey{typ: eventPressSubKey}
	clearSubscription(el, key)
	if newFn != nil {
		sub := el.AddEventListener(event.EventClick, func(ev event.Event) {
			if me, ok := ev.(*event.MouseEvent); ok {
				if me.Button == event.ButtonLeft || me.Button == event.ButtonNone {
					newFn()
				}
				return
			}
			newFn()
		})
		setSubscription(el, key, sub)
	}
}

func setDisabled(el element.Element, d bool) {
	if dis, ok := el.(dom.Disableable); ok {
		dis.SetDisabled(d)
	}
}

var emptyElementProps ElementProps

// updateElementBase syncs core style, identity and listeners on any element.
func updateElementBase(el element.Element, old, new *ElementProps) {
	if old == nil {
		old = &emptyElementProps
	}
	if old.ID != new.ID {
		el.SetID(new.ID)
	}
	if old.Class != new.Class {
		el.SetClass(new.Class)
	}
	if old.Hidden != new.Hidden {
		el.SetHidden(new.Hidden)
	}
	if old.Disabled != new.Disabled {
		setDisabled(el, new.Disabled)
	}
	if old.CursorNavigable != new.CursorNavigable {
		el.SetCursorNavigable(new.CursorNavigable)
	}
	el.SetStyle(new.Style)

	// Reconcile attributes
	if len(old.Attributes) > 0 || len(new.Attributes) > 0 {
		for k := range old.Attributes {
			if _, ok := new.Attributes[k]; !ok {
				el.RemoveAttribute(k)
			}
		}
		for k, v := range new.Attributes {
			if oldVal, ok := old.Attributes[k]; !ok || oldVal != v {
				el.SetAttribute(k, v)
			}
		}
	}

	// Listeners
	updateTypedListener(el, event.EventKeyDown, false, old.OnKeyDown, new.OnKeyDown)
	updateTypedListener(el, event.EventKeyDown, true, old.OnKeyDownCapture, new.OnKeyDownCapture)
	updateTypedListener(el, event.EventKeyUp, false, old.OnKeyUp, new.OnKeyUp)
	updateTypedListener(el, event.EventKeyUp, true, old.OnKeyUpCapture, new.OnKeyUpCapture)
	updateTypedListener(el, event.EventKeyPress, false, old.OnKeyPress, new.OnKeyPress)
	updateTypedListener(el, event.EventKeyPress, true, old.OnKeyPressCapture, new.OnKeyPressCapture)
	updateTypedListener(el, event.EventMouseDown, false, old.OnMouseDown, new.OnMouseDown)
	updateTypedListener(el, event.EventMouseDown, true, old.OnMouseDownCapture, new.OnMouseDownCapture)
	updateTypedListener(el, event.EventMouseUp, false, old.OnMouseUp, new.OnMouseUp)
	updateTypedListener(el, event.EventMouseUp, true, old.OnMouseUpCapture, new.OnMouseUpCapture)
	updateTypedListener(el, event.EventMouseMove, false, old.OnMouseMove, new.OnMouseMove)
	updateTypedListener(el, event.EventMouseMove, true, old.OnMouseMoveCapture, new.OnMouseMoveCapture)
	updateTypedListener(el, event.EventClick, false, old.OnClick, new.OnClick)
	updateTypedListener(el, event.EventClick, true, old.OnClickCapture, new.OnClickCapture)
	updateTypedListener(el, event.EventDrag, false, old.OnDrag, new.OnDrag)
	updateTypedListener(el, event.EventDrag, true, old.OnDragCapture, new.OnDragCapture)
	updateTypedListener(el, event.EventWheel, false, old.OnWheel, new.OnWheel)
	updateTypedListener(el, event.EventWheel, true, old.OnWheelCapture, new.OnWheelCapture)
	updateTypedListener(el, event.EventFocus, false, old.OnFocus, new.OnFocus)
	updateTypedListener(el, event.EventFocus, true, old.OnFocusCapture, new.OnFocusCapture)
	updateTypedListener(el, event.EventBlur, false, old.OnBlur, new.OnBlur)
	updateTypedListener(el, event.EventBlur, true, old.OnBlurCapture, new.OnBlurCapture)
	updateTypedListener(el, event.EventFocusIn, false, old.OnFocusIn, new.OnFocusIn)
	updateTypedListener(el, event.EventFocusIn, true, old.OnFocusInCapture, new.OnFocusInCapture)
	updateTypedListener(el, event.EventFocusOut, false, old.OnFocusOut, new.OnFocusOut)
	updateTypedListener(el, event.EventFocusOut, true, old.OnFocusOutCapture, new.OnFocusOutCapture)
	updateTypedListener(el, event.EventChange, false, old.OnChange, new.OnChange)
	updateTypedListener(el, event.EventChange, true, old.OnChangeCapture, new.OnChangeCapture)
	updateTypedListener(el, event.EventInput, false, old.OnInput, new.OnInput)
	updateTypedListener(el, event.EventInput, true, old.OnInputCapture, new.OnInputCapture)
	updateTypedListener(el, event.EventScroll, false, old.OnScroll, new.OnScroll)
	updateTypedListener(el, event.EventScroll, true, old.OnScrollCapture, new.OnScrollCapture)
	updateTypedListener(el, event.EventSelectionChange, false, old.OnSelectionChange, new.OnSelectionChange)
	updateTypedListener(el, event.EventSelectionChange, true, old.OnSelectionChangeCapture, new.OnSelectionChangeCapture)
	updateTypedListener(el, event.EventPaste, false, old.OnPaste, new.OnPaste)
	updateTypedListener(el, event.EventPaste, true, old.OnPasteCapture, new.OnPasteCapture)
	updateTypedListener(el, event.EventCopy, false, old.OnCopy, new.OnCopy)
	updateTypedListener(el, event.EventCopy, true, old.OnCopyCapture, new.OnCopyCapture)
	updateTypedListener(el, event.EventCut, false, old.OnCut, new.OnCut)
	updateTypedListener(el, event.EventCut, true, old.OnCutCapture, new.OnCutCapture)
	updateTypedListener(el, event.EventMouseEnter, false, old.OnMouseEnter, new.OnMouseEnter)
	updateTypedListener(el, event.EventMouseLeave, false, old.OnMouseLeave, new.OnMouseLeave)
	updateTypedListener(el, event.EventMouseOver, false, old.OnMouseOver, new.OnMouseOver)
	updateTypedListener(el, event.EventMouseOver, true, old.OnMouseOverCapture, new.OnMouseOverCapture)
	updateTypedListener(el, event.EventMouseOut, false, old.OnMouseOut, new.OnMouseOut)
	updateTypedListener(el, event.EventMouseOut, true, old.OnMouseOutCapture, new.OnMouseOutCapture)
}
