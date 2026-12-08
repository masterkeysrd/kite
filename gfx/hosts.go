package gfx

import (
	"context"

	"github.com/masterkeysrd/kite/internal/gfx/engine"
)

// Host is where an [Engine] presents its frames and how its frame loop is
// driven. Create one with [Window], [Headless] or [Custom]. Hosts are lazy:
// constructing one has no side effects.
type Host interface {
	engine.Host
	configure(*Options)
	driver() Driver
	surface() Surface
}

type headlessHost struct {
	drv           Driver
	surf          Surface
	width, height float32
}

var _ Host = (*headlessHost)(nil)

// Headless returns a host with a w by h logical viewport that draws nowhere.
// The engine uses embedded fonts and no clipboard, so output is deterministic.
// [Engine.Run] steps frames as they are requested until its context is
// cancelled or [Engine.Close] is called.
func Headless(w, h float32) Host {
	return &headlessHost{drv: nopDriver{}, surf: nopSurface{}, width: w, height: h}
}

// Custom returns a headless host that uploads atlases to drv and presents each
// frame to surf, such as a recording driver/surface that captures frames. A nil
// drv or surf defaults to a no-op implementation.
func Custom(drv Driver, surf Surface, w, h float32) Host {
	if drv == nil {
		drv = nopDriver{}
	}
	if surf == nil {
		surf = nopSurface{}
	}
	return &headlessHost{drv: drv, surf: surf, width: w, height: h}
}

func (h *headlessHost) configure(o *Options) {
	o.Width, o.Height = h.width, h.height
}

func (h *headlessHost) driver() Driver   { return h.drv }
func (h *headlessHost) surface() Surface { return h.surf }

func (h *headlessHost) Run(ctx context.Context, eng *Engine) error {
	wake := make(chan struct{}, 1)
	eng.SetWaker(func() {
		select {
		case wake <- struct{}{}:
		default:
		}
	})
	defer eng.SetWaker(nil)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-eng.Stopping():
			return nil
		case <-wake:
			eng.StepFrame()
			if err := eng.Err(); err != nil {
				return err
			}
		}
	}
}

type nopDriver struct{}

var _ Driver = nopDriver{}

func (nopDriver) UploadAtlas([]AtlasUpload) error { return nil }
func (nopDriver) Close() error                    { return nil }

type nopSurface struct{}

var _ Surface = nopSurface{}

func (nopSurface) Resize(int, int, float32) error { return nil }
func (nopSurface) Render(*Scene) error            { return nil }
func (nopSurface) Close() error                   { return nil }
