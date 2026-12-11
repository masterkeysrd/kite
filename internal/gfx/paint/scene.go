package paint

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// Scene binds the painter to the frame it draws: the backend surface of the
// current frame, and the viewport and scale the engine laid the document out
// for. The painter reads both before it has a surface, so they live here and
// not on the frame. Without a surface bound by [Scene.Begin] the painter draws
// into a private list that is discarded.
type Scene struct {
	surf     backend.Surface
	sink     *backend.DisplayList
	viewport geom.Size
	scale    float32
}

func newScene() *Scene { return &Scene{scale: 1} }

// Begin binds the surface of the next frame. The surface must not be used by
// anyone else until the frame ends.
func (s *Scene) Begin(surf backend.Surface) { s.surf = surf }

// End releases the surface.
func (s *Scene) End() { s.surf = nil }

// SetViewport sets the drawable size in logical points and the factor that
// converts points to device pixels. A non-positive factor is treated as 1.
func (s *Scene) SetViewport(size geom.Size, scale float32) {
	if scale <= 0 {
		scale = 1
	}
	s.viewport, s.scale = size, scale
}

// Viewport returns the drawable size in logical points.
func (s *Scene) Viewport() geom.Size { return s.viewport }

// ScaleFactor returns the device pixels per logical point.
func (s *Scene) ScaleFactor() float32 { return s.scale }

func (s *Scene) surface() backend.Surface {
	if s.surf != nil {
		return s.surf
	}
	if s.sink == nil {
		s.sink = backend.NewDisplayList()
	}
	s.sink.Reset()
	s.sink.SetViewport(s.viewport, s.scale)
	return s.sink
}
