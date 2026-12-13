package backend

import (
	"iter"

	"github.com/masterkeysrd/kite/core/geom"
)

// ItemKind identifies the kind of an [Item] and the payload it carries.
type ItemKind uint8

// Item kinds.
const (
	// ItemShadow draws a shadow; see [Item.Shadow].
	ItemShadow ItemKind = iota
	// ItemRect draws a rectangle; see [Item.Rect].
	ItemRect
	// ItemGlyphs draws one glyph run; see [Item.Glyphs].
	ItemGlyphs
	// ItemImage draws an image; see [Item.Image].
	ItemImage
	// ItemBackdropFilter applies a filter; see [Item.BackdropFilter].
	ItemBackdropFilter
)

// ClipID names one clip chain in a [DisplayList]. [NoClip] is the whole
// frame. Equal IDs mean the same clip, so a backend can reuse per-clip work
// such as scissor state or shader uniforms.
type ClipID uint32

// NoClip is the clip of a surface that has none: the whole frame.
const NoClip ClipID = 0

// LayerID names one layer in a [DisplayList]. [NoLayer] is the frame itself.
type LayerID uint32

// NoLayer is the layer of a surface that has none: the frame itself.
const NoLayer LayerID = 0

type item struct {
	kind         ItemKind
	clip         ClipID
	layer        LayerID
	index, count uint32
}

type clipNode struct {
	shape  Clip
	parent ClipID
	bounds geom.Rect
}

type layerNode struct {
	opts   LayerOptions
	parent LayerID
	clip   ClipID
	ended  bool
}

// DisplayList is the standard [Surface]: it records a frame for reading back,
// like the terminal backend's Buffer. Storage is private (typed payload slices
// plus an order stream of kind, clip, layer, index and count); readers use
// [DisplayList.Items]. [DisplayList.Reset] truncates and keeps capacity, so a
// pooled list allocates nothing after warm-up. A backend may keep the previous
// list to diff against. It is not safe for concurrent use.
//
// Like every [Surface] it never fails and never panics while drawing: empty or
// inverted rectangles, zero-length glyph runs and draws through an empty clip
// or an ended layer are dropped and not recorded.
//
// [Surface.Clip] records one clip node (shape, parent and folded bounds) and
// returns a small sub-surface value; it never copies items. Square clips are
// folded into the bounds only, and so is a rounded clip whose rounded corners
// don't touch the parent's bounds, since its rounding can't show. Both are
// exact. [Surface.Layer] records one layer node and returns a sub-surface;
// drawing through a surface ends every open layer that isn't on its own
// chain. Because a layer's items are contiguous, a backend reads a group as
// one run: the items whose layer chain contains it. Sub-surfaces are pooled by
// the list and valid until [DisplayList.Reset].
type DisplayList struct {
	defines  []textureDefine
	pixels   []byte
	items    []item
	rects    []Rect
	shadows  []Shadow
	glyphs   []Glyph
	images   []Image
	filters  []BackdropFilter
	clips    []clipNode
	layers   []layerNode
	open     []LayerID
	subs     []*subSurface
	subUsed  int
	viewport geom.Size
	scale    float32
}

var _ Surface = (*DisplayList)(nil)

// NewDisplayList returns an empty list with a scale factor of 1.
func NewDisplayList() *DisplayList { return &DisplayList{scale: 1} }

// Reset discards the recorded items while keeping the allocated storage, the
// viewport and the scale factor.
func (l *DisplayList) Reset() {
	l.defines = l.defines[:0]
	l.pixels = l.pixels[:0]
	l.items = l.items[:0]
	l.rects = l.rects[:0]
	l.shadows = l.shadows[:0]
	l.glyphs = l.glyphs[:0]
	l.images = l.images[:0]
	l.filters = l.filters[:0]
	l.clips = l.clips[:0]
	l.layers = l.layers[:0]
	l.open = l.open[:0]
	l.subUsed = 0
}

type textureDefine struct {
	id            TextureID
	format        TextureFormat
	width, height int
	start, end    int
}

// DefineTexture copies a definition into the frame's pooled pixel storage.
func (l *DisplayList) DefineTexture(id TextureID, t TextureData) {
	bpp := t.Format.BytesPerPixel()
	n := len(t.Pixels)
	if bpp == 0 || t.Width <= 0 || t.Height <= 0 || n%bpp != 0 ||
		n/bpp%t.Width != 0 || n/bpp/t.Width != t.Height {
		return
	}
	if l.defines == nil {
		const initialDefinitions = 32
		const initialBytes = initialDefinitions * 8 * 16
		l.defines = make([]textureDefine, 0, initialDefinitions)
		l.pixels = make([]byte, 0, max(initialBytes, n))
	}
	start := len(l.pixels)
	l.pixels = append(l.pixels, t.Pixels...)
	l.defines = append(l.defines, textureDefine{id, t.Format, t.Width, t.Height, start, len(l.pixels)})
}

func (s *subSurface) DefineTexture(id TextureID, t TextureData) { s.list.DefineTexture(id, t) }

// Defines yields the frame's texture definitions in recording order. Pixels
// borrow the list's storage until Reset and must not be modified.
func (l *DisplayList) Defines() iter.Seq2[TextureID, TextureData] {
	return func(yield func(TextureID, TextureData) bool) {
		for _, d := range l.defines {
			pixels := l.pixels[d.start:d.end:d.end]
			if !yield(d.id, TextureData{d.format, d.width, d.height, pixels}) {
				return
			}
		}
	}
}

// SetViewport sets the drawable size in logical points and the factor that
// converts points to device pixels. A non-positive factor is treated as 1.
func (l *DisplayList) SetViewport(size geom.Size, scale float32) {
	if scale <= 0 {
		scale = 1
	}
	l.viewport = size
	l.scale = scale
}

// Viewport returns the drawable size in logical points and the scale factor.
func (l *DisplayList) Viewport() (geom.Size, float32) {
	if l.scale <= 0 {
		return l.viewport, 1
	}
	return l.viewport, l.scale
}

// drawable reports whether r has a positive width and height. NaN sizes are
// not drawable.
func drawable(r geom.Rect) bool {
	return r.Size.Width > 0 && r.Size.Height > 0
}

func validRect(r geom.Rect) bool {
	return r.Origin.X == r.Origin.X && r.Origin.Y == r.Origin.Y &&
		r.Size.Width >= 0 && r.Size.Height >= 0
}

func finiteOrZero(v float32) float32 {
	if v != v {
		return 0
	}
	return v
}

func cleanRadii(r CornerRadii) CornerRadii {
	return CornerRadii{
		finiteOrZero(r.TopLeft),
		finiteOrZero(r.TopRight),
		finiteOrZero(r.BottomRight),
		finiteOrZero(r.BottomLeft),
	}
}

func cleanLayer(opts LayerOptions) LayerOptions {
	t := finiteOrZero(opts.Transparency)
	opts.Transparency = max(0, min(t, 1))
	if opts.Blend > BlendExclusion {
		opts.Blend = BlendNormal
	}
	return opts
}

// roundingTouches reports whether the rounded corners of c can show inside
// the rectangle within.
func roundingTouches(c Clip, within geom.Rect) bool {
	b, r := c.Bounds, c.Radii
	x2 := b.Origin.X + b.Size.Width
	y2 := b.Origin.Y + b.Size.Height
	corner := func(radius, x, y float32) bool {
		if radius <= 0 {
			return false
		}
		square := geom.Rect{
			Origin: geom.Point{X: x, Y: y},
			Size:   geom.Size{Width: radius, Height: radius},
		}
		return within.Overlaps(square)
	}
	return corner(r.TopLeft, b.Origin.X, b.Origin.Y) ||
		corner(r.TopRight, x2-r.TopRight, b.Origin.Y) ||
		corner(r.BottomRight, x2-r.BottomRight, y2-r.BottomRight) ||
		corner(r.BottomLeft, b.Origin.X, y2-r.BottomLeft)
}

func (l *DisplayList) newClip(parent ClipID, bounds geom.Rect, radii CornerRadii) ClipID {
	if !validRect(bounds) {
		return l.addClip(clipNode{parent: parent})
	}
	shape := NewClip(bounds, cleanRadii(radii))
	folded := bounds
	var parentBounds geom.Rect
	hasParent := parent != NoClip
	switch {
	case hasParent:
		parentBounds = l.clips[parent-1].bounds
	case drawable(geom.Rect{Size: l.viewport}):
		parentBounds = geom.Rect{Size: l.viewport}
		hasParent = true
	}
	if hasParent {
		folded = parentBounds.Intersect(bounds)
		if !shape.Radii.IsZero() && !roundingTouches(shape, parentBounds) {
			shape.Radii = CornerRadii{}
		}
		if parent != NoClip && shape.Radii.IsZero() && folded == parentBounds {
			return parent
		}
	}
	if !drawable(folded) {
		return l.addClip(clipNode{parent: parent})
	}
	return l.addClip(clipNode{shape: shape, parent: parent, bounds: folded})
}

func (l *DisplayList) addClip(n clipNode) ClipID {
	l.clips = append(l.clips, n)
	return ClipID(len(l.clips))
}

func (l *DisplayList) newLayer(clip ClipID, parent LayerID, opts LayerOptions) LayerID {
	opts = cleanLayer(opts)
	ended := opts.Transparency >= 1
	if parent != NoLayer && l.layers[parent-1].ended {
		ended = true
	}
	l.layers = append(l.layers, layerNode{opts: opts, parent: parent, clip: clip, ended: ended})
	id := LayerID(len(l.layers))
	if !ended {
		l.open = append(l.open, id)
	}
	return id
}

func (l *DisplayList) onChain(layer, want LayerID) bool {
	for ; layer != NoLayer; layer = l.layers[layer-1].parent {
		if layer == want {
			return true
		}
	}
	return false
}

func (l *DisplayList) endOtherLayers(layer LayerID) {
	keep := l.open[:0]
	for _, id := range l.open {
		if l.onChain(layer, id) {
			keep = append(keep, id)
			continue
		}
		l.layers[id-1].ended = true
	}
	l.open = keep
}

func (l *DisplayList) admit(clip ClipID, layer LayerID) bool {
	if clip != NoClip && !drawable(l.clips[clip-1].bounds) {
		return false
	}
	if layer != NoLayer && l.layers[layer-1].ended {
		return false
	}
	if len(l.open) > 0 {
		l.endOtherLayers(layer)
	}
	return true
}

func (l *DisplayList) record(kind ItemKind, index, count int, clip ClipID, layer LayerID) {
	l.items = append(l.items, item{kind, clip, layer, uint32(index), uint32(count)})
}

func (l *DisplayList) sub(clip ClipID, layer LayerID) *subSurface {
	if l.subUsed == len(l.subs) {
		l.subs = append(l.subs, &subSurface{list: l})
	}
	s := l.subs[l.subUsed]
	l.subUsed++
	s.clip, s.layer = clip, layer
	return s
}

func (l *DisplayList) boundsOf(clip ClipID) geom.Rect {
	if clip == NoClip {
		return geom.Rect{Size: l.viewport}
	}
	return l.clips[clip-1].bounds
}

// Clip implements [Surface] for the whole frame.
func (l *DisplayList) Clip(bounds geom.Rect, radii CornerRadii) Surface {
	return l.sub(l.newClip(NoClip, bounds, radii), NoLayer)
}

// Layer implements [Surface] for the whole frame.
func (l *DisplayList) Layer(opts LayerOptions) Surface {
	return l.sub(NoClip, l.newLayer(NoClip, NoLayer, opts))
}

// Bounds implements [Surface]: the viewport rectangle.
func (l *DisplayList) Bounds() geom.Rect { return l.boundsOf(NoClip) }

// DrawShadow implements [Surface]. An inverted shadow box, or an empty one
// without spread, is dropped.
func (l *DisplayList) DrawShadow(shadow Shadow) { l.drawShadow(NoClip, NoLayer, shadow) }

// DrawRect implements [Surface]. An empty or inverted rectangle is dropped.
func (l *DisplayList) DrawRect(r Rect) { l.drawRect(NoClip, NoLayer, r) }

// DrawGlyphs implements [Surface]. An empty run is dropped.
func (l *DisplayList) DrawGlyphs(glyphs ...Glyph) { l.drawGlyphs(NoClip, NoLayer, glyphs) }

// DrawImage implements [Surface]. An empty or inverted image box is dropped.
func (l *DisplayList) DrawImage(img Image) { l.drawImage(NoClip, NoLayer, img) }

// DrawBackdropFilter implements [Surface]. An empty or inverted filter box is
// dropped.
func (l *DisplayList) DrawBackdropFilter(f BackdropFilter) {
	l.drawBackdropFilter(NoClip, NoLayer, f)
}

func (l *DisplayList) drawShadow(clip ClipID, layer LayerID, shadow Shadow) {
	size := shadow.Bounds.Size
	if !(size.Width >= 0 && size.Height >= 0) {
		return
	}
	if !drawable(shadow.Bounds) && !(shadow.SpreadRadius > 0) {
		return
	}
	if !l.admit(clip, layer) {
		return
	}
	l.record(ItemShadow, len(l.shadows), 1, clip, layer)
	l.shadows = append(l.shadows, shadow)
}

func (l *DisplayList) drawRect(clip ClipID, layer LayerID, r Rect) {
	if !drawable(r.Bounds) || !l.admit(clip, layer) {
		return
	}
	l.record(ItemRect, len(l.rects), 1, clip, layer)
	l.rects = append(l.rects, r)
}

func (l *DisplayList) drawGlyphs(clip ClipID, layer LayerID, glyphs []Glyph) {
	if len(glyphs) == 0 || !l.admit(clip, layer) {
		return
	}
	l.record(ItemGlyphs, len(l.glyphs), len(glyphs), clip, layer)
	l.glyphs = append(l.glyphs, glyphs...)
}

func (l *DisplayList) drawImage(clip ClipID, layer LayerID, img Image) {
	if !drawable(img.Bounds) || !l.admit(clip, layer) {
		return
	}
	img.Transparency = max(0, min(finiteOrZero(img.Transparency), 1))
	l.record(ItemImage, len(l.images), 1, clip, layer)
	l.images = append(l.images, img)
}

func (l *DisplayList) drawBackdropFilter(clip ClipID, layer LayerID, f BackdropFilter) {
	if !drawable(f.Bounds) || !l.admit(clip, layer) {
		return
	}
	l.record(ItemBackdropFilter, len(l.filters), 1, clip, layer)
	l.filters = append(l.filters, f)
}

// HasEffects reports whether the list holds backdrop filters or layers, which
// a driver may need an offscreen pass for.
func (l *DisplayList) HasEffects() bool {
	return len(l.filters) > 0 || len(l.layers) > 0
}

// Len returns the number of items.
func (l *DisplayList) Len() int { return len(l.items) }

// ClipBounds returns the folded rectangle of a clip chain: the intersection
// of every clip's rectangle, empty when nothing can show. For [NoClip] it is
// the viewport.
func (l *DisplayList) ClipBounds(id ClipID) geom.Rect {
	if int(id) > len(l.clips) {
		return geom.Rect{}
	}
	return l.boundsOf(id)
}

// RoundedClips returns the rounded clips of a chain, innermost first. Square
// clips, and rounded clips folded into the bounds, are not included. The
// folded [DisplayList.ClipBounds] still bounds every draw.
func (l *DisplayList) RoundedClips(id ClipID) iter.Seq[Clip] {
	return func(yield func(Clip) bool) {
		for id != NoClip && int(id) <= len(l.clips) {
			n := l.clips[id-1]
			if !n.shape.Radii.IsZero() && !yield(n.shape) {
				return
			}
			id = n.parent
		}
	}
}

// LayerInfo returns how a layer is composited, its parent layer and the clip
// it keeps. An unknown ID returns the zero values.
func (l *DisplayList) LayerInfo(id LayerID) (opts LayerOptions, parent LayerID, clip ClipID) {
	if id == NoLayer || int(id) > len(l.layers) {
		return LayerOptions{}, NoLayer, NoClip
	}
	n := l.layers[id-1]
	return n.opts, n.parent, n.clip
}

// Item is one recorded command, read through typed accessors. It borrows the
// list's storage and is valid until the next [DisplayList.Reset]. The accessor
// of another kind panics, like slog.Value.
type Item struct {
	list *DisplayList
	it   item
}

// Items returns the recorded items in draw order.
func (l *DisplayList) Items() iter.Seq[Item] {
	return func(yield func(Item) bool) {
		for _, it := range l.items {
			if !yield(Item{l, it}) {
				return
			}
		}
	}
}

func (i Item) want(kind ItemKind, accessor string) {
	if i.it.kind != kind {
		wrongKind(accessor)
	}
}

func wrongKind(accessor string) {
	panic("backend: Item." + accessor + " called on an item of another kind")
}

// Kind returns the item's kind.
func (i Item) Kind() ItemKind { return i.it.kind }

// Clip returns the clip of the surface the item was drawn through.
func (i Item) Clip() ClipID { return i.it.clip }

// Layer returns the innermost layer the item was drawn through.
func (i Item) Layer() LayerID { return i.it.layer }

// Rect returns the payload of an [ItemRect].
func (i Item) Rect() Rect {
	i.want(ItemRect, "Rect")
	return i.list.rects[i.it.index]
}

// Shadow returns the payload of an [ItemShadow].
func (i Item) Shadow() Shadow {
	i.want(ItemShadow, "Shadow")
	return i.list.shadows[i.it.index]
}

// Glyphs returns the glyph run of an [ItemGlyphs]. The slice is shared with
// the list, valid until Reset, and must not be modified.
func (i Item) Glyphs() []Glyph {
	i.want(ItemGlyphs, "Glyphs")
	return i.list.glyphs[i.it.index : i.it.index+i.it.count]
}

// Image returns the payload of an [ItemImage].
func (i Item) Image() Image {
	i.want(ItemImage, "Image")
	return i.list.images[i.it.index]
}

// BackdropFilter returns the payload of an [ItemBackdropFilter].
func (i Item) BackdropFilter() BackdropFilter {
	i.want(ItemBackdropFilter, "BackdropFilter")
	return i.list.filters[i.it.index]
}

type subSurface struct {
	list  *DisplayList
	clip  ClipID
	layer LayerID
}

var _ Surface = (*subSurface)(nil)

func (s *subSurface) Viewport() (geom.Size, float32) { return s.list.Viewport() }

func (s *subSurface) Clip(bounds geom.Rect, radii CornerRadii) Surface {
	return s.list.sub(s.list.newClip(s.clip, bounds, radii), s.layer)
}

func (s *subSurface) Layer(opts LayerOptions) Surface {
	return s.list.sub(s.clip, s.list.newLayer(s.clip, s.layer, opts))
}

func (s *subSurface) Bounds() geom.Rect { return s.list.boundsOf(s.clip) }

func (s *subSurface) DrawRect(r Rect) { s.list.drawRect(s.clip, s.layer, r) }

func (s *subSurface) DrawShadow(sh Shadow) { s.list.drawShadow(s.clip, s.layer, sh) }

func (s *subSurface) DrawGlyphs(glyphs ...Glyph) { s.list.drawGlyphs(s.clip, s.layer, glyphs) }

func (s *subSurface) DrawImage(img Image) { s.list.drawImage(s.clip, s.layer, img) }

func (s *subSurface) DrawBackdropFilter(f BackdropFilter) {
	s.list.drawBackdropFilter(s.clip, s.layer, f)
}
