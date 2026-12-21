package element

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/internal/dialog"
	"github.com/masterkeysrd/kite/term/style"
)

// DialogElement is the HTML dialog element. It is closed, and renders as
// display: none, until [DialogElement.Show] or [DialogElement.ShowModal]
// opens it. A modal dialog fills the screen as its own backdrop, centers its
// children, traps focus, makes the rest of the document inert and closes on
// Escape; set closedby to "any" to close on a click on the backdrop too.
// Listen for the cancel, close, beforetoggle and toggle events with OnEvent.
type DialogElement struct {
	elementBase[DialogElement]
	state *dialog.DialogController
}

var (
	_ Element          = (*DialogElement)(nil)
	_ dom.Dialog       = (*DialogElement)(nil)
	_ dom.Lifecycle    = (*DialogElement)(nil)
	_ dom.Focusable    = (*DialogElement)(nil)
	_ event.Scrollable = (*DialogElement)(nil)
)

var modalDialogStyle = style.S().
	Width(style.Pct(100)).
	Height(style.Pct(100)).
	Display(style.DisplayFlex).
	JustifyContent(style.JustifyCenter).
	AlignItems(style.AlignCenter).
	AlignContent(style.AlignCenter)

var defaultDialogStyle = style.S().Modal(modalDialogStyle)

// NewDialog creates a detached, closed dialog in doc with the given children.
func NewDialog(doc dom.Document, children ...any) *DialogElement {
	d := &DialogElement{}
	d.state = dialog.NewDialogController(d)
	d.initBase(newStorage(doc, "dialog", d), d, elementStyles{Default: &defaultDialogStyle})
	processChildren(d, children)
	d.OnEvent(event.EventClick, d.state.HandleClick)

	return d
}

// Dialog creates a detached, closed dialog with the given children.
func Dialog(children ...any) *DialogElement {
	return NewDialog(orphanDocument, children...)
}

// ZIndex sets the stacking order of the dialog while modal and returns the
// dialog.
func (d *DialogElement) ZIndex(zIndex int) *DialogElement {
	d.assertMutable()
	d.state.SetZIndex(zIndex)

	return d
}

// SetZIndex sets the stacking order of the dialog while modal.
func (d *DialogElement) SetZIndex(zIndex int) *DialogElement {
	return d.ZIndex(zIndex)
}

// Open reports whether the open attribute is present.
func (d *DialogElement) Open() bool { return d.state.Open() }

// ReturnValue returns the value the dialog last closed with.
func (d *DialogElement) ReturnValue() string { return d.state.ReturnValue() }

// SetReturnValue sets the value reported by ReturnValue.
func (d *DialogElement) SetReturnValue(value string) {
	d.assertMutable()
	d.state.SetReturnValue(value)
}

// ClosedBy reflects the closedby attribute.
func (d *DialogElement) ClosedBy() dom.DialogClosedBy { return d.state.ClosedBy() }

// SetClosedBy sets the closedby attribute.
func (d *DialogElement) SetClosedBy(mode dom.DialogClosedBy) {
	d.assertMutable()
	d.state.SetClosedBy(mode)
}

// SetPresented opens or closes the dialog to match a declarative renderer's
// open and modal props. A disconnected dialog opens once it connects.
func (d *DialogElement) SetPresented(open, modal bool) {
	d.assertMutable()
	d.state.SetPresented(open, modal)
}

// Show opens the dialog without making it modal.
func (d *DialogElement) Show() {
	d.assertMutable()
	d.state.Show()
}

// ShowModal opens the dialog as a modal in the top layer. It returns
// InvalidStateError for a disconnected dialog or one open non-modally.
func (d *DialogElement) ShowModal() error {
	d.assertMutable()

	return d.state.ShowModal()
}

// Close closes the dialog and fires toggle and close. A non-empty returnValue
// replaces [DialogElement.ReturnValue].
func (d *DialogElement) Close(returnValue string) {
	d.assertMutable()
	d.state.Close(returnValue)
}

// RequestClose fires a cancelable cancel event and closes the dialog with
// returnValue unless a listener prevents it.
func (d *DialogElement) RequestClose(returnValue string) {
	d.assertMutable()
	d.state.RequestClose(returnValue)
}

// OnConnected opens a dialog that [DialogElement.SetPresented] asked to open
// while it was disconnected. Otherwise a dialog stays closed when it joins the
// tree.
func (d *DialogElement) OnConnected() {
	d.elementBase.OnConnected()
	d.state.Connected()
}

// OnDisconnected takes an open dialog out of the top layer and releases its
// modal inertness, focus scope and close watcher.
func (d *DialogElement) OnDisconnected() {
	d.elementBase.OnDisconnected()
	d.state.Disconnected()
}

// IsFocusable returns true so the dialog can take focus when it opens.
func (d *DialogElement) IsFocusable() bool { return true }

// OnWheel implements event.Scrollable to trap scroll/wheel events inside the dialog.
func (d *DialogElement) OnWheel(e *event.WheelEvent) {
	e.StopPropagation()
}
