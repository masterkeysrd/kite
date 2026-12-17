package domtest

import "github.com/masterkeysrd/kite/core/dom"

// User sends input and settles the application before returning. Call its
// methods on the test goroutine. The pointer and modifiers persist across calls.
type User interface {
	// Click activates el from the test goroutine or fails the test.
	Click(el dom.Element)
	// TryClick attempts the same action on the test goroutine, returning target errors.
	TryClick(el dom.Element) error
	// DoubleClick sends two primary clicks from the test goroutine.
	DoubleClick(el dom.Element)
	// ContextClick sends a secondary click from the test goroutine.
	ContextClick(el dom.Element)
	// Hover moves the pointer to el from the test goroutine.
	Hover(el dom.Element)
	// Type clicks el and enters literal text from the test goroutine.
	Type(el dom.Element, text string)
	// Keyboard sends text and brace-delimited keys from the test goroutine.
	Keyboard(sequence string)
	// Tab sends a tab press from the test goroutine with the current modifiers.
	Tab()
}
