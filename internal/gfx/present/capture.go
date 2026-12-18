package present

import (
	"image"
	"math"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// Readable is a renderer-owned texture target, never a native swapchain.
type Readable interface {
	gpu.Surface
	// ReadRGBA copies the completed frame on the GPU goroutine into tightly packed RGBA.
	ReadRGBA([]byte) error
}

// OpenTarget creates a private texture on the renderer at a physical size and scale.
type OpenTarget func(int, int, float32) (Readable, error)

// Capture schedules an isolated draw on the GPU goroutine from any goroutine.
func (r *Renderer) Capture(req backend.CaptureRequest, open OpenTarget) {
	if !r.enqueue(func() {
		pixels, err := r.readback(req.List, open)
		req.Done(pixels, err)
	}) {
		req.Done(nil, errRendererClosed)
	}
}

func (r *Renderer) readback(list *backend.DisplayList, open OpenTarget) (*image.RGBA, error) {
	vp, scale := list.Viewport()
	width := int(math.Ceil(float64(vp.Width * scale)))
	height := int(math.Ceil(float64(vp.Height * scale)))
	s, err := open(width, height, scale)
	if err != nil {
		return nil, err
	}
	defer s.Close()
	r.atlas.Apply(list)
	if err := r.atlas.Upload(r.drv); err != nil {
		return nil, err
	}
	frame, err := s.Draw(list)
	if err != nil {
		return nil, err
	}
	if err := frame.Present(); err != nil {
		return nil, err
	}
	pixels := image.NewRGBA(image.Rect(0, 0, width, height))
	if err := s.ReadRGBA(pixels.Pix); err != nil {
		return nil, err
	}

	return pixels, nil
}
