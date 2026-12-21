package datatransfer

import (
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

// StoreMode is the WHATWG drag data store mode.
type StoreMode uint8

const (
	// ModeDisabled is the post-dispatch state: reads return empty values
	// and writes are no-ops. It is the zero value.
	ModeDisabled StoreMode = iota
	// ModeReadWrite is the mode during copy and cut dispatch and for [New].
	ModeReadWrite
	// ModeReadOnly is the mode during paste dispatch.
	ModeReadOnly
	// ModeProtected is a read-only store whose OS clipboard sequence number
	// changed mid-dispatch: types stay visible and payloads are hidden.
	ModeProtected
)

// Entry is one item copied out of a store by [Store.Snapshot].
type Entry struct {
	// Kind is [KindString] or [KindFile].
	Kind ItemKind
	// Type is the normalized item type.
	Type string
	// Data is the string payload of a [KindString] entry.
	Data string
	// File is the payload of a [KindFile] entry.
	File *blob.File
}

// Store is the user-agent capability handle of a [DataTransfer]. Only
// [NewStore] creates one, so listeners holding the [DataTransfer] cannot
// change its mode or probe its internals.
type Store struct {
	state *state
}

// state is the data shared by a DataTransfer and its Store.
type state struct {
	mu sync.Mutex

	mode  StoreMode
	items []*Item

	expected uint64
	current  func() uint64

	clearWasCalled bool
	typesToClear   []string

	dragImage   dom.Element
	dragHotspot geom.Point

	list *ItemList
}

// NewStore returns a data transfer in mode and the handle that controls it.
func NewStore(mode StoreMode) (*DataTransfer, *Store) {
	s := &state{mode: mode}
	s.list = &ItemList{state: s}

	return &DataTransfer{
		state:         s,
		dropEffect:    DropEffectNone,
		effectAllowed: EffectAllowedUninitialized,
	}, &Store{state: s}
}

// Mode returns the current store mode.
func (s *Store) Mode() StoreMode {
	s.state.mu.Lock()
	defer s.state.mu.Unlock()

	return s.state.mode
}

// SetMode changes the store mode.
func (s *Store) SetMode(mode StoreMode) {
	s.state.mu.Lock()
	defer s.state.mu.Unlock()

	s.state.mode = mode
}

// SetSequenceGuard installs the OS clipboard sequence check. While the store
// is read-only, any payload read calls current and moves the store to
// [ModeProtected] if the result differs from expected. A nil current removes
// the guard.
func (s *Store) SetSequenceGuard(expected uint64, current func() uint64) {
	s.state.mu.Lock()
	defer s.state.mu.Unlock()

	s.state.expected = expected
	s.state.current = current
}

// ClearState returns the clear tracking of the "write content to the
// clipboard" algorithm: whether clearing was requested and which types were
// cleared individually.
func (s *Store) ClearState() (clearWasCalled bool, typesToClear []string) {
	s.state.mu.Lock()
	defer s.state.mu.Unlock()

	return s.state.clearWasCalled, slices.Clone(s.state.typesToClear)
}

// DragImage returns the element and hotspot a listener chose with
// [DataTransfer.SetDragImage], regardless of the mode, so the user agent can
// read it after locking the store. The boolean is false when none is set.
func (s *Store) DragImage() (dom.Element, geom.Point, bool) {
	s.state.mu.Lock()
	defer s.state.mu.Unlock()

	image := s.state.dragImage

	return image, s.state.dragHotspot, image != nil
}

// PopulateString adds a string item for user-agent setup. It ignores the
// mode and the clear tracking, and replaces an existing string item of the
// same type. The type is lowercased.
func (s *Store) PopulateString(typ, data string) {
	s.state.mu.Lock()
	defer s.state.mu.Unlock()

	s.state.setString(asciiLower(typ), data)
}

// PopulateFile adds a file item for user-agent setup. It ignores the mode
// and the clear tracking. A nil file is ignored.
func (s *Store) PopulateFile(file *blob.File) {
	if file == nil {
		return
	}

	s.state.mu.Lock()
	defer s.state.mu.Unlock()

	s.state.addFile(file)
}

// Snapshot copies every item regardless of the mode, so the user agent can
// read the final content after locking the store.
func (s *Store) Snapshot() []Entry {
	s.state.mu.Lock()
	defer s.state.mu.Unlock()

	entries := make([]Entry, 0, len(s.state.items))
	for _, item := range s.state.items {
		entries = append(entries, Entry{
			Kind: item.kind,
			Type: item.typ,
			Data: item.data,
			File: item.file,
		})
	}

	return entries
}

// checkGuard moves a read-only store to protected mode when the OS sequence
// number changed. The caller holds the lock.
func (s *state) checkGuard() {
	if s.mode != ModeReadOnly || s.current == nil {
		return
	}

	if s.current() != s.expected {
		s.mode = ModeProtected
	}
}

// canReadPayload reports whether payloads are visible, after the sequence
// check. The caller holds the lock.
func (s *state) canReadPayload() bool {
	s.checkGuard()

	return s.mode == ModeReadWrite || s.mode == ModeReadOnly
}

// canReadTypes reports whether types are visible. The caller holds the lock.
func (s *state) canReadTypes() bool {
	return s.mode != ModeDisabled
}

// indexOfString returns the position of the string item of typ or -1.
func (s *state) indexOfString(typ string) int {
	return slices.IndexFunc(s.items, func(item *Item) bool {
		return item.kind == KindString && item.typ == typ
	})
}

// removeAt detaches and removes the item at index.
func (s *state) removeAt(index int) {
	s.items[index].detached = true
	s.items = slices.Delete(s.items, index, index+1)
}

// setString replaces the string item of typ with a new one at the end.
func (s *state) setString(typ, data string) *Item {
	if index := s.indexOfString(typ); index >= 0 {
		s.removeAt(index)
	}

	item := &Item{state: s, kind: KindString, typ: typ, data: data}
	s.items = append(s.items, item)

	return item
}

// addFile appends a file item.
func (s *state) addFile(file *blob.File) *Item {
	item := &Item{state: s, kind: KindFile, typ: file.Type(), file: file}
	s.items = append(s.items, item)

	return item
}

// removeStrings removes every string item, or only those of typ if given.
func (s *state) removeStrings(typ string) {
	for i, item := range slices.Backward(slices.Clone(s.items)) {
		if item.kind != KindString || (typ != "" && item.typ != typ) {
			continue
		}

		s.removeAt(i)
	}
}

// noteClearAll records a clear of everything.
func (s *state) noteClearAll() {
	s.clearWasCalled = true
	s.typesToClear = nil
}

// noteClearType records a clear of one type.
func (s *state) noteClearType(typ string) {
	s.clearWasCalled = true
	if !slices.Contains(s.typesToClear, typ) {
		s.typesToClear = append(s.typesToClear, typ)
	}
}

// noteAdd records that typ was written after a clear.
func (s *state) noteAdd(typ string) {
	s.typesToClear = slices.DeleteFunc(s.typesToClear, func(t string) bool {
		return t == typ
	})
	if len(s.typesToClear) == 0 {
		s.clearWasCalled = false
	}
}

// asciiLower lowercases ASCII letters only.
func asciiLower(s string) string {
	for i := 0; i < len(s); i++ {
		if c := s[i]; c >= 'A' && c <= 'Z' {
			return asciiLowerSlow(s)
		}
	}

	return s
}

// asciiLowerSlow is asciiLower for strings known to hold an upper-case byte.
func asciiLowerSlow(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + 'a' - 'A'
		}
	}

	return string(b)
}
