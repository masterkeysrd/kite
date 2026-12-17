package element

import "iter"

// MarkedText describes provisional display ranges on the document loop.
type MarkedText interface {
	// PreeditText returns the provisional text on the owning document loop.
	PreeditText() string
	// Preedit returns the display byte range and selected target ranges.
	// The iterator is nil outside composition; consume it on the document loop.
	Preedit() (start, end int, targets iter.Seq2[int, int])
	// PreeditCaretHidden reports whether the input method hid the caret.
	PreeditCaretHidden() bool
}

// TextControl is implemented by the editable text widgets, [TextInputElement]
// and [TextAreaElement]. The painter and the caret blink use it to draw the
// caret of whichever control has focus.
type TextControl interface {
	Element
	MarkedText
	// IsDisabled reports whether the control ignores input.
	IsDisabled() bool
	// CaretOffset returns the caret's byte offset in the unmasked value.
	CaretOffset() int
	// DisplayOffset maps a byte offset in the value to one in the displayed text.
	DisplayOffset(bufferOffset int) int
	// MaskedText reports whether the displayed text replaces the value, as a
	// password mask does.
	MaskedText() bool
	// SelectionRange returns the selection's start and end byte offsets.
	SelectionRange() (start, end int)
}

var (
	_ TextControl = (*TextInputElement)(nil)
	_ TextControl = (*TextAreaElement)(nil)
)
