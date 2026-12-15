package clipboard

import (
	"context"

	"github.com/masterkeysrd/kite/core/promise"
)

// Clipboard accepts requests from any loop and routes results to the caller's context.
type Clipboard interface {
	// ReadText requests plain text without blocking the caller.
	ReadText(ctx context.Context) *promise.Promise[string]
	// WriteText requests replacement of the clipboard with plain text.
	WriteText(ctx context.Context, text string) *promise.Promise[promise.None]
	// ListFormats requests the available MIME types.
	ListFormats(ctx context.Context) *promise.Promise[[]string]
	// Read requests the payload of one MIME type.
	Read(ctx context.Context, mime string) *promise.Promise[[]byte]
	// Write requests replacement with the supplied MIME payload.
	Write(ctx context.Context, mime string, data []byte) *promise.Promise[promise.None]
}
