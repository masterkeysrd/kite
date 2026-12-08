// Package d3d11 renders ordered 2D GPU scenes using Windows Direct3D 11 and
// the DXGI flip-model presentation path.
//
// The package uses pure-Go Win32 DLL loading and COM vtable dispatch via
// syscall.SyscallN (CGO_ENABLED=0) for both windows/amd64 and windows/arm64.
// HLSL shaders are embedded from shaders.hlsl and compiled at driver
// initialization via the inbox d3dcompiler_47.dll. On non-Windows targets,
// constructors and Driver/Surface methods return ErrUnsupported.
package d3d11

import (
	_ "embed"
	"errors"

	"github.com/masterkeysrd/kite/internal/gpu"
)

// ErrUnsupported is returned on platforms where Direct3D 11 is unavailable.
var ErrUnsupported = errors.New("d3d11: unsupported platform")

//go:embed shaders.hlsl
var shaderSource string

type batchUniform struct {
	FirstInstance uint32
	Padding       [3]uint32
}

var (
	_ gpu.Driver  = (*Driver)(nil)
	_ gpu.Surface = (*Surface)(nil)
)
