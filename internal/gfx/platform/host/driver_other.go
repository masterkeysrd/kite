//go:build !darwin && !windows && !(js && wasm) && !(linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64))

package host

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// openGPU reports [ErrUnsupportedPlatform]: no GPU driver exists for this OS.
func openGPU(
	backend.GPUOptions,
) (gpu.Driver, func(backend.Window) (gpu.Surface, error), error) {
	return nil, nil, ErrUnsupportedPlatform
}
