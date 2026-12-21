package datatransfer

import (
	"strings"

	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/geom"
)

// DropEffect is the DataTransfer.dropEffect value. The zero value behaves as
// [DropEffectNone].
type DropEffect string

const (
	// DropEffectNone is the "none" drop effect.
	DropEffectNone DropEffect = "none"
	// DropEffectCopy is the "copy" drop effect.
	DropEffectCopy DropEffect = "copy"
	// DropEffectLink is the "link" drop effect.
	DropEffectLink DropEffect = "link"
	// DropEffectMove is the "move" drop effect.
	DropEffectMove DropEffect = "move"
)

// EffectAllowed is the DataTransfer.effectAllowed value. The zero value
// behaves as [EffectAllowedUninitialized].
type EffectAllowed string

const (
	// EffectAllowedNone is "none".
	EffectAllowedNone EffectAllowed = "none"
	// EffectAllowedCopy is "copy".
	EffectAllowedCopy EffectAllowed = "copy"
	// EffectAllowedCopyLink is "copyLink".
	EffectAllowedCopyLink EffectAllowed = "copyLink"
	// EffectAllowedCopyMove is "copyMove".
	EffectAllowedCopyMove EffectAllowed = "copyMove"
	// EffectAllowedLink is "link".
	EffectAllowedLink EffectAllowed = "link"
	// EffectAllowedLinkMove is "linkMove".
	EffectAllowedLinkMove EffectAllowed = "linkMove"
	// EffectAllowedMove is "move".
	EffectAllowedMove EffectAllowed = "move"
	// EffectAllowedAll is "all".
	EffectAllowedAll EffectAllowed = "all"
	// EffectAllowedUninitialized is "uninitialized", the initial value.
	EffectAllowedUninitialized EffectAllowed = "uninitialized"
)

const (
	formatText    = "text"
	formatURL     = "url"
	typePlain     = "text/plain"
	typeURIList   = "text/uri-list"
	typeFilesName = "Files"
)

// DataTransfer is the WHATWG DataTransfer object. What it can do depends on
// the [StoreMode] of its store, which only the [Store] handle can change.
type DataTransfer struct {
	state *state

	dropEffect    DropEffect
	effectAllowed EffectAllowed
}

// New returns an author-constructed DataTransfer in [ModeReadWrite].
func New() *DataTransfer {
	dt, _ := NewStore(ModeReadWrite)

	return dt
}

// DropEffect returns the drop effect, [DropEffectNone] by default.
func (dt *DataTransfer) DropEffect() DropEffect {
	dt.state.mu.Lock()
	defer dt.state.mu.Unlock()

	if dt.dropEffect == "" {
		return DropEffectNone
	}

	return dt.dropEffect
}

// SetDropEffect sets the drop effect. Invalid values are ignored.
func (dt *DataTransfer) SetDropEffect(effect DropEffect) {
	switch effect {
	case DropEffectNone, DropEffectCopy, DropEffectLink, DropEffectMove:
	default:
		return
	}

	dt.state.mu.Lock()
	defer dt.state.mu.Unlock()

	dt.dropEffect = effect
}

// EffectAllowed returns the allowed effects, [EffectAllowedUninitialized]
// by default.
func (dt *DataTransfer) EffectAllowed() EffectAllowed {
	dt.state.mu.Lock()
	defer dt.state.mu.Unlock()

	if dt.effectAllowed == "" {
		return EffectAllowedUninitialized
	}

	return dt.effectAllowed
}

// SetEffectAllowed sets the allowed effects. Invalid values are ignored.
func (dt *DataTransfer) SetEffectAllowed(effect EffectAllowed) {
	switch effect {
	case EffectAllowedNone, EffectAllowedCopy, EffectAllowedCopyLink,
		EffectAllowedCopyMove, EffectAllowedLink, EffectAllowedLinkMove,
		EffectAllowedMove, EffectAllowedAll, EffectAllowedUninitialized:
	default:
		return
	}

	dt.state.mu.Lock()
	defer dt.state.mu.Unlock()

	dt.effectAllowed = effect
}

// Items returns the item list. It is always the same object.
func (dt *DataTransfer) Items() *ItemList {
	return dt.state.list
}

// Types returns the ordered item types followed by "Files" when a file item
// exists. It returns nil when the store is disabled.
func (dt *DataTransfer) Types() []string {
	s := dt.state
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.canReadTypes() {
		return nil
	}

	types := []string{}
	hasFile := false

	for _, item := range s.items {
		if item.kind == KindFile {
			hasFile = true

			continue
		}

		types = append(types, item.typ)
	}

	if hasFile {
		types = append(types, typeFilesName)
	}

	return types
}

// GetData returns the string data for format, or "" when none exists or the
// store hides payloads. The formats "text" and "url" are aliases of
// "text/plain" and "text/uri-list"; "url" returns only the first URL.
func (dt *DataTransfer) GetData(format string) string {
	s := dt.state
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.canReadPayload() {
		return ""
	}

	lower := asciiLower(format)

	index := s.indexOfString(normalizeFormat(lower))
	if index < 0 {
		return ""
	}

	data := s.items[index].data
	if lower == formatURL {
		return firstURL(data)
	}

	return data
}

// SetData stores data as the string item for format, replacing any existing
// one. It does nothing outside [ModeReadWrite].
func (dt *DataTransfer) SetData(format, data string) {
	s := dt.state
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.mode != ModeReadWrite {
		return
	}

	typ := normalizeFormat(asciiLower(format))
	s.setString(typ, data)
	s.noteAdd(typ)
}

// ClearData removes the string item for format, or every string item when
// format is "". File items are kept. It does nothing outside
// [ModeReadWrite].
func (dt *DataTransfer) ClearData(format string) {
	s := dt.state
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.mode != ModeReadWrite {
		return
	}

	if format == "" {
		s.removeStrings("")
		s.noteClearAll()

		return
	}

	typ := normalizeFormat(asciiLower(format))
	s.removeStrings(typ)
	s.noteClearType(typ)
}

// Files returns the file items in order. It returns nil when the store hides
// payloads or holds no files.
func (dt *DataTransfer) Files() []*blob.File {
	s := dt.state
	s.mu.Lock()
	defer s.mu.Unlock()

	if !s.canReadPayload() {
		return nil
	}

	var files []*blob.File

	for _, item := range s.items {
		if item.kind == KindFile {
			files = append(files, item.file)
		}
	}

	return files
}

// SetDragImage chooses the element painted as the drag preview and the point
// of it, in logical units from its top-left corner, that stays under the
// pointer. A nil image restores the default preview. It does nothing outside
// [ModeReadWrite].
func (dt *DataTransfer) SetDragImage(image dom.Element, x, y float32) {
	s := dt.state
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.mode != ModeReadWrite {
		return
	}

	if image == nil {
		s.dragImage = nil
		s.dragHotspot = geom.Point{}

		return
	}

	s.dragImage = image
	s.dragHotspot = geom.Point{X: x, Y: y}
}

// normalizeFormat maps the legacy "text" and "url" formats to their types.
func normalizeFormat(lower string) string {
	switch lower {
	case formatText:
		return typePlain
	case formatURL:
		return typeURIList
	default:
		return lower
	}
}

// firstURL returns the first non-empty, non-comment line of a URI list.
func firstURL(list string) string {
	for line := range strings.SplitSeq(list, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		return line
	}

	return ""
}
