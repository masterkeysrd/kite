package backend

import (
	"iter"

	"github.com/masterkeysrd/kite/core/geom"
)

// ItemKind identifies the kind of an [Item] and the payload it carries.
type ItemKind uint8

// Item kinds.
const (
	// ItemPushClip pushes a clip; see [Item.Clip].
	ItemPushClip ItemKind = iota
	// ItemPopClip pops the innermost clip.
	ItemPopClip
	// ItemShadow draws a shadow; see [Item.Shadow].
	ItemShadow
	// ItemRect draws a rectangle; see [Item.Rect].
	ItemRect
	// ItemGlyphs draws one glyph run; see [Item.Glyphs].
	ItemGlyphs
	// ItemImage draws an image; see [Item.Image].
	ItemImage
	// ItemBackdropFilter applies a filter; see [Item.BackdropFilter].
	ItemBackdropFilter
	// ItemPushBlend pushes a blend mode; see [Item.Blend].
	ItemPushBlend
	// ItemPopBlend pops the innermost blend mode.
	ItemPopBlend
)

type item struct {
	kind         ItemKind
	index, count uint32
}

// DisplayList is the standard [Surface]: it records a frame for reading back,
// like the terminal backend's Buffer. Storage is private (typed payload slices
// plus an order stream of kind, index and count); readers use
// [DisplayList.Items]. [DisplayList.Reset] truncates and keeps capacity, so a
// pooled list allocates nothing after warm-up. A backend may keep the previous
// list to diff against. It is not safe for concurrent use.
//
// Like every [Surface] it never fails and never panics while drawing: empty or
// inverted rectangles, zero-length glyph runs, unknown blend modes and
// unbalanced pops are dropped and not recorded.
type DisplayList struct {
	items     []item
	rects     []Rect
	shadows   []Shadow
	glyphs    []Glyph
	images    []Image
	clips     []Clip
	clipStack []int
	filters   []BackdropFilter
	blends    []BlendMode
	blendOpen int
	viewport  geom.Size
	scale     float32
	clear     Color
}

var _ Surface = (*DisplayList)(nil)

// NewDisplayList returns an empty list with a scale factor of 1.
func NewDisplayList() *DisplayList { return &DisplayList{scale: 1} }

// Reset discards the recorded items while keeping the allocated storage, the
// viewport, the scale factor and the clear color.
func (l *DisplayList) Reset() {
	l.items = l.items[:0]
	l.rects = l.rects[:0]
	l.shadows = l.shadows[:0]
	l.glyphs = l.glyphs[:0]
	l.images = l.images[:0]
	l.clips = l.clips[:0]
	l.clipStack = l.clipStack[:0]
	l.filters = l.filters[:0]
	l.blends = l.blends[:0]
	l.blendOpen = 0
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

// SetClearColor sets the color the frame is cleared to before any item runs.
func (l *DisplayList) SetClearColor(c Color) { l.clear = c }

// ClearColor returns the color the frame is cleared to.
func (l *DisplayList) ClearColor() Color { return l.clear }

func (l *DisplayList) record(kind ItemKind, index, count int) {
	l.items = append(l.items, item{kind, uint32(index), uint32(count)})
}

// drawable reports whether r has a positive width and height. NaN sizes are
// not drawable.
func drawable(r geom.Rect) bool {
	return r.Size.Width > 0 && r.Size.Height > 0
}

func (l *DisplayList) currentClip() (Clip, bool) {
	if len(l.clipStack) == 0 {
		return Clip{}, false
	}
	return l.clips[l.clipStack[len(l.clipStack)-1]], true
}

// PushClip implements [Surface]. The recorded clip is already intersected with
// the clips below it.
func (l *DisplayList) PushClip(bounds geom.Rect, radii CornerRadii) {
	clip := NewClip(bounds, radii)
	if parent, ok := l.currentClip(); ok {
		clip = parent.Intersect(bounds, radii)
	}
	index := len(l.clips)
	l.record(ItemPushClip, index, 1)
	l.clipStack = append(l.clipStack, index)
	l.clips = append(l.clips, clip)
}

// PopClip implements [Surface]. A pop with no open clip is dropped.
func (l *DisplayList) PopClip() {
	if len(l.clipStack) == 0 {
		return
	}
	l.clipStack = l.clipStack[:len(l.clipStack)-1]
	l.record(ItemPopClip, 0, 0)
}

// DrawShadow implements [Surface]. An inverted shadow box, or an empty one
// without spread, is dropped.
func (l *DisplayList) DrawShadow(shadow Shadow) {
	size := shadow.Bounds.Size
	if !(size.Width >= 0 && size.Height >= 0) {
		return
	}
	if !drawable(shadow.Bounds) && !(shadow.SpreadRadius > 0) {
		return
	}
	l.record(ItemShadow, len(l.shadows), 1)
	l.shadows = append(l.shadows, shadow)
}

// DrawRect implements [Surface]. An empty or inverted rectangle is dropped.
func (l *DisplayList) DrawRect(r Rect) {
	if !drawable(r.Bounds) {
		return
	}
	l.record(ItemRect, len(l.rects), 1)
	l.rects = append(l.rects, r)
}

// DrawGlyphs implements [Surface]. An empty run is dropped.
func (l *DisplayList) DrawGlyphs(glyphs ...Glyph) {
	if len(glyphs) == 0 {
		return
	}
	l.record(ItemGlyphs, len(l.glyphs), len(glyphs))
	l.glyphs = append(l.glyphs, glyphs...)
}

// DrawImage implements [Surface]. An empty or inverted image box is dropped.
func (l *DisplayList) DrawImage(img Image) {
	if !drawable(img.Bounds) {
		return
	}
	l.record(ItemImage, len(l.images), 1)
	l.images = append(l.images, img)
}

// DrawBackdropFilter implements [Surface]. An empty or inverted filter box is
// dropped.
func (l *DisplayList) DrawBackdropFilter(f BackdropFilter) {
	if !drawable(f.Bounds) {
		return
	}
	l.record(ItemBackdropFilter, len(l.filters), 1)
	l.filters = append(l.filters, f)
}

// PushBlend implements [Surface]. An unknown blend mode is dropped; the next
// PopBlend still matches the last recorded push.
func (l *DisplayList) PushBlend(mode BlendMode) {
	if mode > BlendExclusion {
		return
	}
	l.record(ItemPushBlend, len(l.blends), 1)
	l.blends = append(l.blends, mode)
	l.blendOpen++
}

// PopBlend implements [Surface]. A pop with no open blend mode is dropped.
func (l *DisplayList) PopBlend() {
	if l.blendOpen == 0 {
		return
	}
	l.blendOpen--
	l.record(ItemPopBlend, 0, 0)
}

// HasEffects reports whether the list holds backdrop filters or blend modes,
// which a driver may need an offscreen pass for.
func (l *DisplayList) HasEffects() bool {
	return len(l.filters) > 0 || len(l.blends) > 0
}

// Len returns the number of items.
func (l *DisplayList) Len() int { return len(l.items) }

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

// Clip returns the payload of an [ItemPushClip], already intersected with the
// clips below it.
func (i Item) Clip() Clip {
	i.want(ItemPushClip, "Clip")
	return i.list.clips[i.it.index]
}

// Blend returns the payload of an [ItemPushBlend].
func (i Item) Blend() BlendMode {
	i.want(ItemPushBlend, "Blend")
	return i.list.blends[i.it.index]
}

// BackdropFilter returns the payload of an [ItemBackdropFilter].
func (i Item) BackdropFilter() BackdropFilter {
	i.want(ItemBackdropFilter, "BackdropFilter")
	return i.list.filters[i.it.index]
}
