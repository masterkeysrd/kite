package gfxtest

import (
	"fmt"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/svg"
)

type svgWriter struct {
	*svg.Writer
	textures map[texelOrigin]backend.TextureUpload
	ids      map[textureKey]string
	path     svg.PathData
}

// DumpSVG converts the last recorded frame to SVG, embedding atlas textures
// so glyphs and images can be viewed without external assets.
func (r *Recorder) DumpSVG() string {
	frame := r.LastScene()
	viewport := frame.Viewport
	w := svgWriter{
		Writer: svg.NewWriter(svg.Options{
			Width:      float64(viewport.Width),
			Height:     float64(viewport.Height),
			Standalone: true,
		}),
		textures: make(map[texelOrigin]backend.TextureUpload),
		ids:      make(map[textureKey]string),
	}
	for _, upload := range r.Uploads() {
		origin := texelOrigin{upload.Page, upload.X, upload.Y}
		w.textures[origin] = upload
	}

	w.path.RoundRect(0, 0, float64(viewport.Width), float64(viewport.Height), svg.Radii{})
	w.fill(frame.ClearColor)
	for _, cmd := range frame.Commands {
		w.drawCommand(&frame, cmd)
	}
	return w.String()
}

func (w *svgWriter) drawCommand(frame *SceneSnapshot, cmd Command) {
	switch cmd.Kind {
	case DrawRect:
		w.quad(frame.Rects[cmd.Index])
	case DrawShadow:
		w.shadow(frame.Shadows[cmd.Index], cmd.Index)
	case PushClip:
		clip := frame.Clips[cmd.Index]
		w.clip(fmt.Sprintf("clip%d", cmd.Index), clip.Bounds, clip.Radii)
	case PopClip:
		w.End()
	case DrawGlyphs:
		for _, glyph := range frame.Glyphs[cmd.Index : cmd.Index+cmd.Count] {
			w.texture(glyph.Region, glyph.Bounds, glyph.Color, 1)
		}
	case DrawImage:
		w.drawImage(frame.Images[cmd.Index], cmd.Index)
	}
}

func (w *svgWriter) drawImage(img backend.Image, index int) {
	if !img.CornerRadii.IsZero() {
		w.clip(fmt.Sprintf("imageClip%d", index), img.Bounds, img.CornerRadii)
		defer w.End()
	}
	w.texture(img.Region, img.Bounds, img.Tint, img.Opacity)
}

func (w *svgWriter) roundRect(b geom.Rect, r backend.CornerRadii) {
	r = r.Clamp(min(b.Size.Width, b.Size.Height) / 2)
	w.path.RoundRect(
		float64(b.Origin.X), float64(b.Origin.Y),
		float64(b.Size.Width), float64(b.Size.Height),
		svg.Radii{
			TopLeft:     float64(r.TopLeft),
			TopRight:    float64(r.TopRight),
			BottomRight: float64(r.BottomRight),
			BottomLeft:  float64(r.BottomLeft),
		},
	)
}

func (w *svgWriter) clip(id string, bounds geom.Rect, radii backend.CornerRadii) {
	w.path.Reset()
	w.roundRect(bounds, radii)
	w.Defs()
	w.ClipPath(id)
	w.Path(w.path, svg.Attrs{})
	w.End()
	w.End()
	w.Group(svg.Attrs{ClipPath: id})
}

func (w *svgWriter) fill(c backend.Color) {
	if c.IsTransparent() {
		return
	}
	w.Path(w.path, svg.Attrs{
		Fill:        svg.RGB(channel(c.R), channel(c.G), channel(c.B)),
		FillOpacity: float64(c.A),
		EvenOdd:     true,
	})
}

func (w *svgWriter) quad(q backend.Rect) {
	w.path.Reset()
	w.roundRect(q.Bounds, q.CornerRadii)
	w.fill(q.Background)
	if q.BorderWidths.IsZero() {
		return
	}
	b := q.BorderWidths
	r := q.CornerRadii
	inner := backend.CornerRadii{
		TopLeft:     max(0, r.TopLeft-max(b.Top, b.Left)),
		TopRight:    max(0, r.TopRight-max(b.Top, b.Right)),
		BottomLeft:  max(0, r.BottomLeft-max(b.Bottom, b.Left)),
		BottomRight: max(0, r.BottomRight-max(b.Bottom, b.Right)),
	}
	w.path = append(w.path, ' ')
	w.roundRect(q.Bounds.Inset(geom.Edges(b)), inner)
	w.fill(q.BorderColor)
}

func (w *svgWriter) shadow(s backend.Shadow, index int) {
	b := s.Bounds
	spread := s.SpreadRadius
	b.Origin.X += s.Offset.X - spread
	b.Origin.Y += s.Offset.Y - spread
	b.Size.Width = max(0, b.Size.Width+2*spread)
	b.Size.Height = max(0, b.Size.Height+2*spread)
	if s.BlurRadius > 0 {
		w.beginBlur(index, b, s.BlurRadius)
		defer w.End()
	}
	w.path.Reset()
	w.roundRect(b, s.CornerRadii)
	w.fill(s.Color)
}

func (w *svgWriter) beginBlur(index int, bounds geom.Rect, radius float32) {
	pad := 2 * radius
	id := fmt.Sprintf("blur%d", index)
	w.Defs()
	w.Filter(id,
		float64(bounds.Origin.X-pad), float64(bounds.Origin.Y-pad),
		float64(bounds.Size.Width+2*pad), float64(bounds.Size.Height+2*pad),
	)
	w.Blur(float64(radius / 2))
	w.End()
	w.End()
	w.Group(svg.Attrs{Filter: id})
}
