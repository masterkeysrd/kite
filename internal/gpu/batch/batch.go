package batch

import (
	"math"
	"slices"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

// Instance kinds shared with the Metal, Vulkan, Direct3D 11, and WebGL2 shaders.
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

var floatKindBits = [8]uint32{
	KindQuad:           math.Float32bits(float32(KindQuad)),
	KindShadow:         math.Float32bits(float32(KindShadow)),
	KindGlyph:          math.Float32bits(float32(KindGlyph)),
	KindImage:          math.Float32bits(float32(KindImage)),
	KindCopy:           math.Float32bits(float32(KindCopy)),
	KindBlurH:          math.Float32bits(float32(KindBlurH)),
	KindBackdropFilter: math.Float32bits(float32(KindBackdropFilter)),
	KindBlendComposite: math.Float32bits(float32(KindBlendComposite)),
}

// Instance is one drawable quad whose 14 16-byte vec4 members match the MSL,
// SPIR-V std430, HLSL StructuredBuffer<Instance>, and WebGL2 RGBA32F texel
// layouts byte for byte (224 bytes total).
//
// For Metal, Vulkan, and Direct3D 11 (FloatTail == false), KindAndPadding holds
// {kind, param, Float32bits(blur), 0}. For WebGL2 (FloatTail == true), it holds
// the IEEE-754 float32 bit patterns for {float32(kind), glyphW, glyphH|blur, float32(param)}.
//
// The clip of an instance is three tests that every shader multiplies together:
// ClipRect, the folded rectangle of the whole clip chain, and up to two rounded
// clips, (ClipBounds, ClipRadii) for the innermost and (Clip2Bounds, Clip2Radii)
// for the next one. A missing first rounded clip is ClipRect with square
// corners; a missing second one is [Unbounded]. Rounded clips deeper than two
// apply only through ClipRect.
type Instance struct {
	Bounds, Box, Color, BorderColor            [4]float32
	BorderWidths, Radii, ClipBounds, ClipRadii [4]float32
	UV, Shadow                                 [4]float32
	KindAndPadding                             [4]uint32
	ClipRect, Clip2Bounds, Clip2Radii          [4]float32
}

// Unbounded is a clip rectangle that contains every pixel of a frame; shaders
// use it for a rounded clip that is not set.
var Unbounded = [4]float32{-1e6, -1e6, 2e6, 2e6}

// ViewportUniform is the 16-byte Viewport uniform block shared with GPU shaders:
// vec2 size, float scale, and one padding float.
type ViewportUniform struct {
	Size    [2]float32
	Scale   float32
	Padding float32
}

// DrawBatch is a contiguous run of instances sharing one atlas page, and
// therefore one instanced draw call.
type DrawBatch struct {
	First, Count int
	Format       backend.TextureFormat
	Page         uint16
	Textured     bool
}

// StepKind identifies one step in an effect-bearing frame's render sequence.
type StepKind uint8

const (
	StepDraw StepKind = iota
	StepBackdropFilter
	StepPushLayer
	StepPopLayer
)

// RenderStep describes one draw batch or offscreen effect pass in frame order.
type RenderStep struct {
	Kind          StepKind
	BatchIndex    int
	CopyIndex     int
	InstanceIndex int
	HasBlur       bool
	BlendMode     backend.BlendMode
}

type layerFrame struct {
	layer          backend.LayerID
	opts           backend.LayerOptions
	x0, y0, x1, y1 float32
	hasBounds      bool
	count          int
	pending        bool
	step           int
	first          int
}

func (f *layerFrame) include(x0, y0, x1, y1 float32) {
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

// Batcher flattens a [backend.DisplayList] into [Instance] structs, draw batches, and
// effect render steps while reusing its backing slices for zero steady-state
// allocations. Set FloatTail to true for WebGL2's RGBA32F data-texture encoding.
type Batcher struct {
	Instances []Instance
	Batches   []DrawBatch
	Steps     []RenderStep
	CopyIndex int
	// Effects reports whether the built frame needs offscreen passes (backdrop
	// filters or composited layers). When false, drawing Batches in order is
	// enough and Steps holds only draws.
	Effects     bool
	FloatTail   bool
	frames      []layerFrame
	chain       []backend.LayerID
	chainLayer  backend.LayerID
	chainValid  bool
	clip        clipState
	batchClosed bool
	recordSteps bool
}

type clipState struct {
	valid          bool
	id             backend.ClipID
	bounds         geom.Rect
	rect           [4]float32
	round1, radii1 [4]float32
	round2, radii2 [4]float32
}

func rect(r geom.Rect) [4]float32 {
	return [4]float32{r.Origin.X, r.Origin.Y, r.Size.Width, r.Size.Height}
}

func color(c backend.Color) [4]float32 {
	return [4]float32{c.R, c.G, c.B, c.A}
}

func radii(r backend.CornerRadii) [4]float32 {
	return [4]float32{r.TopLeft, r.TopRight, r.BottomRight, r.BottomLeft}
}

func (b *Batcher) effectTail(kind, param uint32, blur float32) [4]uint32 {
	var blurBits uint32
	if blur != 0 {
		blurBits = math.Float32bits(blur)
	}
	if b.FloatTail {
		var paramBits uint32
		if param != 0 {
			paramBits = math.Float32bits(float32(param))
		}
		return [4]uint32{floatKindBits[kind], 0, blurBits, paramBits}
	}
	return [4]uint32{kind, param, blurBits, 0}
}

func (b *Batcher) setClip(i *Instance) {
	c := &b.clip
	i.ClipBounds, i.ClipRadii = c.round1, c.radii1
	i.ClipRect = c.rect
	i.Clip2Bounds, i.Clip2Radii = c.round2, c.radii2
}

func (b *Batcher) loadClip(s *backend.DisplayList, id backend.ClipID) {
	c := &b.clip
	if c.valid && c.id == id {
		return
	}
	c.valid, c.id = true, id
	c.bounds = s.ClipBounds(id)
	c.rect = rect(c.bounds)
	c.round1, c.radii1 = c.rect, [4]float32{}
	c.round2, c.radii2 = Unbounded, [4]float32{}
	n := 0
	for rc := range s.RoundedClips(id) {
		if n == 0 {
			c.round1, c.radii1 = rect(rc.Bounds), radii(rc.Radii)
		} else {
			c.round2, c.radii2 = rect(rc.Bounds), radii(rc.Radii)
		}
		n++
		if n == 2 {
			break
		}
	}
}

func (b *Batcher) add(kind uint32, i Instance, texture *gpu.Region) {
	if b.FloatTail {
		i.KindAndPadding[0] = floatKindBits[kind]
	} else {
		i.KindAndPadding[0] = kind
	}
	n := len(b.Batches)
	needsBatch := n == 0 || b.batchClosed
	if !needsBatch && texture != nil {
		last := b.Batches[n-1]
		needsBatch = last.Textured && (texture.Format != last.Format || texture.Page != last.Page)
	}
	if needsBatch {
		b.Batches = append(b.Batches, DrawBatch{First: len(b.Instances)})
		b.batchClosed = false
		if b.recordSteps {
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
	b.setClip(&i)
	batch.Count++
	b.Instances = append(b.Instances, i)
	if len(b.frames) > 0 {
		if x0, y0, x1, y1, ok := intersectBounds(i.Bounds, b.clip.bounds); ok {
			b.frames[len(b.frames)-1].include(x0, y0, x1, y1)
		}
	}
}

func (b *Batcher) chainOf(s *backend.DisplayList, layer backend.LayerID) []backend.LayerID {
	if b.chainValid && b.chainLayer == layer {
		return b.chain
	}
	b.chain = b.chain[:0]
	for id := layer; id != backend.NoLayer; {
		opts, parent, _ := s.LayerInfo(id)
		if opts != (backend.LayerOptions{}) {
			b.chain = append(b.chain, id)
		}
		id = parent
	}
	slices.Reverse(b.chain)
	b.chainValid, b.chainLayer = true, layer
	return b.chain
}

func (b *Batcher) openFrame(s *backend.DisplayList, id backend.LayerID) {
	opts, _, _ := s.LayerInfo(id)
	f := layerFrame{
		layer:   id,
		opts:    opts,
		pending: opts.Blend == backend.BlendNormal,
		step:    len(b.Steps),
		first:   len(b.Instances),
	}
	b.batchClosed = true
	if !f.pending && b.recordSteps {
		b.Steps = append(b.Steps, RenderStep{Kind: StepPushLayer, BlendMode: opts.Blend})
		b.Effects = true
	}
	b.frames = append(b.frames, f)
}

func (b *Batcher) flushFrame(j int) {
	f := &b.frames[j]
	at := f.step
	b.Steps = append(b.Steps, RenderStep{})
	copy(b.Steps[at+1:], b.Steps[at:])
	b.Steps[at] = RenderStep{Kind: StepPushLayer, BlendMode: f.opts.Blend}
	b.Effects = true
	f.pending = false
	for k := j + 1; k < len(b.frames); k++ {
		if b.frames[k].pending && b.frames[k].step >= at {
			b.frames[k].step++
		}
	}
}

func (b *Batcher) foldFrame(f layerFrame) {
	if scale := 1 - f.opts.Transparency; scale < 1 {
		for k := f.first; k < len(b.Instances); k++ {
			in := &b.Instances[k]
			in.Color[3] *= scale
			in.BorderColor[3] *= scale
		}
	}
	if len(b.frames) > 0 && f.hasBounds {
		b.frames[len(b.frames)-1].include(f.x0, f.y0, f.x1, f.y1)
	}
}

func (b *Batcher) closeFrame(vp geom.Size) {
	last := len(b.frames) - 1
	if b.frames[last].pending {
		if b.frames[last].count == 1 {
			f := b.frames[last]
			b.frames = b.frames[:last]
			b.foldFrame(f)
			return
		}
		b.flushFrame(last)
	}
	f := b.frames[last]
	b.frames = b.frames[:last]
	b.batchClosed = true
	var bounds [4]float32
	var valid bool
	if f.hasBounds {
		bounds, valid = clampExpandedRect(f.x0, f.y0, f.x1, f.y1, 1, 1, vp)
	}
	if !valid {
		if n := len(b.Steps); n > 0 && b.Steps[n-1].Kind == StepPushLayer {
			b.Steps = b.Steps[:n-1]
			return
		}
		b.Steps = append(b.Steps, RenderStep{
			Kind:          StepPopLayer,
			CopyIndex:     -1,
			InstanceIndex: -1,
			BlendMode:     f.opts.Blend,
		})
		return
	}
	if len(b.frames) > 0 {
		b.frames[len(b.frames)-1].include(
			bounds[0], bounds[1], bounds[0]+bounds[2], bounds[1]+bounds[3],
		)
	}
	copyIdx := len(b.Instances)
	b.Instances = append(b.Instances, Instance{
		Bounds:         bounds,
		Box:            bounds,
		KindAndPadding: b.effectTail(KindCopy, 0, 0),
	})
	instIdx := len(b.Instances)
	b.Instances = append(b.Instances, Instance{
		Bounds: bounds,
		Box:    bounds,
		KindAndPadding: b.effectTail(
			KindBlendComposite, uint32(f.opts.Blend), f.opts.Transparency,
		),
	})
	b.Steps = append(b.Steps, RenderStep{
		Kind:          StepPopLayer,
		CopyIndex:     copyIdx,
		InstanceIndex: instIdx,
		BlendMode:     f.opts.Blend,
	})
}

func (b *Batcher) enterLayers(s *backend.DisplayList, cmd backend.Item, vp geom.Size) {
	layer := cmd.Layer()
	foldable := cmd.Kind() != backend.ItemBackdropFilter
	if layer == backend.NoLayer && len(b.frames) == 0 {
		return
	}
	chain := b.chainOf(s, layer)
	k := 0
	for k < len(b.frames) && k < len(chain) && b.frames[k].layer == chain[k] {
		k++
	}
	for len(b.frames) > k {
		b.closeFrame(vp)
	}
	for _, id := range chain[k:] {
		b.openFrame(s, id)
	}
	for j := range b.frames {
		f := &b.frames[j]
		if f.pending && (f.count > 0 || !foldable) {
			b.flushFrame(j)
		}
	}
	for j := range b.frames {
		b.frames[j].count++
	}
}

// Build compiles s into draw batches, instances, and effect steps.
func (b *Batcher) Build(s *backend.DisplayList, atlas *gpu.DeviceAtlas) []DrawBatch {
	b.Instances = b.Instances[:0]
	b.Batches = b.Batches[:0]
	b.Steps = b.Steps[:0]
	b.CopyIndex = -1
	b.batchClosed = false
	b.Effects = false
	b.frames = b.frames[:0]
	b.chainValid = false
	b.clip.valid = false
	vp, _ := s.Viewport()
	b.recordSteps = s.HasEffects()

	for cmd := range s.Items() {
		b.loadClip(s, cmd.Clip())
		b.enterLayers(s, cmd, vp)
		switch cmd.Kind() {
		case backend.ItemRect:
			q := cmd.Rect()
			w := q.BorderWidths
			b.add(KindQuad, Instance{
				Bounds:       rect(q.Bounds),
				Box:          rect(q.Bounds),
				Color:        color(q.Background),
				BorderColor:  color(q.BorderColor),
				BorderWidths: [4]float32{w.Top, w.Right, w.Bottom, w.Left},
				Radii:        radii(q.CornerRadii),
			}, nil)
		case backend.ItemShadow:
			q := cmd.Shadow()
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
			}, nil)
		case backend.ItemGlyphs:
			for _, g := range cmd.Glyphs() {
				region, ok := atlas.Resolve(g.Texture)
				if !ok {
					continue
				}
				i := Instance{
					Bounds: rect(g.Bounds),
					Box:    rect(g.Bounds),
					Color:  color(g.Color),
				}
				if b.FloatTail {
					i.KindAndPadding[1] = math.Float32bits(float32(region.Width))
					i.KindAndPadding[2] = math.Float32bits(float32(region.Height))
				}
				kind := KindGlyph
				if g.IsColor {
					kind = KindImage
					i.Color = [4]float32{1, 1, 1, g.Color.A}
				}
				b.add(kind, i, &region)
			}
		case backend.ItemImage:
			q := cmd.Image()
			region, ok := atlas.Resolve(q.Texture)
			if !ok {
				continue
			}
			tint := color(q.Tint)
			tint[3] *= 1 - q.Transparency
			b.add(KindImage, Instance{
				Bounds: rect(q.Bounds),
				Box:    rect(q.Bounds),
				Color:  tint,
				Radii:  radii(q.CornerRadii),
			}, &region)
		case backend.ItemBackdropFilter:
			f := cmd.BackdropFilter()
			blur := max(f.BlurRadius, 0)
			if f.Bounds.Size.Width <= 0 || f.Bounds.Size.Height <= 0 || (blur <= 0 && !f.HasMatrix) {
				continue
			}
			vx0, vy0, vx1, vy1, vis := intersectBounds(rect(f.Bounds), b.clip.bounds)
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
				KindAndPadding: b.effectTail(KindCopy, 0, 0),
			})
			instIdx := len(b.Instances)
			if hasBlur {
				blurBounds, _ := clampExpandedRect(vx0, vy0, vx1, vy1, 1, copyPad, vp)
				b.Instances = append(b.Instances, Instance{
					Bounds:         blurBounds,
					Box:            blurBounds,
					KindAndPadding: b.effectTail(KindBlurH, 0, blur),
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
				KindAndPadding: b.effectTail(KindBackdropFilter, hasMatrix, blur),
			})
			b.setClip(&b.Instances[len(b.Instances)-1])
			b.Steps = append(b.Steps, RenderStep{
				Kind:          StepBackdropFilter,
				CopyIndex:     copyIdx,
				InstanceIndex: instIdx,
				HasBlur:       hasBlur,
			})
			b.Effects = true
			if len(b.frames) > 0 {
				b.frames[len(b.frames)-1].include(vx0, vy0, vx1, vy1)
			}
		}
	}
	for len(b.frames) > 0 {
		b.closeFrame(vp)
	}
	if b.Effects {
		b.CopyIndex = len(b.Instances)
		vpRect := rect(geom.Rect{Size: vp})
		b.Instances = append(b.Instances, Instance{
			Bounds:         vpRect,
			Box:            vpRect,
			KindAndPadding: b.effectTail(KindCopy, 0, 0),
		})
	}
	return b.Batches
}
