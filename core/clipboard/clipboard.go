package clipboard

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/promise"
)

// ReadOptions configures [Clipboard.ReadWith], like ClipboardUnsanitizedFormats.
// The zero value reads sanitized data only.
type ReadOptions struct {
	// Unsanitized lists formats to read without sanitizing. Only "text/html"
	// is allowed; any other entry rejects the read with
	// [dom.NotAllowedError].
	Unsanitized []string
}

// Clipboard is the W3C asynchronous clipboard of one host, like
// navigator.clipboard. Call its methods on the host loop; promises run their
// continuations on that loop.
type Clipboard interface {
	dom.EventTarget

	// Read resolves with the sanitized system clipboard items. The items
	// are lazy: no payload is read until [Item.GetType].
	Read() *promise.Promise[[]*Item]
	// ReadWith is [Clipboard.Read] configured by opts.
	ReadWith(opts ReadOptions) *promise.Promise[[]*Item]
	// ReadText resolves with the first text/plain representation and
	// rejects with [dom.NotFoundError] when there is none.
	ReadText() *promise.Promise[string]
	// Write replaces the clipboard with items. It rejects with
	// [dom.NotAllowedError] when a representation is unsupported or an
	// item's data promise rejects, leaving the clipboard untouched.
	Write(items ...*Item) *promise.Void
	// WriteText replaces the clipboard with one text/plain item.
	WriteText(text string) *promise.Void
}
