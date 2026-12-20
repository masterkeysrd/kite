package clipboard

import "context"

// Representation names one format stored on the system clipboard. MIME is
// the lowercase essence ("type/subtype"). IsCustom marks a "web " custom
// format, which lives beside the well-known format of the same name.
type Representation struct {
	// MIME is the lowercase essence of the format.
	MIME string
	// IsCustom reports a "web " custom format.
	IsCustom bool
}

// ProviderItem describes one system clipboard item without its payloads.
type ProviderItem struct {
	// Types lists the item's representations in clipboard order.
	Types []Representation
	// PresentationStyle is the item's presentation hint.
	PresentationStyle PresentationStyle
}

// WriteRepresentation is one format and its bytes for [Provider.Write].
type WriteRepresentation struct {
	// MIME is the lowercase essence of the format.
	MIME string
	// IsCustom reports a "web " custom format.
	IsCustom bool
	// Data holds the payload. The provider keeps its own copy.
	Data []byte
}

// WriteItem is one item handed to [Provider.Write].
type WriteItem struct {
	// Representations lists the formats of the item.
	Representations []WriteRepresentation
	// PresentationStyle is the item's presentation hint.
	PresentationStyle PresentationStyle
}

// Provider is the raw machinery behind a [Clipboard]: an operating system
// pasteboard, a terminal link or an in-memory store. It knows nothing about
// promises, events or permissions. Every method is safe to call from any
// goroutine and honors ctx for cancellation.
type Provider interface {
	// ChangeCount returns the clipboard change count. It increases whenever
	// the contents change, and reading it never touches a payload.
	ChangeCount() uint64
	// Snapshot lists the items and their formats without reading payloads.
	// changeCount is the value that matches the listing.
	Snapshot(ctx context.Context) (changeCount uint64, items []ProviderItem, err error)
	// ReadRepresentation reads one payload of the item at itemIndex.
	ReadRepresentation(
		ctx context.Context,
		itemIndex int,
		mime string,
		isCustom bool,
	) ([]byte, error)
	// Write replaces the clipboard contents with items in one step.
	Write(ctx context.Context, items []WriteItem) error
	// Clear empties the clipboard.
	Clear(ctx context.Context) error
}
