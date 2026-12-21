// Package dialog implements the HTML dialog algorithms both ports share.
package dialog

import (
	"fmt"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

const (
	dialogOpenAttribute     = "open"
	dialogClosedByAttribute = "closedby"
)

// DefaultDialogZIndex is the top-layer stacking order of a modal dialog.
const DefaultDialogZIndex = internaldom.DefaultTopLayerZIndex

// DialogController implements the WHATWG HTML dialog algorithms for one
// dialog element, so both ports share them. It is used on the document loop
// only.
type DialogController struct {
	dialog      dom.Dialog
	zIndex      int
	returnValue string
	modal       bool
	watcher     dom.CloseWatcher
	scope       *dom.FocusScope
	toggle      *dialogToggle
	pending     openRequest
}

// openRequest is what a disconnected dialog opens as once it connects.
type openRequest uint8

const (
	openNone openRequest = iota
	openShow
	openShowModal
)

// dialogToggle is a queued toggle event. Opening and closing again before it
// runs replaces the task and keeps its oldState.
type dialogToggle struct {
	oldState event.ToggleState
	newState event.ToggleState
	cancel   func()
}

// NewDialogController creates the controller of dialog.
func NewDialogController(dialog dom.Dialog) *DialogController {
	return &DialogController{dialog: dialog, zIndex: DefaultDialogZIndex}
}

// IsModal reports whether the dialog is open in the top layer as a modal.
func (c *DialogController) IsModal() bool { return c.modal }

// ZIndex returns the top-layer stacking order of the dialog when modal.
func (c *DialogController) ZIndex() int { return c.zIndex }

// SetZIndex sets the stacking order and applies it to a modal dialog.
func (c *DialogController) SetZIndex(zIndex int) {
	c.zIndex = zIndex

	if c.modal {
		internaldom.AddTopLayer(c.dialog.OwnerDocument(), c.dialog, zIndex)
	}
}

// ReturnValue returns the value the dialog last closed with.
func (c *DialogController) ReturnValue() string { return c.returnValue }

// SetReturnValue sets the value reported by ReturnValue.
func (c *DialogController) SetReturnValue(value string) { c.returnValue = value }

// Open reports whether the open attribute is present.
func (c *DialogController) Open() bool {
	return c.dialog.HasAttribute(dialogOpenAttribute)
}

// ClosedBy parses the closedby attribute.
func (c *DialogController) ClosedBy() dom.DialogClosedBy {
	value, _ := c.dialog.Attribute(dialogClosedByAttribute)

	switch value {
	case "any":
		return dom.DialogClosedByAny
	case "closerequest":
		return dom.DialogClosedByCloseRequest
	case "none":
		return dom.DialogClosedByNone
	default:
		return dom.DialogClosedByAuto
	}
}

// SetClosedBy writes the closedby attribute, or removes it for auto.
func (c *DialogController) SetClosedBy(mode dom.DialogClosedBy) {
	if mode == dom.DialogClosedByAuto {
		c.dialog.RemoveAttribute(dialogClosedByAttribute)

		return
	}

	c.dialog.SetAttribute(dialogClosedByAttribute, mode.String())
}

// effectiveClosedBy resolves auto against the dialog's modality.
func (c *DialogController) effectiveClosedBy() dom.DialogClosedBy {
	mode := c.ClosedBy()
	if mode != dom.DialogClosedByAuto {
		return mode
	}

	if c.modal {
		return dom.DialogClosedByCloseRequest
	}

	return dom.DialogClosedByNone
}

// SetPresented makes the dialog open or closed to match a declarative
// description. A disconnected dialog opens as soon as it connects, because
// showModal needs a connected dialog. An open dialog whose modality differs
// closes and opens again.
func (c *DialogController) SetPresented(open, modal bool) {
	if !open {
		c.pending = openNone
		c.Close("")

		return
	}

	if !c.dialog.IsConnected() {
		c.pending = openShow
		if modal {
			c.pending = openShowModal
		}

		return
	}

	if c.Open() && c.modal == modal {
		return
	}

	c.Close("")
	c.present(modal)
}

// Connected opens a dialog that asked to open while disconnected.
func (c *DialogController) Connected() {
	request := c.pending
	c.pending = openNone

	switch request {
	case openShow:
		c.present(false)
	case openShowModal:
		c.present(true)
	}
}

// present opens the dialog in the requested mode.
func (c *DialogController) present(modal bool) {
	if modal {
		_ = c.ShowModal()

		return
	}

	c.Show()
}

// Show opens the dialog non-modally.
func (c *DialogController) Show() {
	if c.Open() {
		return
	}

	if !c.fireBeforeToggle(event.ToggleStateOpen, true) {
		return
	}

	if c.Open() {
		return
	}

	c.dialog.SetAttribute(dialogOpenAttribute, "")
	c.markStyleDirty()
	c.queueToggle(event.ToggleStateClosed, event.ToggleStateOpen)
}

// ShowModal opens the dialog in the top layer and makes the rest of the
// document inert.
func (c *DialogController) ShowModal() error {
	if c.Open() && c.modal {
		return nil
	}

	if c.Open() {
		return fmt.Errorf("showModal: dialog is already open: %w", dom.InvalidStateError)
	}

	if !c.dialog.IsConnected() {
		return fmt.Errorf("showModal: dialog is disconnected: %w", dom.InvalidStateError)
	}

	if internaldom.IsPopoverOpen(c.dialog) {
		return fmt.Errorf("showModal: dialog is a showing popover: %w", dom.InvalidStateError)
	}

	if !c.fireBeforeToggle(event.ToggleStateOpen, true) {
		return nil
	}

	if c.Open() || !c.dialog.IsConnected() {
		return fmt.Errorf("showModal: dialog changed state: %w", dom.InvalidStateError)
	}

	c.enterModal()
	c.queueToggle(event.ToggleStateClosed, event.ToggleStateOpen)

	return nil
}

// enterModal opens the dialog and puts it in the top layer.
func (c *DialogController) enterModal() {
	doc := c.dialog.OwnerDocument()

	c.dialog.SetAttribute(dialogOpenAttribute, "")
	c.modal = true

	internaldom.AddTopLayer(doc, c.dialog, c.zIndex)

	c.scope = &dom.FocusScope{Root: c.dialog, Autofocus: c.dialog}
	doc.PushScope(c.scope)
	internaldom.PushModal(doc, c.dialog)

	if c.ClosedBy() != dom.DialogClosedByNone {
		c.watcher = c.newCloseWatcher(doc)
	}

	c.markStyleDirty()
}

// newCloseWatcher lets the host's close request reach the dialog.
func (c *DialogController) newCloseWatcher(doc dom.Document) dom.CloseWatcher {
	host := doc.Host()
	if host == nil {
		return nil
	}

	watcher := host.NewCloseWatcher(dom.CloseWatcherOptions{})
	watcher.AddEventListener(event.EventCancel, func(e dom.Event) {
		if !c.fireCancel() {
			e.PreventDefault()
		}
	})
	watcher.AddEventListener(event.EventClose, func(dom.Event) {
		c.Close("")
	})

	return watcher
}

// RequestClose fires a cancelable cancel event and closes unless prevented.
func (c *DialogController) RequestClose(returnValue string) {
	if !c.Open() {
		return
	}

	if c.fireCancel() {
		c.Close(returnValue)
	}
}

// Close closes the dialog and fires its events.
func (c *DialogController) Close(returnValue string) {
	if !c.Open() {
		return
	}

	c.fireBeforeToggle(event.ToggleStateClosed, false)

	if !c.Open() {
		return
	}

	c.leave()
	c.dialog.RemoveAttribute(dialogOpenAttribute)

	if returnValue != "" {
		c.returnValue = returnValue
	}

	c.markStyleDirty()
	c.queueToggle(event.ToggleStateOpen, event.ToggleStateClosed)
	internaldom.Fire(c.dialog, event.New(event.EventClose, event.Init{}))
}

// leave removes the dialog from the top layer, the modal stack and the
// focus scope stack, and destroys its close watcher, without events.
func (c *DialogController) leave() {
	if c.watcher != nil {
		c.watcher.Destroy()
		c.watcher = nil
	}

	if !c.modal {
		return
	}

	c.modal = false

	doc := c.dialog.OwnerDocument()
	internaldom.RemoveTopLayer(doc, c.dialog)
	internaldom.PopModal(doc, c.dialog)

	if c.scope != nil {
		doc.PopScope()
		c.scope = nil
	}
}

// Disconnected cleans up when the dialog leaves the tree. It fires no events
// and keeps the open attribute, as the HTML removing steps specify.
func (c *DialogController) Disconnected() {
	c.leave()

	if c.toggle != nil {
		c.toggle.cancel()
		c.toggle = nil
	}
}

// HandleClick closes a modal dialog whose backdrop was clicked when
// closedby allows it.
func (c *DialogController) HandleClick(e event.Event) {
	if !c.modal || e.Target() != dom.EventTarget(c.dialog) {
		return
	}

	if c.effectiveClosedBy() == dom.DialogClosedByAny {
		c.RequestClose("")
	}
}

// fireCancel fires cancel at the dialog and reports whether it may close.
func (c *DialogController) fireCancel() bool {
	return internaldom.Fire(c.dialog, event.New(event.EventCancel, event.Init{Cancelable: true}))
}

// fireBeforeToggle fires beforetoggle and reports whether the change may
// proceed. Only an opening change is cancelable.
func (c *DialogController) fireBeforeToggle(newState event.ToggleState, cancelable bool) bool {
	oldState := event.ToggleStateClosed
	if newState == event.ToggleStateClosed {
		oldState = event.ToggleStateOpen
	}

	ev := event.NewToggleEvent(event.EventBeforeToggle, event.ToggleEventInit{
		Init:     event.Init{Cancelable: cancelable},
		OldState: oldState,
		NewState: newState,
	})
	internaldom.Fire(c.dialog, ev)

	return !ev.DefaultPrevented()
}

// queueToggle fires toggle on the host's next frame, folding it into a task
// that has not run yet so the event reports the earliest oldState. A
// document without a host fires it at once.
func (c *DialogController) queueToggle(oldState, newState event.ToggleState) {
	if prior := c.toggle; prior != nil {
		oldState = prior.oldState
		prior.cancel()
	}

	task := &dialogToggle{oldState: oldState, newState: newState}
	c.toggle = task

	fire := func() {
		if c.toggle != task {
			return
		}

		c.toggle = nil
		internaldom.Fire(c.dialog, event.NewToggleEvent(event.EventToggle, event.ToggleEventInit{
			OldState: task.oldState,
			NewState: task.newState,
		}))
	}

	host := c.dialog.OwnerDocument().Host()
	if host == nil {
		task.cancel = func() {}
		fire()

		return
	}

	task.cancel = host.RequestAnimationFrame(func(_ time.Time) { fire() })
}

// markStyleDirty queues a style pass for the dialog.
func (c *DialogController) markStyleDirty() {
	if de := internaldom.AsDirtyElement(c.dialog); de != nil {
		de.MarkStyleDirty()
	}
}
