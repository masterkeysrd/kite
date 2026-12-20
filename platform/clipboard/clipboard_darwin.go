//go:build darwin

package clipboard

import (
	"bytes"
	"context"
	"fmt"
	"image/png"
	"slices"
	"strings"
	"sync"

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

var mimeToUTI = map[string]string{
	"text/plain":    "public.utf8-plain-text",
	"text/html":     "public.html",
	"image/png":     "public.png",
	"image/jpeg":    "public.jpeg",
	"image/gif":     "com.compuserve.gif",
	"image/webp":    "org.webmproject.webp",
	"image/tiff":    "public.tiff",
	"text/uri-list": "public.file-url",
}

var utiToMIME = func() map[string]string {
	m := map[string]string{"NSStringPboardType": "text/plain", "Apple HTML pasteboard": "text/html"}
	for mime, uti := range mimeToUTI {
		m[uti] = mime
	}
	return m
}()

func darwinType(mime string) string {
	if uti, ok := mimeToUTI[mime]; ok {
		return uti
	}
	return mime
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

func (b *darwinBackend) listFormats(ctx context.Context) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	pasteboardAccess.RLock()
	defer pasteboardAccess.RUnlock()
	defer foundation.LockThreadWithPool()()
	return mapDarwinUTIs(b.board().Types()), nil
}

func mapDarwinUTIs(utis []string) []string {
	var formats []string
	for _, uti := range utis {
		if mime, ok := utiToMIME[uti]; ok {
			formats = append(formats, mime)
		} else if strings.Contains(uti, "/") {
			formats = append(formats, uti)
		}
	}
	if slices.Contains(formats, "image/tiff") {
		formats = append(formats, "image/png")
	}
	return dedupeStrings(formats)
}

func (b *darwinBackend) read(ctx context.Context, mime string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	pasteboardAccess.RLock()
	defer pasteboardAccess.RUnlock()
	defer foundation.LockThreadWithPool()()
	pb := b.board()
	uti := darwinType(mime)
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
	data, ok := pb.DataForType("public.tiff")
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

func (b *darwinBackend) write(ctx context.Context, item payloads) ([]string, error) {
	pasteboardAccess.Lock()
	defer pasteboardAccess.Unlock()
	defer foundation.LockThreadWithPool()()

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
		prepare: func(mime string, data []byte) (func() error, error) {
			if !strings.Contains(mime, "/") {
				return nil, ErrUnsupported
			}

			return func() error { return setDarwinFormat(pb, mime, data) }, nil
		},
	}

	return r.write(ctx, item)
}

func setDarwinFormat(pb appkit.Pasteboard, mime string, data []byte) error {
	uti := darwinType(mime)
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
