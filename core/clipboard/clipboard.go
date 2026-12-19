package clipboard

import (
	"context"
	"maps"
	"slices"

	"github.com/masterkeysrd/kite/core/promise"
)

// Item holds representations of one piece of content, keyed by MIME type.
type Item map[string][]byte

// Formats returns the MIME types in lexical order.
func (item Item) Formats() []string {
	return slices.Sorted(maps.Keys(item))
}

// Clone copies the map and each payload for independent use.
func (item Item) Clone() Item {
	clone := make(Item, len(item))
	for mime, data := range item {
		clone[mime] = slices.Clone(data)
	}

	return clone
}

// Clipboard routes results to the loop carried by each call's context.
type Clipboard interface {
	// ReadText may be called from any goroutine. It resolves with the plain
	// text or rejects on a read error.
	ReadText(ctx context.Context) *promise.Promise[string]
	// WriteText may be called from any goroutine. It replaces the item with
	// text/plain alone and resolves on acceptance or rejects on failure.
	WriteText(ctx context.Context, text string) *promise.Void
	// ListFormats may be called from any goroutine. It resolves with the
	// available MIME types or rejects on a query error.
	ListFormats(ctx context.Context) *promise.Promise[[]string]
	// Read may be called from any goroutine. It resolves with the requested
	// representation or rejects on a read error.
	Read(ctx context.Context, mime string) *promise.Promise[[]byte]
	// Write may be called from any goroutine. It snapshots item and replaces
	// the clipboard once, keeping all supported formats. A single-format
	// provider prefers text/plain, then the first supported MIME type in
	// lexical order. It resolves with the sorted types kept and rejects if
	// nothing was accepted.
	Write(ctx context.Context, item Item) *promise.Promise[[]string]
}
