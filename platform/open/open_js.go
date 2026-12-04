//go:build js && wasm

package open

import (
	"context"
	"syscall/js"
)

func openURL(ctx context.Context, rawURL string) (err error) {
	if err := ctx.Err(); err != nil {
		return err
	}

	window := js.Global().Get("window")
	if !window.Truthy() || window.Get("open").Type() != js.TypeFunction {
		return ErrUnsupported
	}

	defer func() {
		if failure := recover(); failure != nil {
			if exception, ok := failure.(js.Error); ok {
				err = exception
				return
			}
			panic(failure)
		}
	}()
	window.Call("open", rawURL, "_blank", "noopener,noreferrer")
	return nil
}

func openPath(context.Context, string) error {
	return ErrUnsupported
}

func reveal(context.Context, string) error {
	return ErrUnsupported
}
