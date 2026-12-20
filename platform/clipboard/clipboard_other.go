//go:build !darwin && !linux && !windows && !(js && wasm)

package clipboard

import "context"

type otherBackend struct{ changeCounter }

func newPlatformBackend() platformBackend {
	return &otherBackend{}
}

func (b *otherBackend) listFormats(_ context.Context) ([]string, error) {
	return nil, ErrUnsupported
}

func (b *otherBackend) read(_ context.Context, _ string) ([]byte, error) {
	return nil, ErrUnsupported
}

func (b *otherBackend) write(context.Context, payloads) ([]string, error) {
	return nil, ErrUnsupported
}

func (b *otherBackend) clear(context.Context) error {
	return ErrUnsupported
}
