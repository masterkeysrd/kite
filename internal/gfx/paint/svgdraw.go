package paint

import (
	"fmt"
	"slices"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/svg"
)

type svgScope struct {
	layer backend.LayerID
	clip  backend.ClipID
	part  int
}

type svgWriter struct {
	*svg.Writer
	textures map[backend.TextureID]backend.TextureData
	ids      map[textureKey]string
	path     svg.PathData
	open     []svgScope
	seq      int
}

// SVG serializes a read-only list and its texture definitions on the caller's goroutine.
func SVG(frame *backend.DisplayList, textures map[backend.TextureID]backend.TextureData) string {
	if frame == nil {
		return ""
	}
	viewport, _ := frame.Viewport()
	w := svgWriter{
		Writer: svg.NewWriter(svg.Options{
			Width:      float64(viewport.Width),
			Height:     float64(viewport.Height),
			Standalone: true,
		}),
		textures: textures,
		ids:      make(map[textureKey]string),
	}

	var shadows, images int
	for cmd := range frame.Items() {
		w.enter(frame, cmd)
		switch cmd.Kind() {
		case backend.ItemRect:
			w.quad(cmd.Rect())
		case backend.ItemShadow:
			w.shadow(cmd.Shadow(), shadows)
			shadows++
		case backend.ItemGlyphs:
			for _, glyph := range cmd.Glyphs() {
				w.texture(glyph.Texture, glyph.Bounds, glyph.Color, 1)
			}
		case backend.ItemImage:
			w.drawImage(cmd.Image(), images)
			images++
		}
	}
	w.closeScopes(0)
	return w.String()
}

func (w *svgWriter) wanted(frame *backend.DisplayList, cmd backend.Item) []svgScope {
	var want []svgScope
	for layer := cmd.Layer(); layer != backend.NoLayer; {
		want = append(want, svgScope{layer: layer})
		_, layer, _ = frame.LayerInfo(layer)
	}
	slices.Reverse(want)
	if clip := cmd.Clip(); clip != backend.NoClip {
		want = append(want, svgScope{clip: clip})
		for i := len(slices.Collect(frame.RoundedClips(clip))); i > 0; i-- {
			want = append(want, svgScope{clip: clip, part: i})
		}
	}
	return want
}

func (w *svgWriter) closeScopes(keep int) {
	for len(w.open) > keep {
		w.End()
		w.open = w.open[:len(w.open)-1]
	}
}

func (w *svgWriter) enter(frame *backend.DisplayList, cmd backend.Item) {
	want := w.wanted(frame, cmd)
	keep := 0
	for keep < len(w.open) && keep < len(want) && w.open[keep] == want[keep] {
		keep++
	}
	w.closeScopes(keep)
	for _, scope := range want[keep:] {
		w.openScope(frame, scope)
		w.open = append(w.open, scope)
	}
}

func (w *svgWriter) openScope(frame *backend.DisplayList, scope svgScope) {
	if scope.layer != backend.NoLayer {
		opts, _, _ := frame.LayerInfo(scope.layer)
		w.Group(svg.Attrs{Opacity: float64(1 - opts.Transparency)})
		return
	}

	w.seq++
	id := fmt.Sprintf("clip%d", w.seq)
	if scope.part == 0 {
		w.clip(id, frame.ClipBounds(scope.clip), backend.CornerRadii{})
		return
	}
	shape := slices.Collect(frame.RoundedClips(scope.clip))[scope.part-1]
	w.clip(id, shape.Bounds, shape.Radii)
}

func (w *svgWriter) drawImage(img backend.Image, index int) {
	if !img.CornerRadii.IsZero() {
		w.clip(fmt.Sprintf("imageClip%d", index), img.Bounds, img.CornerRadii)
		defer w.End()
	}
	w.texture(img.Texture, img.Bounds, img.Tint, 1-img.Transparency)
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
