//go:build !darwin && !windows && !linux && !(js && wasm)

package open

import "context"

func openURL(context.Context, string) error {
	return ErrUnsupported
}

func openPath(context.Context, string) error {
	return ErrUnsupported
}

func reveal(context.Context, string) error {
	return ErrUnsupported
}
