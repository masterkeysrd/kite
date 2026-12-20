package clipboard

import (
	"context"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/masterkeysrd/kite/core/blob"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/promise"
)

// CustomPrefix marks a "web " custom format, like "web text/html".
const CustomPrefix = "web "

// CustomType returns the custom format type string of mime. A mime that
// already has [CustomPrefix] is returned unchanged.
func CustomType(mime string) string {
	if strings.HasPrefix(mime, CustomPrefix) {
		return mime
	}

	return CustomPrefix + mime
}

// ParseCustomType splits [CustomPrefix] off typ. It returns typ and false
// when typ is not a custom format.
func ParseCustomType(typ string) (mime string, ok bool) {
	return strings.CutPrefix(typ, CustomPrefix)
}

// PresentationStyle is the W3C PresentationStyle hint of a clipboard item.
// The zero value means [PresentationUnspecified].
type PresentationStyle string

const (
	// PresentationUnspecified leaves the presentation to the receiver.
	PresentationUnspecified PresentationStyle = "unspecified"
	// PresentationInline asks to show the content in place.
	PresentationInline PresentationStyle = "inline"
	// PresentationAttachment asks to show the content as an attachment.
	PresentationAttachment PresentationStyle = "attachment"
)

// ItemOptions configures [NewItemWithOptions], like ClipboardItemOptions.
type ItemOptions struct {
	// PresentationStyle is the presentation hint. Empty means unspecified.
	PresentationStyle PresentationStyle
}

type dataKind uint8

const (
	dataInvalid dataKind = iota
	dataString
	dataBlob
	dataStringPromise
	dataBlobPromise
)

// ItemData is one representation of a [NewItem] entry, like
// ClipboardItemData: a string, a Blob or a promise of either. Build it with
// [StringData], [BlobData], [PromiseStringData] or [PromiseBlobData]; the
// zero value is invalid.
type ItemData struct {
	kind  dataKind
	text  string
	blob  *blob.Blob
	textP *promise.Promise[string]
	blobP *promise.Promise[*blob.Blob]
}

// StringData wraps text. The empty string is valid.
func StringData(text string) ItemData {
	return ItemData{kind: dataString, text: text}
}

// BlobData wraps b. A nil blob makes [NewItem] fail with [dom.TypeError].
func BlobData(b *blob.Blob) ItemData {
	return ItemData{kind: dataBlob, blob: b}
}

// PromiseStringData wraps a promise of text. A nil promise makes
// [NewItem] fail with [dom.TypeError].
func PromiseStringData(p *promise.Promise[string]) ItemData {
	return ItemData{kind: dataStringPromise, textP: p}
}

// PromiseBlobData wraps a promise of a Blob. A nil promise makes
// [NewItem] fail with [dom.TypeError].
func PromiseBlobData(p *promise.Promise[*blob.Blob]) ItemData {
	return ItemData{kind: dataBlobPromise, blobP: p}
}

// valid reports whether d holds a usable value.
func (d ItemData) valid() bool {
	switch d.kind {
	case dataString:
		return true
	case dataBlob:
		return d.blob != nil
	case dataStringPromise:
		return d.textP != nil
	case dataBlobPromise:
		return d.blobP != nil
	default:
		return false
	}
}

// formatKey identifies a representation. Custom formats never collide with
// well-known formats of the same essence.
type formatKey struct {
	essence string
	custom  bool
}

// String returns the type string a page would see.
func (k formatKey) String() string {
	if k.custom {
		return CustomPrefix + k.essence
	}

	return k.essence
}

// authored is a representation given to [NewItem].
type authored struct {
	mime string
	data ItemData
}

// Item is a W3C ClipboardItem: the representations of one piece of content.
// Build one with [NewItem] to write it, or receive lazy ones from
// [Clipboard.Read]. All methods are safe from any goroutine.
type Item struct {
	style  PresentationStyle
	keys   []formatKey
	author map[formatKey]authored
	source *itemSource

	mu    sync.Mutex
	cache map[formatKey]*promise.Promise[*blob.Blob]
}

// NewItem creates an item with an unspecified presentation style. See
// [NewItemWithOptions] for the rules and errors.
func NewItem(items map[string]ItemData) (*Item, error) {
	return NewItemWithOptions(items, ItemOptions{})
}

// NewItemWithOptions creates an item from representations keyed by type
// string. Types may carry the "web " prefix for custom formats. It fails with
// [dom.TypeError] for an empty map, an invalid type, an invalid
// representation, an unknown presentation style, or two types with the same
// essence and custom flag. The types keep lexical order.
func NewItemWithOptions(items map[string]ItemData, opts ItemOptions) (*Item, error) {
	if len(items) == 0 {
		return nil, fmt.Errorf("%w: clipboard item needs a representation", dom.TypeError)
	}

	style, err := normalizeStyle(opts.PresentationStyle)
	if err != nil {
		return nil, err
	}

	raws := make([]string, 0, len(items))
	for raw := range items {
		raws = append(raws, raw)
	}
	sort.Strings(raws)

	item := &Item{
		style:  style,
		author: make(map[formatKey]authored, len(items)),
		cache:  make(map[formatKey]*promise.Promise[*blob.Blob]),
	}
	for _, raw := range raws {
		if err := item.add(raw, items[raw]); err != nil {
			return nil, err
		}
	}

	return item, nil
}

// add validates one representation and stores it.
func (it *Item) add(raw string, data ItemData) error {
	key, mime, err := parseFormat(raw)
	if err != nil {
		return err
	}

	if _, dup := it.author[key]; dup {
		return fmt.Errorf("%w: duplicate clipboard type %q", dom.TypeError, raw)
	}

	if !data.valid() {
		return fmt.Errorf("%w: invalid data for clipboard type %q", dom.TypeError, raw)
	}

	it.keys = append(it.keys, key)
	it.author[key] = authored{mime: mime, data: data}

	return nil
}

// Supports reports whether a clipboard item can carry mimeType: the
// mandatory text/plain, text/html and image/png, the optional text/uri-list
// and image/svg+xml, or "web " followed by any valid MIME type.
func Supports(mimeType string) bool {
	key, _, err := parseFormat(mimeType)
	if err != nil {
		return false
	}

	if key.custom {
		return true
	}

	switch key.essence {
	case "text/plain", "text/html", "image/png", "text/uri-list", "image/svg+xml":
		return true
	default:
		return false
	}
}

// PresentationStyle returns the presentation hint, never empty.
func (it *Item) PresentationStyle() PresentationStyle { return it.style }

// Types returns a fresh copy of the type strings in item order, with the
// "web " prefix on custom formats.
func (it *Item) Types() []string {
	types := make([]string, len(it.keys))
	for i, key := range it.keys {
		types[i] = key.String()
	}

	return types
}

// HasType reports whether the item has a representation named mimeType, with
// the "web " prefix for custom formats. The MIME type is matched
// case-insensitively; an invalid type or a nil item reports false.
func (it *Item) HasType(mimeType string) bool {
	if it == nil {
		return false
	}

	key, _, err := parseFormat(mimeType)
	if err != nil {
		return false
	}

	return slices.Contains(it.keys, key)
}

// GetType resolves with the representation named mimeType as a Blob. It
// rejects with [dom.TypeError] for an invalid type and [dom.NotFoundError]
// for a missing one. An item from [Clipboard.Read] also rejects with
// [dom.InvalidStateError], even for a cached type, once the system
// clipboard changed after the read. Concurrent calls share one read.
func (it *Item) GetType(mimeType string) *promise.Promise[*blob.Blob] {
	key, mime, err := parseFormat(mimeType)
	if err != nil {
		return it.rejected(err)
	}

	if !slices.Contains(it.keys, key) {
		return it.rejected(fmt.Errorf("%w: clipboard has no %q", dom.NotFoundError, mimeType))
	}

	if it.source != nil {
		return it.lazyType(key, mime)
	}

	return it.authoredType(key)
}

// rejected returns a promise already rejected with err.
func (it *Item) rejected(err error) *promise.Promise[*blob.Blob] {
	if it.source == nil {
		return promise.RejectedPromise[*blob.Blob](err)
	}

	p, complete := promise.Deferred[*blob.Blob](it.source.ctx)
	complete(nil, err)

	return p
}

// lazyType shares one provider read per key while the change count holds.
func (it *Item) lazyType(key formatKey, mime string) *promise.Promise[*blob.Blob] {
	src := it.source

	it.mu.Lock()
	if src.provider.ChangeCount() != src.changeCount {
		it.mu.Unlock()

		return it.rejected(errStale)
	}

	if cached, ok := it.cache[key]; ok {
		it.mu.Unlock()

		return cached
	}

	p, complete := promise.Deferred[*blob.Blob](src.ctx)
	it.cache[key] = p
	it.mu.Unlock()

	src.fetch(key, mime, func(b *blob.Blob, err error) {
		if err != nil {
			it.forget(key, p)
		}

		complete(b, err)
	})

	return p
}

// forget drops a failed read so that a later call can try again.
func (it *Item) forget(key formatKey, p *promise.Promise[*blob.Blob]) {
	it.mu.Lock()
	defer it.mu.Unlock()

	if it.cache[key] == p {
		delete(it.cache, key)
	}
}

// authoredType converts one author-supplied representation, once.
func (it *Item) authoredType(key formatKey) *promise.Promise[*blob.Blob] {
	it.mu.Lock()
	defer it.mu.Unlock()

	if cached, ok := it.cache[key]; ok {
		return cached
	}

	entry := it.author[key]
	p := convertData(entry.data, entry.mime)
	it.cache[key] = p

	return p
}

// convertData turns data into a Blob promise. A rejected data promise
// rejects with [dom.NotFoundError].
func convertData(data ItemData, mime string) *promise.Promise[*blob.Blob] {
	switch data.kind {
	case dataString:
		return promise.Resolved(blob.FromString(data.text, mime))
	case dataBlob:
		return promise.Resolved(data.blob)
	case dataStringPromise:
		p, complete := promise.Deferred[*blob.Blob](context.Background())
		data.textP.Then(func(text string) {
			complete(blob.FromString(text, mime), nil)
		}, func(err error) {
			complete(nil, fmt.Errorf("%w: %w", dom.NotFoundError, err))
		})

		return p
	default:
		p, complete := promise.Deferred[*blob.Blob](context.Background())
		data.blobP.Then(func(b *blob.Blob) {
			complete(b, nil)
		}, func(err error) {
			complete(nil, fmt.Errorf("%w: %w", dom.NotFoundError, err))
		})

		return p
	}
}

// errStale reports a clipboard that changed after the item was read.
var errStale = fmt.Errorf("%w: the clipboard changed after it was read", dom.InvalidStateError)

// itemSource backs an item created by [Clipboard.Read].
type itemSource struct {
	host        *HostClipboard
	provider    Provider
	ctx         context.Context
	index       int
	changeCount uint64
}

// fetch reads one payload on a worker and calls done on the host loop.
func (s *itemSource) fetch(key formatKey, mime string, done func(*blob.Blob, error)) {
	accepted := s.host.background(func(ctx context.Context) {
		data, err := s.provider.ReadRepresentation(ctx, s.index, key.essence, key.custom)
		if err == nil && s.provider.ChangeCount() != s.changeCount {
			err = errStale
		}

		var b *blob.Blob
		if err == nil {
			b = blob.FromBytes(data, mime)
		}

		s.host.settle(func() { done(b, err) })
	})
	if !accepted {
		done(nil, context.Canceled)
	}
}

// parseFormat splits the "web " prefix and parses the MIME type. It returns
// the key and the normalized MIME type for blobs.
func parseFormat(raw string) (key formatKey, mime string, err error) {
	rest, custom := strings.CutPrefix(raw, CustomPrefix)

	essence, mime, err := blob.ParseMIME(rest)
	if err != nil {
		return formatKey{}, "", fmt.Errorf("%w: invalid clipboard type %q", dom.TypeError, raw)
	}

	return formatKey{essence: essence, custom: custom}, mime, nil
}

// normalizeStyle maps the zero value to unspecified and rejects unknown ones.
func normalizeStyle(style PresentationStyle) (PresentationStyle, error) {
	switch style {
	case "", PresentationUnspecified:
		return PresentationUnspecified, nil
	case PresentationInline, PresentationAttachment:
		return style, nil
	default:
		return "", fmt.Errorf("%w: unknown presentation style %q", dom.TypeError, style)
	}
}
