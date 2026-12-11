package paint

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// Scene is the painter's view of the frame it draws: the backend surface of
// the current frame plus the viewport, scale and clip stack the painter reads
// while painting. Without a surface bound by [Scene.Begin] every draw is
// discarded.
type Scene struct {
	surf     backend.Surface
	viewport geom.Size
	scale    float32
	clear    backend.Color
	clips    []backend.Clip
}

func newScene() *Scene { return &Scene{scale: 1} }

// Begin binds the surface of the next frame and sends it the clear color. The
// surface must not be used by anyone else until the frame ends.
func (s *Scene) Begin(surf backend.Surface) {
	s.surf = surf
	s.clips = s.clips[:0]
	if surf != nil {
		surf.SetClearColor(s.clear)
	}
}

// End releases the surface.
func (s *Scene) End() {
	s.surf = nil
	s.clips = s.clips[:0]
}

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

// SetClearColor sets the color frames are cleared to.
func (s *Scene) SetClearColor(c backend.Color) {
	s.clear = c
	if s.surf != nil {
		s.surf.SetClearColor(c)
	}
}

// ClearColor returns the color frames are cleared to.
func (s *Scene) ClearColor() backend.Color { return s.clear }

// CurrentClip returns the innermost clip, already intersected with its
// parents, and whether one is active.
func (s *Scene) CurrentClip() (backend.Clip, bool) {
	if len(s.clips) == 0 {
		return backend.Clip{}, false
	}
	return s.clips[len(s.clips)-1], true
}

// PushClip implements [backend.Surface].
func (s *Scene) PushClip(bounds geom.Rect, radii backend.CornerRadii) {
	clip := backend.NewClip(bounds, radii)
	if parent, ok := s.CurrentClip(); ok {
		clip = parent.Intersect(bounds, radii)
	}
	s.clips = append(s.clips, clip)
	if s.surf != nil {
		s.surf.PushClip(bounds, radii)
	}
}

// PopClip implements [backend.Surface].
func (s *Scene) PopClip() {
	if len(s.clips) == 0 {
		return
	}
	s.clips = s.clips[:len(s.clips)-1]
	if s.surf != nil {
		s.surf.PopClip()
	}
}

// PushBlend implements [backend.Surface].
func (s *Scene) PushBlend(mode backend.BlendMode) {
	if s.surf != nil {
		s.surf.PushBlend(mode)
	}
}

// PopBlend implements [backend.Surface].
func (s *Scene) PopBlend() {
	if s.surf != nil {
		s.surf.PopBlend()
	}
}

// DrawRect implements [backend.Surface].
func (s *Scene) DrawRect(r backend.Rect) {
	if s.surf != nil {
		s.surf.DrawRect(r)
	}
}

// DrawShadow implements [backend.Surface].
func (s *Scene) DrawShadow(sh backend.Shadow) {
	if s.surf != nil {
		s.surf.DrawShadow(sh)
	}
}

// DrawGlyphs implements [backend.Surface].
func (s *Scene) DrawGlyphs(glyphs ...backend.Glyph) {
	if s.surf != nil {
		s.surf.DrawGlyphs(glyphs...)
	}
}

// DrawImage implements [backend.Surface].
func (s *Scene) DrawImage(img backend.Image) {
	if s.surf != nil {
		s.surf.DrawImage(img)
	}
}

// DrawBackdropFilter implements [backend.Surface].
func (s *Scene) DrawBackdropFilter(f backend.BackdropFilter) {
	if s.surf != nil {
		s.surf.DrawBackdropFilter(f)
	}
}
