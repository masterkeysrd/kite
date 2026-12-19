package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/style"
)

// DialogElement is a modal layer that fills the window, centers its child, and
// keeps keyboard focus inside itself until it is removed. Pressing Escape, or
// clicking the dimmed area around the content, calls the cancel callback; the
// dialog never closes itself, so the owner decides by removing it.
type DialogElement struct {
	elementBase[DialogElement]
	zIndex   int
	onCancel func()
}

var (
	_ Element          = (*DialogElement)(nil)
	_ dom.Lifecycle    = (*DialogElement)(nil)
	_ dom.Focusable    = (*DialogElement)(nil)
	_ event.Scrollable = (*DialogElement)(nil)
)

var defaultDialogStyle = style.S().
	Width(style.Pct(100)).
	Height(style.Pct(100)).
	Display(style.DisplayFlex).
	JustifyContent(style.JustifyCenter).
	AlignItems(style.AlignCenter).
	AlignContent(style.AlignCenter).
	Background(style.RGBA(11, 15, 25, 145))

// NewDialog creates a detached dialog in doc with the given children.
func NewDialog(doc dom.Document, children ...any) *DialogElement {
	d := &DialogElement{zIndex: 1000}
	d.initBase(doc.CreateElement("dialog", d), d, elementStyles{Default: &defaultDialogStyle})
	d.SetRole("dialog")
	processChildren(d, children)
	d.OnEvent(event.EventKeyDown, d.handleKeyDown)
	d.OnEvent(event.EventClick, d.handleClick)
	return d
}

// Dialog creates a detached dialog with the given children.
func Dialog(children ...any) *DialogElement {
	return NewDialog(orphanDocument, children...)
}

// ZIndex sets the dialog's stacking order among overlays and returns the dialog.
func (d *DialogElement) ZIndex(zIndex int) *DialogElement {
	d.assertMutable()
	d.zIndex = zIndex
	if doc := d.OwnerDocument(); doc != nil && d.IsConnected() {
		doc.ShowOverlay(d, zIndex)
	}
	return d
}

// SetZIndex sets the dialog's stacking order among overlays.
func (d *DialogElement) SetZIndex(zIndex int) { d.ZIndex(zIndex) }

// OnCancel registers a callback for Escape and for clicks on the dimmed area,
// and returns the dialog.
func (d *DialogElement) OnCancel(fn func()) *DialogElement {
	d.onCancel = fn
	return d
}

func (d *DialogElement) handleKeyDown(e event.Event) {
	ke, ok := e.(*event.KeyEvent)
	if ok && !ke.IsComposing && ke.MatchString("escape") && d.onCancel != nil {
		d.onCancel()
		e.PreventDefault()
		e.StopPropagation()
	}
}

func (d *DialogElement) handleClick(e event.Event) {
	if d.onCancel == nil {
		return
	}
	if target, ok := e.OriginalTarget().(dom.Node); ok && target.EventTarget() == d {
		d.onCancel()
	}
}

// OnConnected shows the dialog as an overlay and traps focus inside it.
func (d *DialogElement) OnConnected() {
	if doc := d.OwnerDocument(); doc != nil {
		doc.ShowOverlay(d, d.zIndex)
		doc.PushScope(&dom.FocusScope{Root: d, Autofocus: d})
	}
}

// OnDisconnected hides the overlay and gives focus back to where it was.
func (d *DialogElement) OnDisconnected() {
	if doc := d.OwnerDocument(); doc != nil {
		doc.HideOverlay(d)
		doc.PopScope()
	}
}

// IsFocusable returns true so the dialog can take focus when it opens.
func (d *DialogElement) IsFocusable() bool { return true }

// OnWheel keeps wheel events inside the dialog instead of scrolling the page behind it.
func (d *DialogElement) OnWheel(e *event.WheelEvent) { e.StopPropagation() }
