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
	driver  gpu.Driver
	surface gpu.Surface
	list    *backend.DisplayList
}

// NewFrames returns Frames that upload to driver and render to surface.
func NewFrames(driver gpu.Driver, surface gpu.Surface) *Frames {
	return &Frames{driver: driver, surface: surface, list: backend.NewDisplayList()}
}

// UploadTextures applies the uploads to the driver.
func (f *Frames) UploadTextures(uploads []backend.TextureUpload) error {
	return f.driver.UploadAtlas(uploads)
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
	return DrawAndPresent(f.surface, f.list)
}

// DrawAndPresent completes both phases on the test thread.
func DrawAndPresent(s gpu.Surface, list *backend.DisplayList) error {
	f, err := s.Draw(list)
	if err != nil {
		return err
	}
	return f.Present()
}
