//go:build !darwin && !windows && !(linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64))

package skyglow

import (
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func openApp(appOptions) (platform.WindowSystem, error) {
	return nil, ErrUnsupportedPlatform
}

func systemDoubleClickInterval() time.Duration { return 0 }

func traitsFor(backend.Environment) backend.Traits {
	return traitsForUnknown()
}

func supportedDrivers() []backend.GPUDriver { return nil }
