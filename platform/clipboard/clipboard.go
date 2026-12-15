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
	listFormats(ctx context.Context) ([]string, error)
	read(ctx context.Context, mime string) ([]byte, error)
	write(ctx context.Context, mime string, data []byte) error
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
func (c *SystemClipboard) WriteText(ctx context.Context, text string) *promise.Promise[promise.None] {
	return c.Write(ctx, "text/plain", []byte(text))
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

// Write stores data for the given MIME type into the OS clipboard.
func (c *SystemClipboard) Write(ctx context.Context, mime string, data []byte) *promise.Promise[promise.None] {
	return promise.New(ctx, func(ctx context.Context) (promise.None, error) {
		return promise.None{}, c.backend.write(ctx, mime, data)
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
