package d3d11

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/gpu"
)

const (
	KindQuad uint32 = iota
	KindShadow
	KindGlyph
	KindImage
)

type viewportUniform struct {
	Size    [2]float32
	Scale   float32
	Padding float32
}

type batchUniform struct {
	FirstInstance uint32
	Padding       [3]uint32
}

// Instance is one drawable quad whose 16-byte aligned members match the HLSL
// StructuredBuffer<Instance> layout byte for byte (176 bytes total).
type Instance struct {
	Bounds, Box, Color, BorderColor            [4]float32
	BorderWidths, Radii, ClipBounds, ClipRadii [4]float32
	UV, Shadow                                 [4]float32
	KindAndPadding                             [4]uint32
}

// DrawBatch is a contiguous run of instances sharing one atlas page.
type DrawBatch struct {
	First, Count int
	Format       gpu.TextureFormat
	Page         uint16
	Textured     bool
}

// Batcher flattens a gpu.Scene into GPU instances and draw batches while
// reusing its backing slices for zero steady-state allocations.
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

func (b *Batcher) add(kind uint32, i Instance, clip gpu.Clip, texture *gpu.AtlasRegion) {
	i.KindAndPadding[0] = kind
	needsBatch := len(b.Batches) == 0
	if !needsBatch && texture != nil {
		last := b.Batches[len(b.Batches)-1]
		needsBatch = last.Textured && (texture.Format != last.Format || texture.Page != last.Page)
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
			b.add(KindQuad, Instance{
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
			b.add(KindShadow, Instance{
				Bounds: bounds,
				Box:    rect(q.Bounds),
				Shadow: [4]float32{q.Offset.X, q.Offset.Y, blur, q.SpreadRadius},
				Radii:  radii(q.CornerRadii),
				Color:  color(q.Color),
			}, clip, nil)
		case gpu.CmdGlyphs:
			for _, g := range s.Glyphs()[cmd.Index : cmd.Index+cmd.Count] {
				i := Instance{
					Bounds: rect(g.Bounds),
					Box:    rect(g.Bounds),
					Color:  color(g.Color),
				}
				kind := KindGlyph
				if g.IsColor {
					kind = KindImage
					i.Color = [4]float32{1, 1, 1, g.Color.A}
				}
				b.add(kind, i, clip, &g.Region)
			}
		case gpu.CmdImage:
			q := s.Images()[cmd.Index]
			tint := color(q.Tint)
			tint[3] *= q.Opacity
			b.add(KindImage, Instance{
				Bounds: rect(q.Bounds),
				Box:    rect(q.Bounds),
				Color:  tint,
				Radii:  radii(q.CornerRadii),
			}, clip, &q.Region)
		}
	}
	return b.Batches
}
