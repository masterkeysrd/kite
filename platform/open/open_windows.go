//go:build windows

package open

import (
	"context"

	"github.com/masterkeysrd/kite/internal/win32"
)

func openURL(_ context.Context, rawURL string) error {
	return win32.ShellOpen(rawURL)
}

func openPath(_ context.Context, absolutePath string) error {
	return win32.ShellOpen(absolutePath)
}

func reveal(_ context.Context, absolutePath string) error {
	return win32.RevealInExplorer(absolutePath)
}
