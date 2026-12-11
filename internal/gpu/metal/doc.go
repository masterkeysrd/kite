// Package metal renders ordered 2D GPU scenes using macOS Metal.
package metal

import (
	"errors"
	"github.com/masterkeysrd/kite/gfx/gpu"
)

var (
	ErrUnsupported               = errors.New("metal: unsupported platform")
	ErrNoMetalDevice             = errors.New("metal: no Metal device available")
	_                gpu.Driver  = (*Driver)(nil)
	_                gpu.Surface = (*Surface)(nil)
)
