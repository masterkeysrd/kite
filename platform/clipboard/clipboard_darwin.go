//go:build darwin

package clipboard

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"slices"
	"sync"

	coreclip "github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	"golang.org/x/image/tiff"
)

type darwinBackend struct {
	pasteboard func() appkit.Pasteboard
}

var _ platformBackend = (*darwinBackend)(nil)

func newPlatformBackend() platformBackend {
	return &darwinBackend{}
}

func (b *darwinBackend) board() appkit.Pasteboard {
	if b.pasteboard != nil {
		return b.pasteboard()
	}
	return appkit.GeneralPasteboard()
}

// tiffUTI is the pasteboard type read as a fallback for image/png.
const tiffUTI = "public.tiff"

// mimeToUTI maps the well-known formats to their pasteboard types. Other
// MIME types are never handed to AppKit.
var mimeToUTI = map[string]string{
	"text/plain":    "public.utf8-plain-text",
	"text/html":     "public.html",
	"image/png":     "public.png",
	"text/uri-list": "public.file-url",
	"image/svg+xml": "public.svg-image",
}

// utiToMIME maps pasteboard types, including legacy aliases, to MIME types.
var utiToMIME = func() map[string]string {
	m := map[string]string{"NSStringPboardType": "text/plain", "Apple HTML pasteboard": "text/html"}
	for mime, uti := range mimeToUTI {
		m[uti] = mime
	}
	return m
}()

// darwinType returns the pasteboard type of a well-known MIME type.
func darwinType(mime string) (string, error) {
	if uti, ok := mimeToUTI[mime]; ok {
		return uti, nil
	}

	return "", ErrUnsupported
}

func (b *darwinBackend) changeCount() uint64 {
	defer foundation.LockThreadWithPool()()

	return uint64(b.board().ChangeCount())
}

func (b *darwinBackend) clear(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	pasteboardAccess.Lock()
	defer pasteboardAccess.Unlock()
	defer foundation.LockThreadWithPool()()
	b.board().ClearContents()

	return nil
}

// listFormats reports the well-known formats on the pasteboard and each
// "web " custom format named by its format map. It reads no custom slot.
func (b *darwinBackend) listFormats(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	pasteboardAccess.RLock()
	defer pasteboardAccess.RUnlock()
	defer foundation.LockThreadWithPool()()

	pb := b.board()
	types := pb.Types()
	formats := mapDarwinUTIs(types)

	for _, entry := range darwinCustomEntries(pb, types) {
		formats = append(formats, coreclip.CustomType(entry.mime))
	}

	return formats, nil
}

// mapDarwinUTIs maps pasteboard types to the well-known MIME types. A
// pasteboard with TIFF but no PNG also offers image/png.
func mapDarwinUTIs(utis []string) []string {
	var formats []string
	for _, uti := range utis {
		if mime, ok := utiToMIME[uti]; ok {
			formats = append(formats, mime)
		}
	}

	if slices.Contains(utis, tiffUTI) {
		formats = append(formats, "image/png")
	}

	return dedupeStrings(formats)
}

// darwinCustomEntries decodes the custom format map of the pasteboard. Only
// entries whose slot type is on the pasteboard are returned.
func darwinCustomEntries(pb appkit.Pasteboard, types []string) []customEntry {
	if !slices.Contains(types, darwinCustomFormats.mapName) {
		return nil
	}

	raw, ok := pb.DataForType(darwinCustomFormats.mapName)
	if !ok {
		return nil
	}

	var entries []customEntry
	for _, entry := range darwinCustomFormats.parseMap(raw) {
		if slices.Contains(types, entry.slot) {
			entries = append(entries, entry)
		}
	}

	return entries
}

func (b *darwinBackend) read(ctx context.Context, mime string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	pasteboardAccess.RLock()
	defer pasteboardAccess.RUnlock()
	defer foundation.LockThreadWithPool()()

	pb := b.board()
	if custom, ok := coreclip.ParseCustomType(mime); ok {
		return readDarwinCustom(pb, custom)
	}

	uti, err := darwinType(mime)
	if err != nil {
		return nil, err
	}

	if mime == "text/plain" {
		if text, ok := pb.StringForType(uti); ok {
			return []byte(text), nil
		}
	}

	if data, ok := pb.DataForType(uti); ok {
		return data, nil
	}

	if mime != "image/png" {
		return nil, errNotPresent
	}

	return readDarwinTIFFAsPNG(pb)
}

// readDarwinCustom reads the slot the format map assigns to a custom MIME.
func readDarwinCustom(pb appkit.Pasteboard, mime string) ([]byte, error) {
	types := pb.Types()

	slot, ok := slotFor(darwinCustomEntries(pb, types), mime)
	if !ok {
		return nil, errNotPresent
	}

	data, ok := pb.DataForType(slot)
	if !ok {
		return nil, errNotPresent
	}

	return data, nil
}

// readDarwinTIFFAsPNG converts the TIFF on the pasteboard to PNG.
func readDarwinTIFFAsPNG(pb appkit.Pasteboard) ([]byte, error) {
	data, ok := pb.DataForType(tiffUTI)
	if !ok {
		return nil, errNotPresent
	}

	img, err := tiff.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("clipboard: decode TIFF: %w", err)
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, fmt.Errorf("clipboard: encode PNG: %w", err)
	}

	return buf.Bytes(), nil
}

var pasteboardAccess sync.RWMutex

// write replaces the pasteboard with the well-known formats of item and its
// custom formats in one clearContents. Other MIME types are unsupported.
func (b *darwinBackend) write(ctx context.Context, item payloads) ([]string, error) {
	pasteboardAccess.Lock()
	defer pasteboardAccess.Unlock()
	defer foundation.LockThreadWithPool()()

	custom := darwinCustomFormats.buildWrite(item)

	var pb appkit.Pasteboard
	r := replacement{
		open: func(commit func() error) error {
			pb = b.board()

			return commit()
		},
		empty: func() error {
			pb.ClearContents()

			return nil
		},
		prepare: func(name string, data []byte) (func() error, error) {
			return prepareDarwinFormat(&pb, name, data)
		},
	}

	payload := darwinCustomFormats.writePayloads(item, custom, isWellKnownDarwin)

	written, err := r.write(ctx, payload)
	if err != nil {
		return nil, err
	}

	return darwinCustomFormats.keptFormats(written, custom, isWellKnownDarwin), nil
}

// isWellKnownDarwin reports whether mime has a pasteboard type of its own.
func isWellKnownDarwin(mime string) bool {
	_, ok := mimeToUTI[mime]

	return ok
}

// prepareDarwinFormat returns the setter of a well-known format or of a raw
// custom map or slot type. pb is read when the setter runs.
func prepareDarwinFormat(
	pb *appkit.Pasteboard,
	name string,
	data []byte,
) (func() error, error) {
	if uti, ok := mimeToUTI[name]; ok {
		return func() error { return setDarwinFormat(*pb, name, uti, data) }, nil
	}

	if !darwinCustomFormats.isName(name) {
		return nil, ErrUnsupported
	}

	return func() error { return setDarwinFormat(*pb, name, name, data) }, nil
}

// setDarwinFormat stores data under a pasteboard type. text/plain goes
// through the string API so AppKit sees real text.
func setDarwinFormat(pb appkit.Pasteboard, mime, uti string, data []byte) error {
	var ok bool
	if mime == "text/plain" {
		ok = pb.SetStringForType(string(data), uti)
	} else {
		ok = pb.SetDataForType(data, uti)
	}

	if !ok {
		return fmt.Errorf("clipboard: failed to write %s", mime)
	}

	return nil
}
