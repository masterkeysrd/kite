//go:build !darwin && !windows && !(linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64))

package skyglow

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/present"
)

func openApp(appOptions, *present.Renderer) (platformApp, error) {
	return nil, ErrUnsupportedPlatform
}

func traitsFor(backend.Environment) backend.Traits {
	return traitsForUnknown()
}

func supportedDrivers() []backend.GPUDriver { return nil }
