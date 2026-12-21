package dom

import (
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
)

// IsClosedDialog reports whether n is a dialog that is not open, which
// renders as display: none while staying connected.
func IsClosedDialog(n dom.Node) bool {
	if n == nil || IsUANode(n) {
		return false
	}

	dialog, ok := n.(dom.Dialog)

	return ok && !dialog.Open()
}

// IsOpenDialog reports whether n is an open dialog.
func IsOpenDialog(n dom.Node) bool {
	if n == nil || IsUANode(n) {
		return false
	}

	dialog, ok := n.(dom.Dialog)

	return ok && dialog.Open()
}

// IsModalDialog reports whether n is an open dialog on its document's modal
// stack.
func IsModalDialog(n dom.Node) bool {
	if !IsOpenDialog(n) {
		return false
	}

	doc, ok := n.OwnerDocument().(*Document)
	if !ok {
		return false
	}

	return slices.Contains(doc.modals, n.(dom.Element))
}
