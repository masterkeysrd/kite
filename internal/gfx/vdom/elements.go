package vdom

import (
	"image"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/element"
)

func apply(el element.Element, p ElementProps) {
	el.SetID(p.ID)
	el.SetClass(p.Class)
	el.SetStyle(p.Style)
	el.SetHidden(p.Hidden)
	el.SetInert(p.Inert)
	el.SetRole(p.Role)
	el.SetAccessibleLabel(p.AccessibleLabel)
	dom.WriteAria(el, p.Aria)
	if d, ok := el.(dom.Disableable); ok {
		d.SetDisabled(p.Disabled)
	}
	listen(el, event.EventClick, p.OnClick)
	listen(el, event.EventKeyDown, p.OnKeyDown)
	listen(el, event.EventMouseDown, p.OnMouseDown)
	listen(el, event.EventMouseUp, p.OnMouseUp)
	listen(el, event.EventWheel, p.OnWheel)
	listen(el, event.EventFocus, p.OnFocus)
	listen(el, event.EventBlur, p.OnBlur)
	listen(el, event.EventBeforeInput, p.OnBeforeInput)
	listen(el, event.EventInput, p.OnInput)
	listen(el, event.EventScroll, p.OnScroll)
	if el.Draggable() != p.Draggable {
		el.SetDraggable(p.Draggable)
	}
	applyPointerListeners(el, p)
	applyDragListeners(el, p)
}

// applyPointerListeners binds the pointer event props.
func applyPointerListeners(el element.Element, p ElementProps) {
	listen(el, event.EventPointerDown, p.OnPointerDown)
	listen(el, event.EventPointerMove, p.OnPointerMove)
	listen(el, event.EventPointerUp, p.OnPointerUp)
	listen(el, event.EventPointerCancel, p.OnPointerCancel)
	listen(el, event.EventPointerEnter, p.OnPointerEnter)
	listen(el, event.EventPointerLeave, p.OnPointerLeave)
	listen(el, event.EventPointerOver, p.OnPointerOver)
	listen(el, event.EventPointerOut, p.OnPointerOut)
	listen(el, event.EventGotPointerCapture, p.OnGotPointerCapture)
	listen(el, event.EventLostPointerCapture, p.OnLostPointerCapture)
}

// applyDragListeners binds the drag-and-drop event props.
func applyDragListeners(el element.Element, p ElementProps) {
	listen(el, event.EventDragStart, p.OnDragStart)
	listen(el, event.EventDrag, p.OnDrag)
	listen(el, event.EventDragEnter, p.OnDragEnter)
	listen(el, event.EventDragOver, p.OnDragOver)
	listen(el, event.EventDragLeave, p.OnDragLeave)
	listen(el, event.EventDrop, p.OnDrop)
	listen(el, event.EventDragEnd, p.OnDragEnd)
}

type BoxProps ElementProps

func NewBox(doc dom.Document, p *BoxProps) dom.Node {
	return element.NewBox(doc)
}

func ApplyBox(n dom.Node, old, p *BoxProps) {
	el := n.(*element.BoxElement)
	apply(el, ElementProps(*p))
}

type TextProps ElementProps

func NewText(doc dom.Document, p *TextProps) dom.Node {
	return element.NewText(doc)
}

func ApplyText(n dom.Node, old, p *TextProps) {
	el := n.(*element.TextElement)
	apply(el, ElementProps(*p))
}

func NewButton(doc dom.Document, p *ButtonProps) dom.Node {
	return element.NewButton(doc)
}

func ApplyButton(n dom.Node, old, p *ButtonProps) {
	el := n.(*element.ButtonElement)
	apply(el, p.elementProps())
	listenPress(el, p.OnPress)
}

func NewTextInput(doc dom.Document, p *TextInputProps) dom.Node {
	return element.NewTextInput(doc, p.Value)
}

func ApplyTextInput(n dom.Node, old, p *TextInputProps) {
	el := n.(*element.TextInputElement)
	apply(el, p.elementProps())
	if old != nil && p.Value != old.Value && el.Value() != p.Value {
		el.SetValue(p.Value)
	}
	if old == nil || old.Placeholder != p.Placeholder {
		el.Placeholder(p.Placeholder)
	}
	if old == nil || old.Password != p.Password {
		el.Password(p.Password)
	}
	el.WithName(p.Name).OnChange(p.OnChange)
}

func NewOverlay(doc dom.Document, p *OverlayProps) dom.Node {
	return element.NewOverlay(doc)
}

func ApplyOverlay(n dom.Node, old, p *OverlayProps) {
	el := n.(*element.OverlayElement)
	apply(el, p.elementProps())
	el.SetConfig(p.Config)
}

func NewImage(doc dom.Document, p *ImageProps) dom.Node {
	return element.NewImage(doc, p.Source)
}

func ApplyImage(n dom.Node, old, p *ImageProps) {
	el := n.(*element.ImageElement)
	apply(el, p.elementProps())
	if old != nil && !sameImage(old.Source, p.Source) {
		el.SetImage(p.Source)
	}
}

func sameImage(a, b image.Image) bool {
	switch a := a.(type) {
	case nil:
		return b == nil
	case *image.RGBA:
		other, ok := b.(*image.RGBA)
		return ok && a == other
	case *image.NRGBA:
		other, ok := b.(*image.NRGBA)
		return ok && a == other
	case *image.RGBA64:
		other, ok := b.(*image.RGBA64)
		return ok && a == other
	case *image.NRGBA64:
		other, ok := b.(*image.NRGBA64)
		return ok && a == other
	case *image.Gray:
		other, ok := b.(*image.Gray)
		return ok && a == other
	case *image.Gray16:
		other, ok := b.(*image.Gray16)
		return ok && a == other
	case *image.Alpha:
		other, ok := b.(*image.Alpha)
		return ok && a == other
	case *image.Alpha16:
		other, ok := b.(*image.Alpha16)
		return ok && a == other
	case *image.CMYK:
		other, ok := b.(*image.CMYK)
		return ok && a == other
	case *image.Paletted:
		other, ok := b.(*image.Paletted)
		return ok && a == other
	case *image.YCbCr:
		other, ok := b.(*image.YCbCr)
		return ok && a == other
	case *image.NYCbCrA:
		other, ok := b.(*image.NYCbCrA)
		return ok && a == other
	case *image.Uniform:
		other, ok := b.(*image.Uniform)
		return ok && a == other
	default:
		return false
	}
}
