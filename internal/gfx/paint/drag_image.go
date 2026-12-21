package paint

import (
	"image"
	"maps"
	"math"
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	port "github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/render"
)

const (
	// maxDragPreviewPx bounds either side of a drag preview bitmap so a huge
	// element never allocates a huge image for the OS.
	maxDragPreviewPx = 512
	// channelMax is the largest value of an 8-bit channel.
	channelMax = 255
	// edgeHalfPx is half the antialiasing ramp of a shape edge, in pixels.
	edgeHalfPx = 0.5
	// opaqueAlpha is the alpha from which a border hides the box under it.
	opaqueAlpha = 0.999
	// shadowRampFactor widens the shadow falloff to roughly a Gaussian edge.
	shadowRampFactor = 2
	// minShadowBlurPx keeps a shadow edge from aliasing.
	minShadowBlurPx = 1
	// pixelChannels is the number of float channels stored per pixel.
	pixelChannels = 4
)

// previewShape is a rounded rectangle in preview pixels.
type previewShape struct {
	x0, y0, x1, y1 float32
	radii          backend.CornerRadii
	round          bool
}

// previewClip is the folded clip of a draw: a pixel rectangle plus the
// rounded clips that can still show inside it.
type previewClip struct {
	bounds  image.Rectangle
	rounded []previewShape
}

// rectDraw is one rectangle with its fill, border and compositing context.
type rectDraw struct {
	outer, inner previewShape
	fill, border backend.Color
	bordered     bool
	solidBorder  bool
	clip         previewClip
	layer        float32
}

// previewRaster is a CPU rasterizer of a recorded display list. It composes
// into premultiplied float channels so the whole preview can fade as a group.
type previewRaster struct {
	pix      []float32
	bounds   image.Rectangle
	scale    float32
	list     *backend.DisplayList
	textures map[backend.TextureID]backend.TextureData
	clips    map[backend.ClipID]previewClip
}

// DragPreview rasterizes root, at the local origin, into a premultiplied
// bitmap for the OS to float under the pointer during an outbound drag. The
// bitmap is root's border box times scale device pixels per logical unit, or
// smaller when that would exceed [maxDragPreviewPx]; divide its size by the
// logical size to get the scale actually used. The whole preview is faded to
// opacity as one group. Backdrop filters and blend modes are not applied. It
// returns nil when root has no area. It runs on the document loop.
func (p *Painter) DragPreview(
	root render.Object,
	scale, opacity float32,
	now time.Time,
) *image.RGBA {
	if root == nil || root.Fragment() == nil {
		return nil
	}

	frag := root.Fragment()
	size := geom.Size{
		Width:  port.UnitToPx(frag.Size.Width),
		Height: port.UnitToPx(frag.Size.Height),
	}

	if !(size.Width > 0 && size.Height > 0) {
		return nil
	}

	scale = previewScale(size, scale)
	width := previewPixels(size.Width, scale)
	height := previewPixels(size.Height, scale)

	recorder := p.Recorder(now)
	recorder.Scene.SetViewport(size, scale)

	list := backend.NewDisplayList()
	list.SetViewport(size, scale)
	recorder.PaintOverlay(root, list)

	raster := newPreviewRaster(list, width, height, scale)
	raster.draw()

	return raster.image(opacity)
}

// previewScale limits scale so size fits the preview bitmap bound.
func previewScale(size geom.Size, scale float32) float32 {
	if scale <= 0 || scale != scale {
		scale = 1
	}

	limit := float32(maxDragPreviewPx)

	return min(scale, limit/size.Width, limit/size.Height)
}

// previewPixels converts a logical length to at least one bounded pixel.
func previewPixels(length, scale float32) int {
	pixels := int(math.Ceil(float64(length * scale)))

	return min(maxDragPreviewPx, max(1, pixels))
}

func newPreviewRaster(
	list *backend.DisplayList,
	width, height int,
	scale float32,
) *previewRaster {
	return &previewRaster{
		pix:      make([]float32, width*height*pixelChannels),
		bounds:   image.Rect(0, 0, width, height),
		scale:    scale,
		list:     list,
		textures: maps.Collect(list.Defines()),
		clips:    make(map[backend.ClipID]previewClip),
	}
}

// draw composes every recorded item in order.
func (r *previewRaster) draw() {
	for it := range r.list.Items() {
		clip := r.clipOf(it.Clip())
		layer := r.layerAlpha(it.Layer())

		if clip.bounds.Empty() || layer <= 0 {
			continue
		}

		switch it.Kind() {
		case backend.ItemShadow:
			r.drawShadow(it.Shadow(), clip, layer)
		case backend.ItemRect:
			r.drawRect(it.Rect(), clip, layer)
		case backend.ItemGlyphs:
			for _, glyph := range it.Glyphs() {
				r.drawGlyph(glyph, clip, layer)
			}
		case backend.ItemImage:
			r.drawImage(it.Image(), clip, layer)
		case backend.ItemBackdropFilter:
		}
	}
}

// image converts the composed pixels to a premultiplied bitmap faded to
// opacity.
func (r *previewRaster) image(opacity float32) *image.RGBA {
	if opacity != opacity {
		opacity = 1
	}

	opacity = min(max(opacity, 0), 1)
	img := image.NewRGBA(r.bounds)

	for i, value := range r.pix {
		img.Pix[i] = quantize(value * opacity)
	}

	return img
}

// clipOf folds a clip chain into pixel bounds and its rounded corners.
func (r *previewRaster) clipOf(id backend.ClipID) previewClip {
	if clip, ok := r.clips[id]; ok {
		return clip
	}

	logical := r.list.ClipBounds(id)
	clip := previewClip{
		bounds: image.Rect(
			roundPx(logical.Origin.X*r.scale),
			roundPx(logical.Origin.Y*r.scale),
			roundPx((logical.Origin.X+logical.Size.Width)*r.scale),
			roundPx((logical.Origin.Y+logical.Size.Height)*r.scale),
		).Intersect(r.bounds),
	}

	for rounded := range r.list.RoundedClips(id) {
		clip.rounded = append(clip.rounded, newPreviewShape(rounded.Bounds, rounded.Radii, r.scale))
	}

	r.clips[id] = clip

	return clip
}

// layerAlpha is the product of the opacities of a layer chain. Nested layers
// multiply per item; only the outermost fade is a true group.
func (r *previewRaster) layerAlpha(id backend.LayerID) float32 {
	alpha := float32(1)

	for id != backend.NoLayer {
		opts, parent, _ := r.list.LayerInfo(id)
		alpha *= 1 - clampUnit(opts.Transparency)

		if parent == id {
			break
		}

		id = parent
	}

	return alpha
}

// drawRect fills a rectangle and draws its border over it.
func (r *previewRaster) drawRect(rc backend.Rect, clip previewClip, layer float32) {
	outer := newPreviewShape(rc.Bounds, rc.CornerRadii, r.scale)
	draw := rectDraw{
		outer: outer,
		inner: outer,
		fill:  rc.Background,
		clip:  clip,
		layer: layer,
	}

	if !rc.BorderWidths.IsZero() {
		draw.inner = insetShape(outer, rc.BorderWidths, r.scale)
		draw.border = rc.BorderColor
		draw.bordered = !rc.BorderColor.IsTransparent()
		draw.solidBorder = rc.BorderColor.A >= opaqueAlpha
	}

	area := outer.pixels().Intersect(clip.bounds)

	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			r.rectPixel(x, y, &draw)
		}
	}
}

// rectPixel composes one pixel of a rectangle: the fill, then the border.
func (r *previewRaster) rectPixel(x, y int, draw *rectDraw) {
	outer := draw.outer.coverage(x, y)
	if outer <= 0 {
		return
	}

	clip := draw.clip.coverage(x, y) * draw.layer
	if clip <= 0 {
		return
	}

	inner := draw.inner.coverage(x, y)
	fill := inner

	if draw.solidBorder {
		fill = outer
	}

	r.blend(x, y, draw.fill, fill*clip)

	if draw.bordered {
		r.blend(x, y, draw.border, outer*(1-inner)*clip)
	}
}

// drawShadow draws a blurred shadow as a rounded rectangle with a soft edge.
func (r *previewRaster) drawShadow(sh backend.Shadow, clip previewClip, layer float32) {
	bounds := sh.Bounds
	bounds.Origin.X += sh.Offset.X - sh.SpreadRadius
	bounds.Origin.Y += sh.Offset.Y - sh.SpreadRadius
	bounds.Size.Width += 2 * sh.SpreadRadius
	bounds.Size.Height += 2 * sh.SpreadRadius

	shape := newPreviewShape(bounds, sh.CornerRadii, r.scale)
	blur := max(sh.BlurRadius*r.scale, minShadowBlurPx)
	reach := int(math.Ceil(float64(blur * shadowRampFactor)))
	area := shape.pixels().Inset(-reach).Intersect(clip.bounds)

	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			distance := shape.distance(float32(x)+edgeHalfPx, float32(y)+edgeHalfPx)
			soft := clampUnit(edgeHalfPx - distance/(shadowRampFactor*blur))
			r.blend(x, y, sh.Color, soft*clip.coverage(x, y)*layer)
		}
	}
}

// drawGlyph blits one glyph raster at its device pixel position.
func (r *previewRaster) drawGlyph(g backend.Glyph, clip previewClip, layer float32) {
	tex, ok := r.textures[g.Texture]
	bytesPerPixel := tex.Format.BytesPerPixel()

	if !ok || bytesPerPixel == 0 {
		return
	}

	left := roundPx(g.Bounds.Origin.X * r.scale)
	top := roundPx(g.Bounds.Origin.Y * r.scale)
	area := image.Rect(left, top, left+tex.Width, top+tex.Height).Intersect(clip.bounds)

	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			offset := ((y-top)*tex.Width + (x - left)) * bytesPerPixel
			cover := clip.coverage(x, y) * layer
			r.blend(x, y, glyphColor(g, tex, offset), cover)
		}
	}
}

// glyphColor resolves the straight color of one glyph texel.
func glyphColor(g backend.Glyph, tex backend.TextureData, offset int) backend.Color {
	if tex.Format == backend.FormatR8 {
		tinted := g.Color

		tinted.A *= float32(tex.Pixels[offset]) / channelMax

		return tinted
	}

	texel := tex.Pixels[offset : offset+pixelChannels]
	alpha := float32(texel[3]) / channelMax

	if !g.IsColor {
		tinted := g.Color
		tinted.A *= alpha

		return tinted
	}

	return backend.Color{
		R: float32(texel[0]) / channelMax,
		G: float32(texel[1]) / channelMax,
		B: float32(texel[2]) / channelMax,
		A: alpha,
	}
}

// drawImage draws a tinted, rounded image scaled to its bounds.
func (r *previewRaster) drawImage(img backend.Image, clip previewClip, layer float32) {
	tex, ok := r.textures[img.Texture]
	if !ok || tex.Format != backend.FormatRGBA8 {
		return
	}

	shape := newPreviewShape(img.Bounds, img.CornerRadii, r.scale)
	width, height := shape.x1-shape.x0, shape.y1-shape.y0

	if width <= 0 || height <= 0 {
		return
	}

	fade := layer * (1 - clampUnit(img.Transparency))
	area := shape.pixels().Intersect(clip.bounds)

	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			cover := shape.coverage(x, y) * clip.coverage(x, y) * fade
			if cover <= 0 {
				continue
			}

			u := (float32(x) + edgeHalfPx - shape.x0) / width * float32(tex.Width)
			v := (float32(y) + edgeHalfPx - shape.y0) / height * float32(tex.Height)
			texel := sampleBilinear(tex, u, v)
			tint := img.Tint

			r.blendPremultiplied(
				x, y,
				texel.R*tint.R*tint.A*cover,
				texel.G*tint.G*tint.A*cover,
				texel.B*tint.B*tint.A*cover,
				texel.A*tint.A*cover,
			)
		}
	}
}

// blend composes a straight-alpha color scaled by cover.
func (r *previewRaster) blend(x, y int, c backend.Color, cover float32) {
	alpha := c.A * cover

	r.blendPremultiplied(x, y, c.R*alpha, c.G*alpha, c.B*alpha, alpha)
}

// blendPremultiplied composes a premultiplied source over pixel (x, y).
func (r *previewRaster) blendPremultiplied(x, y int, red, green, blue, alpha float32) {
	if alpha <= 0 {
		return
	}

	px := r.pix[(y*r.bounds.Dx()+x)*pixelChannels:][:pixelChannels:pixelChannels]
	keep := 1 - min(alpha, 1)

	px[0] = red + px[0]*keep
	px[1] = green + px[1]*keep
	px[2] = blue + px[2]*keep
	px[3] = alpha + px[3]*keep
}

// newPreviewShape scales a logical rounded rectangle into preview pixels.
func newPreviewShape(b geom.Rect, radii backend.CornerRadii, scale float32) previewShape {
	radii = radii.Clamp(min(b.Size.Width, b.Size.Height) / 2)
	scaled := backend.CornerRadii{
		TopLeft:     radii.TopLeft * scale,
		TopRight:    radii.TopRight * scale,
		BottomRight: radii.BottomRight * scale,
		BottomLeft:  radii.BottomLeft * scale,
	}

	return previewShape{
		x0:    b.Origin.X * scale,
		y0:    b.Origin.Y * scale,
		x1:    (b.Origin.X + b.Size.Width) * scale,
		y1:    (b.Origin.Y + b.Size.Height) * scale,
		radii: scaled,
		round: !scaled.IsZero(),
	}
}

// insetShape shrinks outer by the border widths, keeping curves concentric.
func insetShape(outer previewShape, w backend.BorderWidths, scale float32) previewShape {
	radii := outer.radii
	inner := previewShape{
		x0: outer.x0 + w.Left*scale,
		y0: outer.y0 + w.Top*scale,
		x1: outer.x1 - w.Right*scale,
		y1: outer.y1 - w.Bottom*scale,
		radii: backend.CornerRadii{
			TopLeft:     max(0, radii.TopLeft-max(w.Left, w.Top)*scale),
			TopRight:    max(0, radii.TopRight-max(w.Right, w.Top)*scale),
			BottomRight: max(0, radii.BottomRight-max(w.Right, w.Bottom)*scale),
			BottomLeft:  max(0, radii.BottomLeft-max(w.Left, w.Bottom)*scale),
		},
	}
	inner.round = !inner.radii.IsZero()

	return inner
}

// pixels returns the smallest pixel rectangle covering the shape.
func (s previewShape) pixels() image.Rectangle {
	return image.Rect(
		int(math.Floor(float64(s.x0))),
		int(math.Floor(float64(s.y0))),
		int(math.Ceil(float64(s.x1))),
		int(math.Ceil(float64(s.y1))),
	)
}

// coverage is how much of pixel (x, y) the shape covers, in [0, 1].
func (s previewShape) coverage(x, y int) float32 {
	if s.x1 <= s.x0 || s.y1 <= s.y0 {
		return 0
	}

	left, top := float32(x), float32(y)

	if !s.round {
		overlapX := min(left+1, s.x1) - max(left, s.x0)
		overlapY := min(top+1, s.y1) - max(top, s.y0)

		return clampUnit(overlapX) * clampUnit(overlapY)
	}

	return clampUnit(edgeHalfPx - s.distance(left+edgeHalfPx, top+edgeHalfPx))
}

// distance is the signed distance from (x, y) to the shape edge: negative
// inside, positive outside.
func (s previewShape) distance(x, y float32) float32 {
	midX, midY := (s.x0+s.x1)/2, (s.y0+s.y1)/2
	radius := s.cornerRadius(x < midX, y < midY)
	halfX := (s.x1-s.x0)/2 - radius
	halfY := (s.y1-s.y0)/2 - radius
	dx := float32(math.Abs(float64(x-midX))) - halfX
	dy := float32(math.Abs(float64(y-midY))) - halfY
	outside := float32(math.Hypot(float64(max(dx, 0)), float64(max(dy, 0))))

	return outside + min(max(dx, dy), 0) - radius
}

// cornerRadius picks the radius of the corner in the given quadrant.
func (s previewShape) cornerRadius(left, top bool) float32 {
	switch {
	case left && top:
		return s.radii.TopLeft
	case top:
		return s.radii.TopRight
	case left:
		return s.radii.BottomLeft
	default:
		return s.radii.BottomRight
	}
}

// coverage is the product of the rounded clips at pixel (x, y).
func (c previewClip) coverage(x, y int) float32 {
	cover := float32(1)

	for _, shape := range c.rounded {
		cover *= shape.coverage(x, y)
		if cover <= 0 {
			return 0
		}
	}

	return cover
}

// sampleBilinear reads a premultiplied color from an RGBA8 texture at texel
// coordinates (u, v), clamped to the edge.
func sampleBilinear(tex backend.TextureData, u, v float32) backend.Color {
	u -= edgeHalfPx
	v -= edgeHalfPx

	x0 := int(math.Floor(float64(u)))
	y0 := int(math.Floor(float64(v)))
	fx, fy := u-float32(x0), v-float32(y0)

	var sum backend.Color

	for _, tap := range [...]struct {
		dx, dy int
		weight float32
	}{
		{dx: 0, dy: 0, weight: (1 - fx) * (1 - fy)},
		{dx: 1, dy: 0, weight: fx * (1 - fy)},
		{dx: 0, dy: 1, weight: (1 - fx) * fy},
		{dx: 1, dy: 1, weight: fx * fy},
	} {
		texel := texelAt(tex, x0+tap.dx, y0+tap.dy).Premultiplied()
		sum.R += texel.R * tap.weight
		sum.G += texel.G * tap.weight
		sum.B += texel.B * tap.weight
		sum.A += texel.A * tap.weight
	}

	return sum
}

// texelAt reads a straight-alpha texel, clamping to the texture edge.
func texelAt(tex backend.TextureData, x, y int) backend.Color {
	x = min(max(x, 0), tex.Width-1)
	y = min(max(y, 0), tex.Height-1)
	offset := (y*tex.Width + x) * pixelChannels
	texel := tex.Pixels[offset : offset+pixelChannels]

	return backend.RGBA8(texel[0], texel[1], texel[2], texel[3])
}

// roundPx rounds a pixel coordinate to the nearest whole pixel.
func roundPx(v float32) int { return int(math.Round(float64(v))) }

// clampUnit limits v to [0, 1]; NaN is 0.
func clampUnit(v float32) float32 {
	if v != v {
		return 0
	}

	return min(max(v, 0), 1)
}

// quantize converts a [0, 1] channel to 8 bits.
func quantize(v float32) uint8 {
	return uint8(clampUnit(v)*channelMax + edgeHalfPx)
}
