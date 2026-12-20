//go:build windows

package clipboard

import (
	"bytes"
	"context"
	"errors"
	"strings"

	coreclip "github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/internal/win32"
)

type windowsBackend struct{}

var _ platformBackend = (*windowsBackend)(nil)

func newPlatformBackend() platformBackend {
	return &windowsBackend{}
}

// windowsWellKnown lists the formats advertised without a custom format map.
var windowsWellKnown = []string{
	"text/plain",
	"text/html",
	"image/png",
	"text/uri-list",
	"image/svg+xml",
}

// windowsFormat returns the clipboard format of a well-known MIME type. Any
// other MIME type is unsupported.
func windowsFormat(mime string) (uint32, error) {
	switch mime {
	case "text/plain":
		return win32.CFUnicodeText, nil
	case "text/html":
		return win32.RegisterClipboardFormat("HTML Format")
	case "image/png":
		return win32.RegisterClipboardFormat("PNG")
	case "text/uri-list":
		return win32.CFHDrop, nil
	case "image/svg+xml":
		return win32.RegisterClipboardFormat("image/svg+xml")
	default:
		return 0, ErrUnsupported
	}
}

// isWellKnownWindows reports whether mime has a clipboard format of its own.
func isWellKnownWindows(mime string) bool {
	_, err := windowsFormat(mime)

	return err == nil
}

func (*windowsBackend) changeCount() uint64 {
	return uint64(win32.GetClipboardSequenceNumber())
}

func (*windowsBackend) clear(ctx context.Context) error {
	return win32.WithClipboard(true, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}

		return win32.EmptyClipboard()
	})
}

// listFormats reports the well-known formats on the clipboard and each "web "
// custom format named by its format map. It reads no custom slot.
func (*windowsBackend) listFormats(ctx context.Context) ([]string, error) {
	var formats []string

	err := win32.WithClipboard(false, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}

		for _, mime := range windowsWellKnown {
			id, err := windowsFormat(mime)
			if err != nil {
				return err
			}

			if win32.IsClipboardFormatAvailable(id) {
				formats = append(formats, mime)
			}
		}

		for _, entry := range windowsCustomEntries() {
			formats = append(formats, coreclip.CustomType(entry.mime))
		}

		return nil
	})

	return formats, err
}

// windowsCustomEntries decodes the custom format map on the open clipboard.
// Only entries whose slot format is available are returned.
func windowsCustomEntries() []customEntry {
	mapID, err := win32.RegisterClipboardFormat(windowsCustomFormats.mapName)
	if err != nil || !win32.IsClipboardFormatAvailable(mapID) {
		return nil
	}

	raw, err := win32.GetClipboardBytes(mapID)
	if err != nil {
		return nil
	}

	var entries []customEntry
	for _, entry := range windowsCustomFormats.parseMap(raw) {
		id, err := win32.RegisterClipboardFormat(entry.slot)
		if err == nil && win32.IsClipboardFormatAvailable(id) {
			entries = append(entries, entry)
		}
	}

	return entries
}

func (*windowsBackend) read(ctx context.Context, mime string) ([]byte, error) {
	custom, isCustom := coreclip.ParseCustomType(mime)

	var id uint32
	if !isCustom {
		var err error

		id, err = windowsFormat(mime)
		if err != nil {
			return nil, err
		}
	}

	var raw []byte

	err := win32.WithClipboard(false, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}

		var err error
		if isCustom {
			raw, err = readWindowsCustom(custom)
		} else {
			raw, err = readWindowsFormat(id)
		}

		return err
	})
	if err != nil {
		return nil, err
	}

	if isCustom {
		return raw, nil
	}

	return decodeWindowsFormat(mime, raw), nil
}

// readWindowsFormat reads one format of the open clipboard.
func readWindowsFormat(id uint32) ([]byte, error) {
	if !win32.IsClipboardFormatAvailable(id) {
		return nil, errNotPresent
	}

	return win32.GetClipboardBytes(id)
}

// readWindowsCustom reads the slot the format map assigns to a custom MIME.
func readWindowsCustom(mime string) ([]byte, error) {
	slot, ok := slotFor(windowsCustomEntries(), mime)
	if !ok {
		return nil, errNotPresent
	}

	id, err := win32.RegisterClipboardFormat(slot)
	if err != nil {
		return nil, err
	}

	return readWindowsFormat(id)
}

// decodeWindowsFormat converts the raw clipboard block into MIME payload bytes.
func decodeWindowsFormat(mime string, raw []byte) []byte {
	switch mime {
	case "text/plain":
		return []byte(win32.DecodeUTF16LE(raw))
	case "text/html":
		return []byte(win32.DecodeCFHTML(raw))
	case "text/uri-list":
		return []byte(strings.Join(win32.DecodeHDrop(raw), "\r\n"))
	case "image/png":
		unpadded := bytes.TrimRight(raw, "\x00")
		if bytes.HasSuffix(unpadded, []byte("IEND\xaeB\x60\x82")) {
			return unpadded
		}
	}

	return raw
}

// write replaces the clipboard with the well-known formats of item and its
// custom formats. Empty custom payloads are dropped because Windows cannot
// store an empty block.
func (*windowsBackend) write(ctx context.Context, item payloads) ([]string, error) {
	custom := windowsCustomFormats.buildWrite(withoutEmptyCustom(item))
	payload := windowsCustomFormats.writePayloads(item, custom, isWellKnownWindows)

	r := replacement{
		open:    func(commit func() error) error { return win32.WithClipboard(true, commit) },
		empty:   win32.EmptyClipboard,
		prepare: prepareWindowsFormat,
	}

	written, err := r.write(ctx, payload)
	if err != nil {
		return nil, err
	}

	return windowsCustomFormats.keptFormats(written, custom, isWellKnownWindows), nil
}

// withoutEmptyCustom returns item without custom formats that hold no bytes.
func withoutEmptyCustom(item payloads) payloads {
	out := make(payloads, len(item))

	for key, data := range item {
		if isCustomKey(key) && len(data) == 0 {
			continue
		}

		out[key] = data
	}

	return out
}

// prepareWindowsFormat returns the setter of a well-known format or of a raw
// custom map or slot format.
func prepareWindowsFormat(name string, data []byte) (func() error, error) {
	if windowsCustomFormats.isName(name) {
		return setterFor(name, data)
	}

	switch name {
	case "text/plain":
		data = win32.EncodeUTF16LE(string(normalizeWindowsCRLF(data)))
	case "text/html":
		data = win32.EncodeCFHTML(string(data))
	case "image/png":
		if len(data) == 0 {
			return nil, errors.New("clipboard: empty PNG")
		}
	case "image/svg+xml":
	default:
		return nil, ErrUnsupported
	}

	return setterFor(name, data)
}

// setterFor resolves the clipboard format of name and returns its setter.
func setterFor(name string, data []byte) (func() error, error) {
	id, err := windowsFormatOrCustom(name)
	if err != nil {
		return nil, err
	}

	return func() error { return win32.SetClipboardBytes(id, data) }, nil
}

// windowsFormatOrCustom resolves a well-known MIME type or registers a raw
// custom format name.
func windowsFormatOrCustom(name string) (uint32, error) {
	if windowsCustomFormats.isName(name) {
		return win32.RegisterClipboardFormat(name)
	}

	return windowsFormat(name)
}
