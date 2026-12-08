package vulkan

import (
	"math"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/blend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// Instance kinds, matching the KindQuad..KindBlendComposite constants in shaders/sdf.frag.
const (
	KindQuad uint32 = iota
	KindShadow
	KindGlyph
	KindImage
	KindCopy
	KindBlurH
	KindBackdropFilter
	KindBlendComposite
)

// Instance is one drawable quad. Every field is a 16-byte vec4, so the std430 layout in the
// shaders needs no padding and matches this struct byte for byte. KindAndPadding mirrors the
// shader's uvec4, whose first component carries the kind and whose remaining components carry
// effect parameters; batch_test.go reflects over every field and requires each to occupy
// exactly 16 bytes at index*16, which is what keeps this struct 176 bytes like the shader's.
type Instance struct {
	Bounds, Box, Color, BorderColor            [4]float32
	BorderWidths, Radii, ClipBounds, ClipRadii [4]float32
	UV, Shadow                                 [4]float32
	KindAndPadding                             [4]uint32
}

// viewportUniform is the Viewport uniform block shared with the shaders: vec2 size, float
// scale and one padding float, totalling 16 bytes.
type viewportUniform struct {
	Size    [2]float32
	Scale   float32
	Padding float32
}

// DrawBatch is a run of instances that share one atlas page, and therefore one draw call.
type DrawBatch struct {
	First, Count int
	Format       gpu.TextureFormat
	Page         uint16
	Textured     bool
}

type StepKind uint8

const (
	StepDraw StepKind = iota
	StepBackdropFilter
	StepPushBlend
	StepPopBlend
)

type RenderStep struct {
	Kind          StepKind
	BatchIndex    int
	CopyIndex     int
	InstanceIndex int
	HasBlur       bool
	BlendMode     blend.Mode
}

type blendFrame struct {
	mode           blend.Mode
	x0, y0, x1, y1 float32
	hasBounds      bool
}

func (f *blendFrame) include(x0, y0, x1, y1 float32) {
	if x1 <= x0 || y1 <= y0 {
		return
	}
	if !f.hasBounds {
		f.x0, f.y0, f.x1, f.y1 = x0, y0, x1, y1
		f.hasBounds = true
		return
	}
	f.x0 = min(f.x0, x0)
	f.y0 = min(f.y0, y0)
	f.x1 = max(f.x1, x1)
	f.y1 = max(f.y1, y1)
}

func intersectBounds(a [4]float32, clip geom.Rect) (x0, y0, x1, y1 float32, ok bool) {
	x0 = max(a[0], clip.Origin.X)
	y0 = max(a[1], clip.Origin.Y)
	x1 = min(a[0]+a[2], clip.Origin.X+clip.Size.Width)
	y1 = min(a[1]+a[3], clip.Origin.Y+clip.Size.Height)
	return x0, y0, x1, y1, x1 > x0 && y1 > y0
}

func clampExpandedRect(x0, y0, x1, y1, padX, padY float32, vp geom.Size) ([4]float32, bool) {
	cx0 := max(0, x0-padX)
	cy0 := max(0, y0-padY)
	cx1 := min(vp.Width, x1+padX)
	cy1 := min(vp.Height, y1+padY)
	if cx1 <= cx0 || cy1 <= cy0 {
		return [4]float32{}, false
	}
	return [4]float32{cx0, cy0, cx1 - cx0, cy1 - cy0}, true
}

// Batcher flattens a Scene into instances, resolving the clip stack eagerly so the shader
// never has to track one.
type Batcher struct {
	Instances   []Instance
	Batches     []DrawBatch
	Steps       []RenderStep
	CopyIndex   int
	clips       []gpu.Clip
	blendStack  []blendFrame
	batchClosed bool
}

func rect(r geom.Rect) [4]float32 {
	return [4]float32{r.Origin.X, r.Origin.Y, r.Size.Width, r.Size.Height}
}

func color(c gpu.Color) [4]float32 { return [4]float32{c.R, c.G, c.B, c.A} }

func radii(r gpu.CornerRadii) [4]float32 {
	return [4]float32{r.TopLeft, r.TopRight, r.BottomRight, r.BottomLeft}
}

// add appends an instance of the given kind, starting a new batch whenever a textured
// instance needs a different atlas page than the batch in progress.
func (b *Batcher) add(kind uint32, i Instance, clip gpu.Clip, texture *gpu.AtlasRegion, recordStep bool) {
	i.KindAndPadding[0] = kind
	needsBatch := len(b.Batches) == 0 || b.batchClosed
	if !needsBatch && texture != nil {
		last := b.Batches[len(b.Batches)-1]
		needsBatch = last.Textured && (texture.Format != last.Format || texture.Page != last.Page)
	}
	if needsBatch {
		b.Batches = append(b.Batches, DrawBatch{First: len(b.Instances)})
		b.batchClosed = false
		if recordStep {
			b.Steps = append(b.Steps, RenderStep{Kind: StepDraw, BatchIndex: len(b.Batches) - 1})
		}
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
	if len(b.blendStack) > 0 {
		if x0, y0, x1, y1, ok := intersectBounds(i.Bounds, clip.Bounds); ok {
			b.blendStack[len(b.blendStack)-1].include(x0, y0, x1, y1)
		}
	}
}

func (b *Batcher) Build(s *gpu.Scene) []DrawBatch {
	b.Instances = b.Instances[:0]
	b.Batches = b.Batches[:0]
	b.Steps = b.Steps[:0]
	b.CopyIndex = -1
	b.batchClosed = false
	b.blendStack = b.blendStack[:0]
	vp := s.Viewport()
	hasEffects := s.HasEffects()
	b.clips = append(b.clips[:0], gpu.Clip{Bounds: geom.Rect{Size: vp}})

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
			}, clip, nil, hasEffects)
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
			}, clip, nil, hasEffects)
		case gpu.CmdGlyphs:
			for _, g := range s.Glyphs()[cmd.Index : cmd.Index+cmd.Count] {
				i := Instance{
					Bounds: rect(g.Bounds),
					Box:    rect(g.Bounds),
					Color:  color(g.Color),
				}
				kind := KindGlyph
				if g.IsColor {
					// Colour glyph sheets carry their own colour, so only opacity tints them.
					kind = KindImage
					i.Color = [4]float32{1, 1, 1, g.Color.A}
				}
				b.add(kind, i, clip, &g.Region, hasEffects)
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
			}, clip, &q.Region, hasEffects)
		case gpu.CmdBackdropFilter:
			f := s.BackdropFilters()[cmd.Index]
			blur := max(f.BlurRadius, 0)
			if f.Bounds.Size.Width <= 0 || f.Bounds.Size.Height <= 0 || (blur <= 0 && !f.HasMatrix) {
				continue
			}
			vx0, vy0, vx1, vy1, vis := intersectBounds(rect(f.Bounds), clip.Bounds)
			if !vis {
				continue
			}
			vx0 = max(0, vx0)
			vy0 = max(0, vy0)
			vx1 = min(vp.Width, vx1)
			vy1 = min(vp.Height, vy1)
			if vx1 <= vx0 || vy1 <= vy0 {
				continue
			}
			hasBlur := blur > 0
			copyPad := float32(1)
			if hasBlur {
				copyPad = float32(math.Ceil(float64(3*blur))) + 1
			}
			copyBounds, ok := clampExpandedRect(vx0, vy0, vx1, vy1, copyPad, copyPad, vp)
			if !ok {
				continue
			}
			b.batchClosed = true
			copyIdx := len(b.Instances)
			b.Instances = append(b.Instances, Instance{
				Bounds:         copyBounds,
				Box:            copyBounds,
				KindAndPadding: [4]uint32{KindCopy, 0, 0, 0},
			})
			instIdx := len(b.Instances)
			if hasBlur {
				blurBounds, _ := clampExpandedRect(vx0, vy0, vx1, vy1, 1, copyPad, vp)
				b.Instances = append(b.Instances, Instance{
					Bounds:         blurBounds,
					Box:            blurBounds,
					KindAndPadding: [4]uint32{KindBlurH, 0, math.Float32bits(blur), 0},
				})
			}
			var hasMatrix uint32
			if f.HasMatrix {
				hasMatrix = 1
			}
			m := f.Matrix
			b.Instances = append(b.Instances, Instance{
				Bounds:         rect(f.Bounds),
				Box:            rect(f.Bounds),
				Color:          [4]float32{m[0], m[1], m[2], m[3]},
				BorderColor:    [4]float32{m[5], m[6], m[7], m[8]},
				BorderWidths:   [4]float32{m[10], m[11], m[12], m[13]},
				UV:             [4]float32{m[15], m[16], m[17], m[18]},
				Shadow:         [4]float32{m[4], m[9], m[14], m[19]},
				Radii:          radii(f.CornerRadii),
				ClipBounds:     rect(clip.Bounds),
				ClipRadii:      radii(clip.Radii),
				KindAndPadding: [4]uint32{KindBackdropFilter, hasMatrix, math.Float32bits(blur), 0},
			})
			b.Steps = append(b.Steps, RenderStep{
				Kind:          StepBackdropFilter,
				CopyIndex:     copyIdx,
				InstanceIndex: instIdx,
				HasBlur:       hasBlur,
			})
			if len(b.blendStack) > 0 {
				b.blendStack[len(b.blendStack)-1].include(vx0, vy0, vx1, vy1)
			}
		case gpu.CmdPushBlend:
			mode := s.Blends()[cmd.Index]
			b.batchClosed = true
			b.blendStack = append(b.blendStack, blendFrame{mode: mode})
			b.Steps = append(b.Steps, RenderStep{Kind: StepPushBlend, BlendMode: mode})
		case gpu.CmdPopBlend:
			if len(b.blendStack) == 0 {
				continue
			}
			frame := b.blendStack[len(b.blendStack)-1]
			b.blendStack = b.blendStack[:len(b.blendStack)-1]
			b.batchClosed = true
			var blendBounds [4]float32
			var valid bool
			if frame.hasBounds {
				blendBounds, valid = clampExpandedRect(frame.x0, frame.y0, frame.x1, frame.y1, 1, 1, vp)
			}
			if !valid {
				if len(b.Steps) > 0 && b.Steps[len(b.Steps)-1].Kind == StepPushBlend {
					b.Steps = b.Steps[:len(b.Steps)-1]
					continue
				}
				b.Steps = append(b.Steps, RenderStep{
					Kind:          StepPopBlend,
					CopyIndex:     -1,
					InstanceIndex: -1,
					BlendMode:     frame.mode,
				})
				continue
			}
			if len(b.blendStack) > 0 {
				b.blendStack[len(b.blendStack)-1].include(
					blendBounds[0], blendBounds[1],
					blendBounds[0]+blendBounds[2], blendBounds[1]+blendBounds[3],
				)
			}
			copyIdx := len(b.Instances)
			b.Instances = append(b.Instances, Instance{
				Bounds:         blendBounds,
				Box:            blendBounds,
				KindAndPadding: [4]uint32{KindCopy, 0, 0, 0},
			})
			instIdx := len(b.Instances)
			b.Instances = append(b.Instances, Instance{
				Bounds:         blendBounds,
				Box:            blendBounds,
				KindAndPadding: [4]uint32{KindBlendComposite, uint32(frame.mode), 0, 0},
			})
			b.Steps = append(b.Steps, RenderStep{
				Kind:          StepPopBlend,
				CopyIndex:     copyIdx,
				InstanceIndex: instIdx,
				BlendMode:     frame.mode,
			})
		}
	}
	if hasEffects {
		b.CopyIndex = len(b.Instances)
		vpRect := rect(geom.Rect{Size: vp})
		b.Instances = append(b.Instances, Instance{
			Bounds:         vpRect,
			Box:            vpRect,
			KindAndPadding: [4]uint32{KindCopy, 0, 0, 0},
		})
	}
	return b.Batches
}
