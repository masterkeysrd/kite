//go:build linux

package open

import (
	"context"

	"github.com/masterkeysrd/kite/internal/xdg"
)

func openURL(ctx context.Context, rawURL string) error {
	return xdg.Open(ctx, rawURL)
}

func openPath(ctx context.Context, absolutePath string) error {
	return xdg.Open(ctx, xdg.FileURI(absolutePath))
}

func reveal(ctx context.Context, absolutePath string) error {
	return xdg.Reveal(ctx, absolutePath)
}
