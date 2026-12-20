//go:build windows

package clipboard

import (
	"bytes"
	"context"
	"errors"
	"strings"

	"github.com/masterkeysrd/kite/internal/win32"
)

type windowsBackend struct{}

var _ platformBackend = (*windowsBackend)(nil)

func newPlatformBackend() platformBackend {
	return &windowsBackend{}
}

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
	default:
		return 0, ErrUnsupported
	}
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

func (*windowsBackend) listFormats(ctx context.Context) ([]string, error) {
	var formats []string
	err := win32.WithClipboard(false, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		for _, mime := range []string{"text/plain", "text/html", "image/png", "text/uri-list"} {
			id, err := windowsFormat(mime)
			if err != nil {
				return err
			}
			if win32.IsClipboardFormatAvailable(id) {
				formats = append(formats, mime)
			}
		}
		return nil
	})
	return formats, err
}

func (*windowsBackend) read(ctx context.Context, mime string) ([]byte, error) {
	id, err := windowsFormat(mime)
	if err != nil {
		return nil, err
	}
	var raw []byte
	err = win32.WithClipboard(false, func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !win32.IsClipboardFormatAvailable(id) {
			return errNotPresent
		}
		var err error
		raw, err = win32.GetClipboardBytes(id)
		return err
	})
	if err != nil {
		return nil, err
	}

	switch mime {
	case "text/plain":
		return []byte(win32.DecodeUTF16LE(raw)), nil
	case "text/html":
		return []byte(win32.DecodeCFHTML(raw)), nil
	case "text/uri-list":
		return []byte(strings.Join(win32.DecodeHDrop(raw), "\r\n")), nil
	case "image/png":
		unpadded := bytes.TrimRight(raw, "\x00")
		if bytes.HasSuffix(unpadded, []byte("IEND\xaeB\x60\x82")) {
			return unpadded, nil
		}
	}
	return raw, nil
}

func (*windowsBackend) write(ctx context.Context, item payloads) ([]string, error) {
	r := replacement{
		open:    func(commit func() error) error { return win32.WithClipboard(true, commit) },
		empty:   win32.EmptyClipboard,
		prepare: prepareWindowsFormat,
	}

	return r.write(ctx, item)
}

func prepareWindowsFormat(mime string, data []byte) (func() error, error) {
	switch mime {
	case "text/plain":
		data = win32.EncodeUTF16LE(string(data))
	case "text/html":
		data = win32.EncodeCFHTML(string(data))
	case "image/png":
		if len(data) == 0 {
			return nil, errors.New("clipboard: empty PNG")
		}
	default:
		return nil, ErrUnsupported
	}

	id, err := windowsFormat(mime)
	if err != nil {
		return nil, err
	}

	return func() error { return win32.SetClipboardBytes(id, data) }, nil
}
