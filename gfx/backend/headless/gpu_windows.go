package headless

import (
	"github.com/masterkeysrd/kite/internal/gfx/present"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/d3d11"
)

var _ present.Readable = (*d3d11.Surface)(nil)

func openGPU() (gpu.Driver, present.OpenTarget, error) {
	d, err := d3d11.NewDriver()
	if err != nil {
		return nil, nil, err
	}

	return d, func(w, h int, scale float32) (present.Readable, error) {
		return d.NewOffscreenSurface(w, h, scale)
	}, nil
}
