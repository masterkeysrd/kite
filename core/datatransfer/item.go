package datatransfer

import "github.com/masterkeysrd/kite/core/blob"

// ItemKind is the DataTransferItem.kind value.
type ItemKind string

const (
	// KindString marks a string item.
	KindString ItemKind = "string"
	// KindFile marks a file item.
	KindFile ItemKind = "file"
)

// Item is one entry of a [DataTransfer]: a typed string or a file. An item
// removed from its list reports an empty kind and type.
type Item struct {
	state *state

	kind     ItemKind
	typ      string
	data     string
	file     *blob.File
	detached bool
}

// Kind returns the item kind, or "" when the item was removed or the store
// is disabled.
func (i *Item) Kind() ItemKind {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()

	if !i.live() {
		return ""
	}

	return i.kind
}

// Type returns the item type, or "" when the item was removed or the store
// is disabled.
func (i *Item) Type() string {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()

	if !i.live() {
		return ""
	}

	return i.typ
}

// String returns the data of a string item. It reports false for file items,
// removed items and stores that hide payloads.
func (i *Item) String() (string, bool) {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()

	if !i.readable() || i.kind != KindString {
		return "", false
	}

	return i.data, true
}

// File returns the file of a file item. It returns nil for string items,
// removed items and stores that hide payloads.
func (i *Item) File() *blob.File {
	i.state.mu.Lock()
	defer i.state.mu.Unlock()

	if !i.readable() || i.kind != KindFile {
		return nil
	}

	return i.file
}

// live reports whether the item is attached and its store enabled. The
// caller holds the lock.
func (i *Item) live() bool {
	return !i.detached && i.state.canReadTypes()
}

// readable reports whether the item is attached and its payload visible. The
// caller holds the lock.
func (i *Item) readable() bool {
	return !i.detached && i.state.canReadPayload()
}
