package dom

// DialogClosedBy is the value of a dialog's closedby attribute: which user
// actions may close it.
type DialogClosedBy uint8

const (
	// DialogClosedByAuto is the zero value. A modal dialog behaves as
	// [DialogClosedByCloseRequest] and a non-modal one as
	// [DialogClosedByNone].
	DialogClosedByAuto DialogClosedBy = iota
	// DialogClosedByAny closes on Escape and on a click on the backdrop.
	DialogClosedByAny
	// DialogClosedByCloseRequest closes on Escape only.
	DialogClosedByCloseRequest
	// DialogClosedByNone ignores user close requests.
	DialogClosedByNone
)

// String returns the attribute keyword: "auto", "any", "closerequest" or
// "none".
func (c DialogClosedBy) String() string {
	switch c {
	case DialogClosedByAny:
		return "any"
	case DialogClosedByCloseRequest:
		return "closerequest"
	case DialogClosedByNone:
		return "none"
	default:
		return "auto"
	}
}

// Dialog is the WHATWG HTML dialog element. It is closed until Show or
// ShowModal opens it. Register listeners and call methods on the document
// loop.
type Dialog interface {
	Element

	// Open reflects the open attribute.
	Open() bool
	// ReturnValue returns the value the dialog last closed with.
	ReturnValue() string
	// SetReturnValue sets the value reported by ReturnValue.
	SetReturnValue(value string)
	// ClosedBy reflects the closedby attribute.
	ClosedBy() DialogClosedBy
	// SetClosedBy sets the closedby attribute, or removes it for
	// [DialogClosedByAuto].
	SetClosedBy(mode DialogClosedBy)

	// Show opens the dialog without making it modal. It does nothing when
	// the dialog is already open, and a listener that cancels beforetoggle
	// keeps it closed.
	Show()
	// ShowModal opens the dialog in the top layer and makes everything
	// outside it inert. It returns InvalidStateError for a disconnected
	// dialog or one that is open non-modally or as a popover, and nil for
	// one that is already modal.
	ShowModal() error
	// Close closes an open dialog and fires toggle and close. A non-empty
	// returnValue replaces ReturnValue.
	Close(returnValue string)
	// RequestClose fires a cancelable cancel event at an open dialog and
	// closes it with returnValue unless a listener prevents it.
	RequestClose(returnValue string)
}
