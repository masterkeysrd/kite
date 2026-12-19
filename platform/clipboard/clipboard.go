package clipboard

import (
	"context"
	"errors"
	"slices"

	coreclip "github.com/masterkeysrd/kite/core/clipboard"
	"github.com/masterkeysrd/kite/core/promise"
)

// ErrUnsupported is returned when the current platform or clipboard tool does
// not support the requested operation or MIME type.
var ErrUnsupported = errors.New("clipboard: unsupported platform or format")

type Clipboard = coreclip.Clipboard

type platformBackend interface {
	// listFormats queries available types on a worker and returns them or an error.
	listFormats(ctx context.Context) ([]string, error)
	// read retrieves one representation on a worker or returns a read error.
	read(ctx context.Context, mime string) ([]byte, error)
	// write replaces the item on a worker and reports the sorted MIME types
	// stored, or an error if the provider accepted none.
	write(ctx context.Context, item coreclip.Item) ([]string, error)
}

// SystemClipboard implements [Clipboard] using the host OS
// clipboard, supporting multiple MIME types (e.g. "text/plain", "text/html",
// "image/png", "text/uri-list").
type SystemClipboard struct {
	backend platformBackend
}

var _ Clipboard = (*SystemClipboard)(nil)

// New creates a new [SystemClipboard] backed by the current operating system's
// native clipboard utilities.
func New() *SystemClipboard {
	return &SystemClipboard{backend: newPlatformBackend()}
}

// ReadText returns the current "text/plain" content from the OS clipboard.
func (c *SystemClipboard) ReadText(ctx context.Context) *promise.Promise[string] {
	return promise.New(ctx, func(ctx context.Context) (string, error) {
		data, err := c.backend.read(ctx, "text/plain")
		if err != nil {
			return "", err
		}
		return string(data), nil
	})
}

// WriteText stores plain text into the OS clipboard.
func (c *SystemClipboard) WriteText(ctx context.Context, text string) *promise.Void {
	return promise.New(ctx, func(ctx context.Context) (promise.None, error) {
		_, err := c.backend.write(ctx, coreclip.Item{"text/plain": []byte(text)})

		return promise.None{}, err
	})
}

// ListFormats returns the deduplicated list of MIME types currently available
// on the OS clipboard.
func (c *SystemClipboard) ListFormats(ctx context.Context) *promise.Promise[[]string] {
	return promise.New(ctx, func(ctx context.Context) ([]string, error) {
		formats, err := c.backend.listFormats(ctx)
		if err != nil {
			return nil, err
		}
		return dedupeStrings(formats), nil
	})
}

// Read retrieves the payload for the given MIME type from the OS clipboard.
func (c *SystemClipboard) Read(ctx context.Context, mime string) *promise.Promise[[]byte] {
	return promise.New(ctx, func(ctx context.Context) ([]byte, error) {
		return c.backend.read(ctx, mime)
	})
}

// Write replaces the OS clipboard with one item and reports its kept formats.
func (c *SystemClipboard) Write(
	ctx context.Context,
	item coreclip.Item,
) *promise.Promise[[]string] {
	snapshot := item.Clone()

	return promise.New(ctx, func(ctx context.Context) ([]string, error) {
		return c.backend.write(ctx, snapshot)
	})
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
