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
// window; DXGI allows presenting from another thread as long as the thread
// that owns the window does not call into the same swap chain at the same
// time, and the main thread does not. The win32 platform keeps posting to the
// window's inbox from inside its modal move and resize loops, so frames keep
// being drawn while it runs. These statements come from the Direct3D and
// DXGI documentation and the code, not from a run: the sandbox the change was
// made in has no Windows GPU.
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
