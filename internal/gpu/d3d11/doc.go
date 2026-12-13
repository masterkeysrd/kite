// Package d3d11 renders ordered 2D GPU scenes using Windows Direct3D 11 and
// the DXGI flip-model presentation path.
//
// The package uses pure-Go Win32 DLL loading and COM vtable dispatch via
// syscall.SyscallN (CGO_ENABLED=0) for both windows/amd64 and windows/arm64.
// HLSL shaders are embedded from shaders.hlsl and compiled at driver
// initialization via the inbox d3dcompiler_47.dll. On non-Windows targets,
// constructors and Driver/Surface methods return ErrUnsupported.
//
// # Threads
//
// The driver is single-threaded. The backend's GPU goroutine
// (internal/gfx/present) is the only caller of every Driver and Surface method,
// so the immediate context, which Direct3D 11 does not make thread-safe, is
// only ever used by one goroutine. The flip-model swap chain is created for the
// window's HWND and presented by that goroutine, not the thread that owns the
// window. Only that goroutine accesses the swap chain.
// The renderer draws into the back buffer. The window calls Present and
// reports completion on the same goroutine. Frames continue during modal
// loops because the window thread keeps delivering input and resize events.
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
