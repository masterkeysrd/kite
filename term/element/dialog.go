package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/term/style"
)

type DialogElement struct {
	elementBase[DialogElement]
	zIndex int
}

var _ Element = (*DialogElement)(nil)
var _ dom.Lifecycle = (*DialogElement)(nil)
var _ event.Scrollable = (*DialogElement)(nil)

var defaultDialogStyle = style.S().
	Width(style.Pct(100)).
	Height(style.Pct(100)).
	Display(style.DisplayFlex).
	JustifyContent(style.JustifyCenter).
	AlignItems(style.AlignCenter).
	AlignContent(style.AlignCenter)

func NewDialog(doc dom.Document, children ...any) *DialogElement {
	d := &DialogElement{zIndex: 1000}

	// Requirement: Applies styles: Width: 100%, Height: 100%, Display: Flex,
	// JustifyContent: Center, AlignItems: Center.
	d.initBase(doc.CreateElement("dialog", d), d, elementStyles{Default: &defaultDialogStyle})
	processChildren(d, children)

	return d
}

func Dialog(children ...any) *DialogElement {
	return NewDialog(orphanDocument, children...)
}

// ZIndex updates the dialog's overlay z-index.
func (d *DialogElement) ZIndex(zIndex int) *DialogElement {
	d.assertMutable()
	d.zIndex = zIndex
	if doc := d.OwnerDocument(); doc != nil && d.IsConnected() {
		doc.ShowOverlay(d, zIndex)
	}
	return d
}

// SetZIndex updates the dialog's overlay z-index.
func (d *DialogElement) SetZIndex(zIndex int) *DialogElement {
	return d.ZIndex(zIndex)
}

func (d *DialogElement) OnConnected() {
	if doc := d.OwnerDocument(); doc != nil {
		doc.ShowOverlay(d, d.zIndex)
		doc.PushScope(&dom.FocusScope{Root: d.self, Autofocus: d.self})
	}
	d.elementBase.OnConnected()
}

func (d *DialogElement) OnDisconnected() {
	d.elementBase.OnDisconnected()
	if doc := d.OwnerDocument(); doc != nil {
		doc.HideOverlay(d)
		doc.PopScope()
	}
}

func (d *DialogElement) IsFocusable() bool {
	return true
}

// OnWheel implements event.Scrollable to trap scroll/wheel events inside the dialog.
func (d *DialogElement) OnWheel(e *event.WheelEvent) {
	e.StopPropagation()
}
