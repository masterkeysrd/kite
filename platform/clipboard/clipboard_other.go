//go:build !darwin && !linux && !windows && !(js && wasm)

package clipboard

import (
	"context"

	coreclip "github.com/masterkeysrd/kite/core/clipboard"
)

type otherBackend struct{}

func newPlatformBackend() platformBackend {
	return &otherBackend{}
}

func (b *otherBackend) listFormats(_ context.Context) ([]string, error) {
	return nil, ErrUnsupported
}

func (b *otherBackend) read(_ context.Context, _ string) ([]byte, error) {
	return nil, ErrUnsupported
}

func (b *otherBackend) write(context.Context, coreclip.Item) ([]string, error) {
	return nil, ErrUnsupported
}
