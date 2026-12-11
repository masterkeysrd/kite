//go:build js && wasm

package web

import (
	"errors"
	"fmt"
	"sync"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/handle"
	"github.com/masterkeysrd/kite/internal/gfx/present"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/internal/gpu/webgl"
)

var errNoCanvas = errors.New("webgl: no canvas surface opened yet")

// webglDriver is the shared driver of a browser app. A WebGL context belongs
// to one canvas, so the driver exists only once the first surface opens; that
// first canvas's context is both the shared driver and its own surface.
type webglDriver struct {
	mu     sync.Mutex
	first  *webgl.Driver
	closed bool
}

var _ gpu.Driver = (*webglDriver)(nil)

func (d *webglDriver) UploadAtlas(uploads []backend.TextureUpload) error {
	d.mu.Lock()
	first := d.first
	d.mu.Unlock()
	if first == nil {
		return errNoCanvas
	}
	return first.UploadAtlas(uploads)
}

func (d *webglDriver) Close() error {
	d.mu.Lock()
	first := d.first
	d.closed = true
	d.mu.Unlock()
	if first == nil {
		return nil
	}
	return first.Close()
}

func (d *webglDriver) openSurface(win backend.Window) (gpu.Surface, error) {
	ns, err := present.NativeSurface(win)
	if err != nil {
		return nil, err
	}
	canvas, ok := ns.(handle.Canvas)
	if !ok {
		return nil, fmt.Errorf("gfx: window surface %T is not a canvas", ns)
	}
	drv, err := webgl.NewCanvasDriverOptions(
		canvas.Element,
		webgl.CanvasDriverOptions{Transparent: present.WindowHasAlpha(win)},
	)
	if err != nil {
		return nil, err
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.first == nil && !d.closed {
		d.first = drv
	}
	return drv, nil
}

// openGPU returns the WebGL driver and the function that opens one canvas
// surface per window.
func openGPU() (gpu.Driver, func(backend.Window) (gpu.Surface, error)) {
	drv := &webglDriver{}
	return drv, drv.openSurface
}
