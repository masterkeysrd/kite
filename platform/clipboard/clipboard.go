package clipboard

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync/atomic"

	coreclip "github.com/masterkeysrd/kite/core/clipboard"
)

// ErrUnsupported is returned when the current platform or clipboard tool does
// not support the requested operation or MIME type.
var ErrUnsupported = errors.New("clipboard: unsupported platform or format")

// errNotPresent reports a format the clipboard does not hold.
var errNotPresent = errors.New("clipboard: format not present")

// payloads holds the representations of one item keyed by MIME type. A "web "
// custom format is keyed by its [coreclip.CustomPrefix] type string.
type payloads map[string][]byte

// formats returns the MIME types in lexical order.
func (p payloads) formats() []string {
	types := make([]string, 0, len(p))
	for mime := range p {
		types = append(types, mime)
	}

	slices.Sort(types)

	return types
}

// clone copies the map and each payload.
func (p payloads) clone() payloads {
	out := make(payloads, len(p))
	for mime, data := range p {
		out[mime] = slices.Clone(data)
	}

	return out
}

type platformBackend interface {
	// changeCount returns the operating system's clipboard change counter
	// without reading any payload.
	changeCount() uint64
	// listFormats queries available types on a worker and returns them or an error.
	listFormats(ctx context.Context) ([]string, error)
	// read retrieves one representation on a worker or returns a read error.
	// It wraps errNotPresent when the clipboard lacks the format.
	read(ctx context.Context, mime string) ([]byte, error)
	// write replaces the item on a worker and reports the sorted MIME types
	// stored, or an error if the provider accepted none.
	write(ctx context.Context, item payloads) ([]string, error)
	// clear empties the clipboard on a worker.
	clear(ctx context.Context) error
}

// SystemProvider is the host operating system clipboard as a raw
// [coreclip.Provider]. It holds one item with several MIME types where the
// system allows, and "web " custom formats where the system has a format map.
type SystemProvider struct {
	backend platformBackend
}

var _ coreclip.Provider = (*SystemProvider)(nil)

// New creates a [SystemProvider] backed by the current operating system's
// native clipboard utilities.
func New() *SystemProvider {
	return &SystemProvider{backend: newPlatformBackend()}
}

// ChangeCount returns the clipboard change counter. It reads no payload.
func (p *SystemProvider) ChangeCount() uint64 { return p.backend.changeCount() }

// Snapshot lists the formats of the system item without reading payloads.
// The clipboard holds at most one item.
func (p *SystemProvider) Snapshot(
	ctx context.Context,
) (uint64, []coreclip.ProviderItem, error) {
	count := p.backend.changeCount()

	formats, err := p.backend.listFormats(ctx)
	if err != nil {
		return 0, nil, err
	}

	var item coreclip.ProviderItem
	for _, format := range dedupeStrings(formats) {
		rep := representationOf(format)
		if !slices.Contains(item.Types, rep) {
			item.Types = append(item.Types, rep)
		}
	}

	if len(item.Types) == 0 {
		return count, nil, nil
	}

	return count, []coreclip.ProviderItem{item}, nil
}

// ReadRepresentation reads one payload of the system item. Only item 0
// exists. A "web " custom format is read through the OS format map.
func (p *SystemProvider) ReadRepresentation(
	ctx context.Context,
	itemIndex int,
	mime string,
	isCustom bool,
) ([]byte, error) {
	if itemIndex != 0 {
		return nil, errNotPresent
	}

	if isCustom {
		mime = coreclip.CustomType(mime)
	}

	return p.backend.read(ctx, mime)
}

// Write replaces the clipboard with the first item. The system clipboard
// holds one item, so later items are dropped. "web " custom formats travel
// through the OS format map on platforms that have one.
func (p *SystemProvider) Write(ctx context.Context, items []coreclip.WriteItem) error {
	if len(items) == 0 {
		return p.backend.clear(ctx)
	}

	set := make(payloads, len(items[0].Representations))
	for _, rep := range items[0].Representations {
		key := rep.MIME
		if rep.IsCustom {
			key = coreclip.CustomType(rep.MIME)
		}

		set[key] = slices.Clone(rep.Data)
	}

	if len(set) == 0 {
		return ErrUnsupported
	}

	_, err := p.backend.write(ctx, set)

	return err
}

// Clear empties the system clipboard.
func (p *SystemProvider) Clear(ctx context.Context) error { return p.backend.clear(ctx) }

// changeCounter is a process-local change counter for systems without a
// native one. It advances on every write and clear this process makes.
type changeCounter struct {
	count atomic.Uint64
}

// changeCount returns the number of local changes.
func (c *changeCounter) changeCount() uint64 { return c.count.Load() }

// bump records one local change.
func (c *changeCounter) bump() { c.count.Add(1) }

// representationOf turns a backend format key into a representation. A key
// with the "web " prefix is a custom format.
func representationOf(format string) coreclip.Representation {
	if mime, ok := coreclip.ParseCustomType(format); ok {
		return coreclip.Representation{MIME: strings.ToLower(mime), IsCustom: true}
	}

	return coreclip.Representation{MIME: strings.ToLower(format)}
}

func dedupeStrings(in []string) []string {
	var out []string
	for _, s := range in {
		if s == "" || slices.Contains(out, s) {
			continue
		}
		out = append(out, s)
	}
	return out
}
