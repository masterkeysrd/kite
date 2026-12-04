package webgl

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/gpu"
)

const (
	KindQuad float32 = iota
	KindShadow
	KindGlyph
	KindImage
)

type Instance struct {
	Bounds      [4]float32
	Box         [4]float32
	Color       [4]float32
	BorderColor [4]float32

	BorderWidths [4]float32
	Radii        [4]float32
	ClipBounds   [4]float32
	ClipRadii    [4]float32

	UV        [4]float32
	Shadow    [4]float32
	Kind      float32
	GlyphSize [2]float32
	_         float32
}

type DrawBatch struct {
	First    int
	Count    int
	Format   gpu.TextureFormat
	Page     uint16
	Textured bool
}

type Batcher struct {
	Instances []Instance
	Batches   []DrawBatch
	clips     []gpu.Clip
}

func rect(r geom.Rect) [4]float32 {
	return [4]float32{r.Origin.X, r.Origin.Y, r.Size.Width, r.Size.Height}
}

func color(c gpu.Color) [4]float32 {
	return [4]float32{c.R, c.G, c.B, c.A}
}

func radii(r gpu.CornerRadii) [4]float32 {
	return [4]float32{r.TopLeft, r.TopRight, r.BottomRight, r.BottomLeft}
}

func (b *Batcher) add(i Instance, clip gpu.Clip, texture *gpu.AtlasRegion) {
	n := len(b.Batches)
	needsBatch := n == 0
	if !needsBatch && texture != nil {
		last := b.Batches[n-1]
		differentPage := texture.Format != last.Format || texture.Page != last.Page
		needsBatch = last.Textured && differentPage
	}
	if needsBatch {
		b.Batches = append(b.Batches, DrawBatch{First: len(b.Instances)})
	}
	batch := &b.Batches[len(b.Batches)-1]
	if texture != nil {
		batch.Textured = true
		batch.Format = texture.Format
		batch.Page = texture.Page
		i.UV = rect(texture.UV)
	}
	i.ClipBounds = rect(clip.Bounds)
	i.ClipRadii = radii(clip.Radii)
	batch.Count++
	b.Instances = append(b.Instances, i)
}

func (b *Batcher) Build(s *gpu.Scene) []DrawBatch {
	b.Instances = b.Instances[:0]
	b.Batches = b.Batches[:0]
	b.clips = append(b.clips[:0], gpu.Clip{Bounds: geom.Rect{Size: s.Viewport()}})
	for _, cmd := range s.Commands() {
		clip := b.clips[len(b.clips)-1]
		switch cmd.Kind {
		case gpu.CmdPushClip:
			b.clips = append(b.clips, s.Clips()[cmd.Index])
		case gpu.CmdPopClip:
			b.clips = b.clips[:len(b.clips)-1]
		case gpu.CmdQuad:
			q := s.Quads()[cmd.Index]
			w := q.BorderWidths
			b.add(Instance{
				Kind:         KindQuad,
				Bounds:       rect(q.Bounds),
				Box:          rect(q.Bounds),
				Color:        color(q.Background),
				BorderColor:  color(q.BorderColor),
				BorderWidths: [4]float32{w.Top, w.Right, w.Bottom, w.Left},
				Radii:        radii(q.CornerRadii),
			}, clip, nil)
		case gpu.CmdShadow:
			q := s.Shadows()[cmd.Index]
			blur := max(q.BlurRadius, 0)
			pad := q.SpreadRadius + 3*blur
			bounds := rect(q.Bounds)
			bounds[0] += q.Offset.X - pad
			bounds[1] += q.Offset.Y - pad
			bounds[2] += 2 * pad
			bounds[3] += 2 * pad
			b.add(Instance{
				Kind:   KindShadow,
				Bounds: bounds,
				Box:    rect(q.Bounds),
				Shadow: [4]float32{q.Offset.X, q.Offset.Y, blur, q.SpreadRadius},
				Radii:  radii(q.CornerRadii),
				Color:  color(q.Color),
			}, clip, nil)
		case gpu.CmdGlyphs:
			for _, g := range s.Glyphs()[cmd.Index : cmd.Index+cmd.Count] {
				i := Instance{
					Kind:      KindGlyph,
					Bounds:    rect(g.Bounds),
					Box:       rect(g.Bounds),
					Color:     color(g.Color),
					GlyphSize: [2]float32{float32(g.Region.Width), float32(g.Region.Height)},
				}
				if g.IsColor {
					i.Kind = KindImage
					i.Color = [4]float32{1, 1, 1, g.Color.A}
				}
				b.add(i, clip, &g.Region)
			}
		case gpu.CmdImage:
			q := s.Images()[cmd.Index]
			tint := color(q.Tint)
			tint[3] *= q.Opacity
			b.add(Instance{
				Kind:   KindImage,
				Bounds: rect(q.Bounds),
				Box:    rect(q.Bounds),
				Color:  tint,
				Radii:  radii(q.CornerRadii),
			}, clip, &q.Region)
		}
	}
	return b.Batches
}
