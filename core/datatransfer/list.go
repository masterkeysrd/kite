package datatransfer

import (
	"fmt"
	"iter"
	"slices"

	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/dom"
)

// ItemList is the DataTransferItemList of a [DataTransfer].
type ItemList struct {
	state *state
}

// Len returns the number of items, or 0 when the store is disabled.
func (l *ItemList) Len() int {
	l.state.mu.Lock()
	defer l.state.mu.Unlock()

	if !l.state.canReadTypes() {
		return 0
	}

	return len(l.state.items)
}

// At returns the item at index, or nil when the store is disabled or index
// is out of range.
func (l *ItemList) At(index int) *Item {
	l.state.mu.Lock()
	defer l.state.mu.Unlock()

	if !l.state.canReadTypes() || index < 0 || index >= len(l.state.items) {
		return nil
	}

	return l.state.items[index]
}

// All iterates over the items in order. It yields nothing when the store is
// disabled.
func (l *ItemList) All() iter.Seq[*Item] {
	return func(yield func(*Item) bool) {
		l.state.mu.Lock()

		var items []*Item
		if l.state.canReadTypes() {
			items = slices.Clone(l.state.items)
		}

		l.state.mu.Unlock()

		for _, item := range items {
			if !yield(item) {
				return
			}
		}
	}
}

// AddString adds a string item. The type is ASCII-lowercased without the
// "text" and "url" aliases. It returns (nil, nil) outside [ModeReadWrite]
// and an [dom.InvalidStateError] if a string item of that type exists.
func (l *ItemList) AddString(data, typ string) (*Item, error) {
	s := l.state
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.mode != ModeReadWrite {
		return nil, nil
	}

	typ = asciiLower(typ)
	if s.indexOfString(typ) >= 0 {
		return nil, fmt.Errorf(
			"datatransfer: add %q: %w", typ, dom.InvalidStateError,
		)
	}

	item := s.setString(typ, data)
	s.noteAdd(typ)

	return item, nil
}

// AddFile adds a file item. It returns (nil, nil) outside [ModeReadWrite]
// or for a nil file.
func (l *ItemList) AddFile(file *blob.File) (*Item, error) {
	s := l.state
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.mode != ModeReadWrite || file == nil {
		return nil, nil
	}

	item := s.addFile(file)
	if len(s.typesToClear) == 0 {
		s.clearWasCalled = false
	}

	return item, nil
}

// Remove removes the item at index. An out-of-range index is ignored. It
// returns an [dom.InvalidStateError] outside [ModeReadWrite].
func (l *ItemList) Remove(index int) error {
	s := l.state
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.mode != ModeReadWrite {
		return fmt.Errorf("datatransfer: remove: %w", dom.InvalidStateError)
	}

	if index < 0 || index >= len(s.items) {
		return nil
	}

	s.removeAt(index)

	return nil
}

// Clear removes every item. It does nothing outside [ModeReadWrite].
func (l *ItemList) Clear() {
	s := l.state
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.mode != ModeReadWrite {
		return
	}

	for _, item := range s.items {
		item.detached = true
	}

	s.items = nil
	s.noteClearAll()
}
