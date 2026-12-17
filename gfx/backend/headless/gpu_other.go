//go:build !darwin && !windows && !linux

package headless

import (
	"errors"
	"github.com/masterkeysrd/kite/internal/gfx/present"
	"github.com/masterkeysrd/kite/internal/gpu"
)

func openGPU() (gpu.Driver, present.OpenTarget, error) {
	return nil, nil, errors.New("headless: offscreen GPU unavailable")
}
