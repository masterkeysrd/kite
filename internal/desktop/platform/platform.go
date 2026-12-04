package platform

import (
	"errors"

	"github.com/masterkeysrd/kite/internal/desktop/platform/contract"
)

var ErrUnsupportedPlatform = errors.New(
	"desktop/platform: native windowing not yet implemented on this OS",
)

type WindowOptions = contract.WindowOptions
type Handler = contract.Handler
type Window = contract.Window

func DefaultWindowOptions() WindowOptions {
	return contract.DefaultWindowOptions()
}

func OpenWindow(opts WindowOptions) (Window, error) {
	return openWindow(opts)
}
