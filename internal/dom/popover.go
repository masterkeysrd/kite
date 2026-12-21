package dom

import (
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
)

// popoverAttribute is the attribute reflected by Element.Popover.
const popoverAttribute = "popover"

// autoPopoverKeyword is the attribute value of an auto popover.
const autoPopoverKeyword = "auto"

// Popovers shows and hides popovers on the owning loop. The host's popover
// manager implements it behind the Element methods of the same names.
type Popovers interface {
	// ShowPopover opens el, a connected popover, in the top layer.
	ShowPopover(el dom.Element, opts dom.PopoverOptions) error
	// HidePopover closes el when it is showing.
	HidePopover(el dom.Element) error
	// TogglePopover flips or forces el and reports whether it is showing.
	TogglePopover(el dom.Element, opts dom.TogglePopoverOptions) (bool, error)
	// IsPopoverOpen reports whether el is a showing popover.
	IsPopoverOpen(el dom.Element) bool
	// PopoverSource returns the invoker el was shown with, or nil.
	PopoverSource(el dom.Element) dom.Element
	// PopoverLeaving closes every popover inside a connected subtree about
	// to be removed, before unlinking.
	PopoverLeaving(subtree dom.Node)
}

// IsPopoverOpen reports whether el is a popover that is currently showing.
func IsPopoverOpen(el dom.Element) bool {
	if el == nil {
		return false
	}

	r := runtimeFor(el.OwnerDocument())
	if r == nil {
		return false
	}

	return r.IsPopoverOpen(el)
}

// PopoverSource returns the invoker the showing popover el was opened with,
// or nil when el is hidden or had none.
func PopoverSource(el dom.Element) dom.Element {
	if el == nil {
		return nil
	}

	r := runtimeFor(el.OwnerDocument())
	if r == nil {
		return nil
	}

	return r.PopoverSource(el)
}

// IsClosedPopover reports whether n is a popover that is not showing, which
// renders as display: none while staying connected.
func IsClosedPopover(n dom.Node) bool {
	el, ok := n.(dom.Element)
	if !ok || IsUANode(n) {
		return false
	}

	return el.Popover() != dom.PopoverNone && !IsPopoverOpen(el)
}

// popoverElement returns the public element behind n when it is a showing
// popover, or nil.
func popoverElement(n dom.Node) dom.Element {
	el, ok := Outer(n).(dom.Element)
	if !ok || !IsPopoverOpen(el) {
		return nil
	}

	return el
}

// IsPopoverNodeOpen reports whether n, or the element hosting it, is a
// showing popover.
func IsPopoverNodeOpen(n dom.Node) bool {
	return popoverElement(n) != nil
}

// Popover reports the mode the popover attribute selects.
func (e *Element) Popover() dom.PopoverMode {
	e.assertInTask()

	value, present := e.Attribute(popoverAttribute)

	return parsePopoverMode(value, present)
}

// SetPopover writes the popover attribute, or removes it for PopoverNone.
func (e *Element) SetPopover(mode dom.PopoverMode) {
	e.assertMutable()

	switch mode {
	case dom.PopoverAuto:
		e.SetAttribute(popoverAttribute, autoPopoverKeyword)
	case dom.PopoverManual:
		e.SetAttribute(popoverAttribute, dom.PopoverManual.String())
	default:
		e.RemoveAttribute(popoverAttribute)
	}
}

// ShowPopover opens the popover through the document's host.
func (e *Element) ShowPopover(opts dom.PopoverOptions) error {
	e.assertMutable()

	if e.Popover() == dom.PopoverNone {
		return fmt.Errorf("showPopover: element is not a popover: %w", dom.NotSupportedError)
	}

	r, err := e.popoverRuntime("showPopover")
	if err != nil {
		return err
	}

	return r.ShowPopover(e.visible().(dom.Element), opts)
}

// HidePopover closes the popover through the document's host.
func (e *Element) HidePopover() error {
	e.assertMutable()

	if e.Popover() == dom.PopoverNone {
		return fmt.Errorf("hidePopover: element is not a popover: %w", dom.NotSupportedError)
	}

	r := runtimeFor(e.ownerDocument)
	if r == nil {
		return nil
	}

	return r.HidePopover(e.visible().(dom.Element))
}

// TogglePopover flips or forces the popover through the document's host.
func (e *Element) TogglePopover(opts dom.TogglePopoverOptions) (bool, error) {
	e.assertMutable()

	if e.Popover() == dom.PopoverNone {
		return false, fmt.Errorf(
			"togglePopover: element is not a popover: %w",
			dom.NotSupportedError,
		)
	}

	if opts.Force == dom.ToggleForceClose && runtimeFor(e.ownerDocument) == nil {
		return false, nil
	}

	r, err := e.popoverRuntime("togglePopover")
	if err != nil {
		return false, err
	}

	return r.TogglePopover(e.visible().(dom.Element), opts)
}

// popoverRuntime returns the host runtime once the element may open.
func (e *Element) popoverRuntime(op string) (Runtime, error) {
	if !e.IsConnected() {
		return nil, fmt.Errorf("%s: element is disconnected: %w", op, dom.InvalidStateError)
	}

	r := runtimeFor(e.ownerDocument)
	if r == nil {
		return nil, fmt.Errorf("%s: document has no host: %w", op, dom.InvalidStateError)
	}

	return r, nil
}

// popoverAttributeChanging hides a showing popover whose mode the pending
// attribute write would change.
func (e *Element) popoverAttributeChanging(value string, present bool) {
	if !e.connected {
		return
	}

	current := e.Popover()
	if current == dom.PopoverNone || parsePopoverMode(value, present) == current {
		return
	}

	if r := runtimeFor(e.ownerDocument); r != nil {
		_ = r.HidePopover(e.visible().(dom.Element))
	}
}

// parsePopoverMode maps an attribute to its popover state: a missing
// attribute is none, "" and "auto" are auto, anything else is manual.
func parsePopoverMode(value string, present bool) dom.PopoverMode {
	switch {
	case !present:
		return dom.PopoverNone
	case value == "" || strings.EqualFold(value, autoPopoverKeyword):
		return dom.PopoverAuto
	default:
		return dom.PopoverManual
	}
}
