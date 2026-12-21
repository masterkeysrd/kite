package vdom

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/equal"
	"github.com/masterkeysrd/kite/internal/vdom"
	"github.com/masterkeysrd/kite/term/element"
)

func listen[E event.Event](el dom.Element, typ event.EventType, old, next func(E)) {
	if !equal.Func(old, next) {
		vdom.Listen(el, typ, vdom.Bubble, next)
	}
}

func capture[E event.Event](el dom.Element, typ event.EventType, old, next func(E)) {
	if !equal.Func(old, next) {
		vdom.Listen(el, typ, vdom.Capture, next)
	}
}

func updatePressListener(el element.Element, old, next func()) {
	if equal.Func(old, next) {
		return
	}
	var handler event.Listener
	if next != nil {
		handler = func(ev event.Event) {
			if me, ok := ev.(*event.MouseEvent); ok {
				if me.Button != event.ButtonLeft && me.Button != event.ButtonNone {
					return
				}
			}
			next()
		}
	}
	vdom.Bind(el, event.EventClick, vdom.Press, handler)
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
	if old.Inert != new.Inert {
		el.SetInert(new.Inert)
	}
	if old.Popover != new.Popover {
		el.SetPopover(new.Popover)
	}
	if old.Disabled != new.Disabled {
		if dis, ok := el.(dom.Disableable); ok {
			dis.SetDisabled(new.Disabled)
		}
	}
	if old.Aria != new.Aria {
		dom.WriteAria(el, new.Aria)
	}
	if old.Draggable != new.Draggable {
		el.SetDraggable(new.Draggable)
	}
	if old.CursorNavigable != new.CursorNavigable {
		el.SetCursorNavigable(new.CursorNavigable)
	}
	el.SetStyle(new.Style)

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
	updateListeners(el, old, new)
}

func updateListeners(el dom.Element, old, new *ElementProps) {
	listen(el, event.EventKeyDown, old.OnKeyDown, new.OnKeyDown)
	capture(el, event.EventKeyDown, old.OnKeyDownCapture, new.OnKeyDownCapture)
	listen(el, event.EventKeyUp, old.OnKeyUp, new.OnKeyUp)
	capture(el, event.EventKeyUp, old.OnKeyUpCapture, new.OnKeyUpCapture)
	listen(el, event.EventMouseDown, old.OnMouseDown, new.OnMouseDown)
	capture(el, event.EventMouseDown, old.OnMouseDownCapture, new.OnMouseDownCapture)
	listen(el, event.EventMouseUp, old.OnMouseUp, new.OnMouseUp)
	capture(el, event.EventMouseUp, old.OnMouseUpCapture, new.OnMouseUpCapture)
	listen(el, event.EventMouseMove, old.OnMouseMove, new.OnMouseMove)
	capture(el, event.EventMouseMove, old.OnMouseMoveCapture, new.OnMouseMoveCapture)
	listen(el, event.EventClick, old.OnClick, new.OnClick)
	capture(el, event.EventClick, old.OnClickCapture, new.OnClickCapture)
	listen(el, event.EventDrag, old.OnDrag, new.OnDrag)
	capture(el, event.EventDrag, old.OnDragCapture, new.OnDragCapture)
	listen(el, event.EventWheel, old.OnWheel, new.OnWheel)
	capture(el, event.EventWheel, old.OnWheelCapture, new.OnWheelCapture)
	listen(el, event.EventFocus, old.OnFocus, new.OnFocus)
	capture(el, event.EventFocus, old.OnFocusCapture, new.OnFocusCapture)
	listen(el, event.EventBlur, old.OnBlur, new.OnBlur)
	capture(el, event.EventBlur, old.OnBlurCapture, new.OnBlurCapture)
	listen(el, event.EventFocusIn, old.OnFocusIn, new.OnFocusIn)
	capture(el, event.EventFocusIn, old.OnFocusInCapture, new.OnFocusInCapture)
	listen(el, event.EventFocusOut, old.OnFocusOut, new.OnFocusOut)
	capture(el, event.EventFocusOut, old.OnFocusOutCapture, new.OnFocusOutCapture)
	listen(el, event.EventChange, old.OnChange, new.OnChange)
	capture(el, event.EventChange, old.OnChangeCapture, new.OnChangeCapture)
	listen(el, event.EventBeforeInput, old.OnBeforeInput, new.OnBeforeInput)
	capture(el, event.EventBeforeInput, old.OnBeforeInputCapture, new.OnBeforeInputCapture)
	listen(el, event.EventInput, old.OnInput, new.OnInput)
	capture(el, event.EventInput, old.OnInputCapture, new.OnInputCapture)
	listen(el, event.EventScroll, old.OnScroll, new.OnScroll)
	listen(el, event.EventBeforeToggle, old.OnBeforeToggle, new.OnBeforeToggle)
	listen(el, event.EventToggle, old.OnToggle, new.OnToggle)
	listen(el, event.EventInvalid, old.OnInvalid, new.OnInvalid)
	capture(el, event.EventScroll, old.OnScrollCapture, new.OnScrollCapture)
	listen(el, event.EventSelectionChange, old.OnSelectionChange, new.OnSelectionChange)
	capture(el, event.EventSelectionChange,
		old.OnSelectionChangeCapture, new.OnSelectionChangeCapture)
	listen(el, event.EventPaste, old.OnPaste, new.OnPaste)
	capture(el, event.EventPaste, old.OnPasteCapture, new.OnPasteCapture)
	listen(el, event.EventCopy, old.OnCopy, new.OnCopy)
	capture(el, event.EventCopy, old.OnCopyCapture, new.OnCopyCapture)
	listen(el, event.EventCut, old.OnCut, new.OnCut)
	capture(el, event.EventCut, old.OnCutCapture, new.OnCutCapture)
	listen(el, event.EventMouseEnter, old.OnMouseEnter, new.OnMouseEnter)
	listen(el, event.EventMouseLeave, old.OnMouseLeave, new.OnMouseLeave)
	listen(el, event.EventMouseOver, old.OnMouseOver, new.OnMouseOver)
	capture(el, event.EventMouseOver, old.OnMouseOverCapture, new.OnMouseOverCapture)
	listen(el, event.EventMouseOut, old.OnMouseOut, new.OnMouseOut)
	capture(el, event.EventMouseOut, old.OnMouseOutCapture, new.OnMouseOutCapture)
	updatePointerListeners(el, old, new)
	updateDragListeners(el, old, new)
}

// updatePointerListeners rebinds changed pointer event props.
func updatePointerListeners(el dom.Element, old, new *ElementProps) {
	listen(el, event.EventPointerDown, old.OnPointerDown, new.OnPointerDown)
	capture(el, event.EventPointerDown, old.OnPointerDownCapture, new.OnPointerDownCapture)
	listen(el, event.EventPointerMove, old.OnPointerMove, new.OnPointerMove)
	capture(el, event.EventPointerMove, old.OnPointerMoveCapture, new.OnPointerMoveCapture)
	listen(el, event.EventPointerUp, old.OnPointerUp, new.OnPointerUp)
	capture(el, event.EventPointerUp, old.OnPointerUpCapture, new.OnPointerUpCapture)
	listen(el, event.EventPointerCancel, old.OnPointerCancel, new.OnPointerCancel)
	capture(el, event.EventPointerCancel,
		old.OnPointerCancelCapture, new.OnPointerCancelCapture)
	listen(el, event.EventPointerEnter, old.OnPointerEnter, new.OnPointerEnter)
	listen(el, event.EventPointerLeave, old.OnPointerLeave, new.OnPointerLeave)
	listen(el, event.EventPointerOver, old.OnPointerOver, new.OnPointerOver)
	capture(el, event.EventPointerOver, old.OnPointerOverCapture, new.OnPointerOverCapture)
	listen(el, event.EventPointerOut, old.OnPointerOut, new.OnPointerOut)
	capture(el, event.EventPointerOut, old.OnPointerOutCapture, new.OnPointerOutCapture)
	listen(el, event.EventGotPointerCapture,
		old.OnGotPointerCapture, new.OnGotPointerCapture)
	capture(el, event.EventGotPointerCapture,
		old.OnGotPointerCaptureCapture, new.OnGotPointerCaptureCapture)
	listen(el, event.EventLostPointerCapture,
		old.OnLostPointerCapture, new.OnLostPointerCapture)
	capture(el, event.EventLostPointerCapture,
		old.OnLostPointerCaptureCapture, new.OnLostPointerCaptureCapture)
}

// updateDragListeners rebinds changed drag-and-drop event props.
func updateDragListeners(el dom.Element, old, new *ElementProps) {
	listen(el, event.EventDragStart, old.OnDragStart, new.OnDragStart)
	capture(el, event.EventDragStart, old.OnDragStartCapture, new.OnDragStartCapture)
	listen(el, event.EventDragEnter, old.OnDragEnter, new.OnDragEnter)
	capture(el, event.EventDragEnter, old.OnDragEnterCapture, new.OnDragEnterCapture)
	listen(el, event.EventDragOver, old.OnDragOver, new.OnDragOver)
	capture(el, event.EventDragOver, old.OnDragOverCapture, new.OnDragOverCapture)
	listen(el, event.EventDragLeave, old.OnDragLeave, new.OnDragLeave)
	capture(el, event.EventDragLeave, old.OnDragLeaveCapture, new.OnDragLeaveCapture)
	listen(el, event.EventDrop, old.OnDrop, new.OnDrop)
	capture(el, event.EventDrop, old.OnDropCapture, new.OnDropCapture)
	listen(el, event.EventDragEnd, old.OnDragEnd, new.OnDragEnd)
	capture(el, event.EventDragEnd, old.OnDragEndCapture, new.OnDragEndCapture)
}
