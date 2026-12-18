package gputest

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// Frames feeds a GPU driver and one of its surfaces from the frame calls of an
// engine: texture uploads go to the driver and each finished frame is rendered
// to the surface. It lets tests draw offscreen through real drivers.
type Frames struct {
	atlas   *gpu.DeviceAtlas
	driver  gpu.Driver
	surface gpu.Surface
	list    *backend.DisplayList
}

// NewFrames returns Frames that upload to driver and render to surface.
func NewFrames(driver gpu.Driver, surface gpu.Surface) *Frames {
	return &Frames{
		atlas: gpu.NewDeviceAtlas(2048), driver: driver,
		surface: surface, list: backend.NewDisplayList(),
	}
}

// BeginFrame hands out the emptied display list.
func (f *Frames) BeginFrame() backend.Surface {
	f.list.Reset()
	return f.list
}

// SetViewport sizes the frames handed out by BeginFrame.
func (f *Frames) SetViewport(size geom.Size, scale float32) {
	f.list.SetViewport(size, scale)
}

// EndFrame renders the display list to the surface.
func (f *Frames) EndFrame() error {
	return f.Record(f.list)
}

// Record renders the borrowed list synchronously on the caller's goroutine.
func (f *Frames) Record(list *backend.DisplayList) error {
	f.atlas.Apply(list)
	if err := f.atlas.Upload(f.driver); err != nil {
		return err
	}

	return DrawAndPresent(f.surface, list)
}

// DrawAndPresent completes both phases on the caller's goroutine.
func DrawAndPresent(s gpu.Surface, list *backend.DisplayList) error {
	f, err := s.Draw(list)
	if err != nil {
		return err
	}
	return f.Present()
}
