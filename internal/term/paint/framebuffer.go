package paint

import (
	"image/color"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/blend"
	"github.com/masterkeysrd/kite/term/backend"
	"github.com/masterkeysrd/kite/term/style"
)

var (
	defaultDarkFg                   = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	defaultDarkBg                   = color.RGBA{R: 0, G: 0, B: 0, A: 255}
	defaultLightFg                  = color.RGBA{R: 0, G: 0, B: 0, A: 255}
	defaultLightBg                  = color.RGBA{R: 255, G: 255, B: 255, A: 255}
	defaultDarkFgColor  color.Color = defaultDarkFg
	defaultLightFgColor color.Color = defaultLightFg
)

// FrameBuffer is the concrete Surface implementation used by the paint engine.
// It holds a 2-D grid of Cells indexed by (x, y), a monotonically-increasing
// frame version counter, and a dirty rectangle that grows as cells are written.
//
// FrameBuffer is not safe for concurrent use.
type FrameBuffer struct {
	cells          []Cell         // flat array: cells[y*width + x]
	bounds         geom.CellRect  // absolute position and size of this buffer
	version        uint64         // incremented by each Flush / BeginFrame call
	dirty          *geom.CellRect // nil when no cell has been written this frame
	blendCache     map[uint64]color.Color
	blendModeCache map[blendModeKey]color.Color
	colorCache     map[uint32]color.Color
	scheme         style.ColorScheme
	defaultFg      color.RGBA
	defaultBg      color.RGBA
}

// NewFrameBuffer creates a FrameBuffer positioned at origin (ox, oy) with the
// given width and height. All cells are initialised to zero values.
func NewFrameBuffer(ox, oy, width, height int) *FrameBuffer {
	return &FrameBuffer{
		cells: make([]Cell, width*height),
		bounds: geom.CellRect{
			Origin: geom.CellPoint{X: ox, Y: oy},
			Size:   geom.CellSize{Width: width, Height: height},
		},
		blendCache: make(map[uint64]color.Color),
		colorCache: make(map[uint32]color.Color),
		defaultFg:  defaultDarkFg,
		defaultBg:  defaultDarkBg,
	}
}

// SetColorScheme configures the default foreground and background fallback
// colors used when blending over [style.TerminalDefault] or empty cells.
// Changing the scheme clears any cached color blends.
func (fb *FrameBuffer) SetColorScheme(scheme style.ColorScheme) {
	var fg, bg color.RGBA
	if scheme == style.ColorSchemeLight {
		fg, bg = defaultLightFg, defaultLightBg
	} else {
		fg, bg = defaultDarkFg, defaultDarkBg
	}
	if fb.scheme == scheme && fb.defaultFg == fg && fb.defaultBg == bg {
		return
	}
	fb.scheme = scheme
	fb.defaultFg = fg
	fb.defaultBg = bg
	if fb.blendCache != nil {
		clear(fb.blendCache)
	}
	if fb.blendModeCache != nil {
		clear(fb.blendModeCache)
	}
}

// DefaultFg returns the active fallback foreground color for [style.TerminalDefault].
func (fb *FrameBuffer) DefaultFg() color.RGBA {
	if fb.defaultFg.A == 0 {
		return defaultDarkFg
	}
	return fb.defaultFg
}

func (fb *FrameBuffer) defaultFgColor() color.Color {
	if fb.scheme == style.ColorSchemeLight && fb.defaultFg == defaultLightFg {
		return defaultLightFgColor
	}
	if fb.defaultFg.A == 0 || fb.defaultFg == defaultDarkFg {
		return defaultDarkFgColor
	}
	return fb.boxNRGBA(color.NRGBA{R: fb.defaultFg.R, G: fb.defaultFg.G, B: fb.defaultFg.B, A: fb.defaultFg.A})
}

// DefaultBg returns the active fallback background color for empty or
// [style.TerminalDefault] backdrops.
func (fb *FrameBuffer) DefaultBg() color.RGBA {
	if fb.defaultBg.A == 0 {
		return defaultDarkBg
	}
	return fb.defaultBg
}

// Reset clears the buffer content and resets the dirty rect.
func (fb *FrameBuffer) Reset() {
	for i := range fb.cells {
		fb.cells[i] = Cell{}
	}
	fb.dirty = nil
	if len(fb.blendCache) > 1024 {
		clear(fb.blendCache)
	}
	if len(fb.blendModeCache) > 1024 {
		clear(fb.blendModeCache)
	}
	if len(fb.colorCache) > 1024 {
		clear(fb.colorCache)
	}
}

// Set writes cell c into position (x, y). The coordinates are absolute
// (same space as Bounds). Calls outside the buffer's bounds are silently
// ignored.
//
// If c.Bg is color.Transparent, the existing background color in the cell is
// preserved. If c.Fg is translucent (0 < alpha < 255) and not
// [style.TerminalDefault], it is alpha-blended against the resolved cell
// background.
func (fb *FrameBuffer) Set(x, y int, c Cell) {
	if !fb.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		return
	}
	lx := x - fb.bounds.Origin.X
	ly := y - fb.bounds.Origin.Y
	idx := ly*fb.bounds.Size.Width + lx

	if c.Bg == nil || isTransparent(c.Bg) {
		c.Bg = fb.cells[idx].Bg
	} else {
		c.Bg = fb.blendColors(fb.cells[idx].Bg, c.Bg)
	}

	if c.Fg != nil && !style.IsTerminalDefault(c.Fg) {
		if rgba, ok := c.Fg.(color.RGBA); ok {
			if rgba.A > 0 && rgba.A < 255 {
				c.Fg = fb.blendColors(c.Bg, c.Fg)
			}
		} else {
			fgNRGBA := toNRGBA(c.Fg)
			if fgNRGBA.A > 0 && fgNRGBA.A < 255 {
				c.Fg = fb.blendColors(c.Bg, c.Fg)
			}
		}
	}

	fb.cells[idx] = c
	fb.growDirty(x, y)
}

// BlendBackdrop composites a translucent scrim color over the cell at (x, y)
// while preserving the existing glyph content, width, text style, and border
// style. Both the cell's background and any visible foreground are blended
// toward bg. An opaque bg overwrites the cell like an opaque fill.
func (fb *FrameBuffer) BlendBackdrop(x, y int, bg color.Color) {
	if !fb.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		return
	}
	if bg == nil || isTransparent(bg) {
		return
	}

	cNRGBA := toNRGBA(bg)
	if cNRGBA.A == 0 {
		return
	}
	if cNRGBA.A == 255 {
		fb.Set(x, y, Cell{
			Cell: backend.Cell{
				Content: " ",
				Width:   1,
				Fg:      color.Transparent,
				Bg:      bg,
			},
		})
		return
	}

	lx := x - fb.bounds.Origin.X
	ly := y - fb.bounds.Origin.Y
	idx := ly*fb.bounds.Size.Width + lx
	existing := fb.cells[idx]

	existing.Bg = fb.blendColors(existing.Bg, bg)
	if hasVisibleGlyph(existing) {
		fg := existing.Fg
		if fg == nil || style.IsTerminalDefault(fg) {
			fg = fb.defaultFgColor()
		}
		if !isTransparent(fg) {
			existing.Fg = fb.blendColors(fg, bg)
		}
	}

	fb.cells[idx] = existing
	fb.growDirty(x, y)
}

// ApplyBackdropFilter transforms the existing cell's foreground (resolving
// nil/TerminalDefault via [FrameBuffer.DefaultFg] when the cell has visible
// content) and background (resolving empty/TerminalDefault via
// [FrameBuffer.DefaultBg]) through m while preserving Content, Width, Style,
// and BorderStyle.
func (fb *FrameBuffer) ApplyBackdropFilter(x, y int, m blend.Matrix) {
	if !fb.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		return
	}
	if m.IsIdentity() {
		return
	}

	lx := x - fb.bounds.Origin.X
	ly := y - fb.bounds.Origin.Y
	idx := ly*fb.bounds.Size.Width + lx
	existing := fb.cells[idx]

	bgNRGBA := toNRGBA(existing.Bg)
	if bgNRGBA.A == 0 {
		def := fb.DefaultBg()
		bgNRGBA = color.NRGBA{R: def.R, G: def.G, B: def.B, A: 255}
	}
	existing.Bg = fb.boxNRGBA(m.ApplyNRGBA(bgNRGBA))

	if hasVisibleGlyph(existing) {
		var fgNRGBA color.NRGBA
		if existing.Fg == nil || style.IsTerminalDefault(existing.Fg) {
			def := fb.DefaultFg()
			fgNRGBA = color.NRGBA{R: def.R, G: def.G, B: def.B, A: 255}
		} else if !isTransparent(existing.Fg) {
			fgNRGBA = toNRGBA(existing.Fg)
		}
		if fgNRGBA.A > 0 {
			existing.Fg = fb.boxNRGBA(m.ApplyNRGBA(fgNRGBA))
		}
	}

	fb.cells[idx] = existing
	fb.growDirty(x, y)
}

// SetBlended writes cell c into position (x, y), compositing non-transparent
// Bg and Fg colors against the existing cell using mode via [blend.BlendNRGBA].
func (fb *FrameBuffer) SetBlended(x, y int, c Cell, mode blend.Mode) {
	if mode == blend.Normal {
		fb.Set(x, y, c)
		return
	}
	if !fb.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		return
	}

	lx := x - fb.bounds.Origin.X
	ly := y - fb.bounds.Origin.Y
	idx := ly*fb.bounds.Size.Width + lx
	existing := fb.cells[idx]

	if c.Bg == nil || isTransparent(c.Bg) {
		c.Bg = existing.Bg
	} else if !style.IsTerminalDefault(c.Bg) {
		dstBg := toNRGBA(existing.Bg)
		if dstBg.A == 0 {
			def := fb.DefaultBg()
			dstBg = color.NRGBA{R: def.R, G: def.G, B: def.B, A: 255}
		}
		c.Bg = fb.blendModeNRGBA(dstBg, toNRGBA(c.Bg), mode)
	}

	if c.Fg != nil && !style.IsTerminalDefault(c.Fg) && !isTransparent(c.Fg) {
		dstBg := toNRGBA(c.Bg)
		if dstBg.A == 0 {
			def := fb.DefaultBg()
			dstBg = color.NRGBA{R: def.R, G: def.G, B: def.B, A: 255}
		}
		c.Fg = fb.blendModeNRGBA(dstBg, toNRGBA(c.Fg), mode)
	}

	fb.cells[idx] = c
	fb.growDirty(x, y)
}

// BlendBackdropMode composites a translucent scrim color bg over the cell at
// (x, y) using mode while preserving existing glyph content, width, text style,
// and border style.
func (fb *FrameBuffer) BlendBackdropMode(x, y int, bg color.Color, mode blend.Mode) {
	if mode == blend.Normal {
		fb.BlendBackdrop(x, y, bg)
		return
	}
	if !fb.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		return
	}
	if bg == nil || isTransparent(bg) {
		return
	}
	srcBg := toNRGBA(bg)
	if srcBg.A == 0 {
		return
	}
	if srcBg.A == 255 {
		fb.SetBlended(x, y, Cell{
			Cell: backend.Cell{
				Content: " ",
				Width:   1,
				Fg:      color.Transparent,
				Bg:      bg,
			},
		}, mode)
		return
	}

	lx := x - fb.bounds.Origin.X
	ly := y - fb.bounds.Origin.Y
	idx := ly*fb.bounds.Size.Width + lx
	existing := fb.cells[idx]

	dstBg := toNRGBA(existing.Bg)
	if dstBg.A == 0 {
		def := fb.DefaultBg()
		dstBg = color.NRGBA{R: def.R, G: def.G, B: def.B, A: 255}
	}
	existing.Bg = fb.blendModeNRGBA(dstBg, srcBg, mode)

	if hasVisibleGlyph(existing) {
		var fgNRGBA color.NRGBA
		if existing.Fg == nil || style.IsTerminalDefault(existing.Fg) {
			def := fb.DefaultFg()
			fgNRGBA = color.NRGBA{R: def.R, G: def.G, B: def.B, A: 255}
		} else if !isTransparent(existing.Fg) {
			fgNRGBA = toNRGBA(existing.Fg)
		}
		if fgNRGBA.A > 0 {
			existing.Fg = fb.blendModeNRGBA(fgNRGBA, srcBg, mode)
		}
	}

	fb.cells[idx] = existing
	fb.growDirty(x, y)
}

func hasVisibleGlyph(c Cell) bool {
	return (c.Content != "" && c.Content != " ") ||
		c.BorderStyle != BorderNone ||
		c.Style&(AttrUnderline|AttrStrikethrough|AttrInverse) != 0
}

// CellAt returns the cell at absolute position (x, y). If the position is out of
// bounds an empty Cell is returned.
func (fb *FrameBuffer) CellAt(x, y int) Cell {
	if !fb.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		return Cell{}
	}
	lx := x - fb.bounds.Origin.X
	ly := y - fb.bounds.Origin.Y
	return fb.cells[ly*fb.bounds.Size.Width+lx]
}

// Bounds returns the full drawable area of the buffer.
func (fb *FrameBuffer) Bounds() geom.CellRect { return fb.bounds }

// Clip returns a clippedSurface that restricts writes to the intersection of
// fb's bounds and r. The returned Surface still accepts absolute coordinates.
func (fb *FrameBuffer) Clip(r geom.CellRect) Surface {
	clipped := fb.bounds.Intersect(r)
	return &clippedSurface{fb: fb, bounds: clipped}
}

// Version returns the current frame version counter.
func (fb *FrameBuffer) Version() uint64 { return fb.version }

// BumpVersion increments the frame version, signalling the start of a new
// frame. The dirty rect is also reset.
func (fb *FrameBuffer) BumpVersion() {
	fb.version++
	fb.dirty = nil
}

// DirtyRect returns the bounding rectangle of all cells written since the last
// BumpVersion call. If no cell has been written, ok is false.
func (fb *FrameBuffer) DirtyRect() (r geom.CellRect, ok bool) {
	if fb.dirty == nil {
		return geom.CellRect{}, false
	}
	return *fb.dirty, true
}

// growDirty expands the dirty rect to include the absolute position (x, y).
func (fb *FrameBuffer) growDirty(x, y int) {
	if fb.dirty == nil {
		fb.dirty = &geom.CellRect{
			Origin: geom.CellPoint{X: x, Y: y},
			Size:   geom.CellSize{Width: 1, Height: 1},
		}
		return
	}
	d := fb.dirty
	x2 := max(d.Origin.X+d.Size.Width, x+1)
	y2 := max(d.Origin.Y+d.Size.Height, y+1)
	d.Origin.X = min(d.Origin.X, x)
	d.Origin.Y = min(d.Origin.Y, y)
	d.Size.Width = x2 - d.Origin.X
	d.Size.Height = y2 - d.Origin.Y
}

// clippedSurface wraps a FrameBuffer and restricts Set calls to a sub-rect.
type clippedSurface struct {
	fb     *FrameBuffer
	bounds geom.CellRect
}

// Set writes cell c at (x, y) only if the position lies within the clip rect.
func (cs *clippedSurface) Set(x, y int, c Cell) {
	if !cs.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		return
	}
	cs.fb.Set(x, y, c)
}

// BlendBackdrop composites bg over (x, y) if the position lies within the clip rect.
func (cs *clippedSurface) BlendBackdrop(x, y int, bg color.Color) {
	if !cs.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		return
	}
	cs.fb.BlendBackdrop(x, y, bg)
}

// ApplyBackdropFilter transforms the cell at (x, y) through m if it lies within the clip rect.
func (cs *clippedSurface) ApplyBackdropFilter(x, y int, m blend.Matrix) {
	if !cs.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		return
	}
	cs.fb.ApplyBackdropFilter(x, y, m)
}

// SetBlended writes cell c at (x, y) with mode if the position lies within the clip rect.
func (cs *clippedSurface) SetBlended(x, y int, c Cell, mode blend.Mode) {
	if !cs.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		return
	}
	cs.fb.SetBlended(x, y, c, mode)
}

// BlendBackdropMode composites bg over (x, y) with mode if it lies within the clip rect.
func (cs *clippedSurface) BlendBackdropMode(x, y int, bg color.Color, mode blend.Mode) {
	if !cs.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		return
	}
	cs.fb.BlendBackdropMode(x, y, bg, mode)
}

// DefaultFg returns the underlying framebuffer's fallback foreground color.
func (cs *clippedSurface) DefaultFg() color.RGBA {
	return cs.fb.DefaultFg()
}

// Bounds returns the clipped drawable area.
func (cs *clippedSurface) Bounds() geom.CellRect { return cs.bounds }

// Clip returns a further-clipped surface whose bounds is the intersection of
// cs's bounds and r.
func (cs *clippedSurface) Clip(r geom.CellRect) Surface {
	return &clippedSurface{fb: cs.fb, bounds: cs.bounds.Intersect(r)}
}

// CellAt returns the cell at absolute position (x, y) if it lies within the
// clip rect and the global framebuffer bounds.
func (cs *clippedSurface) CellAt(x, y int) Cell {
	if !cs.bounds.Contains(geom.CellPoint{X: x, Y: y}) {
		return Cell{}
	}
	return cs.fb.CellAt(x, y)
}

type blendModeKey struct {
	parent uint32
	child  uint32
	mode   blend.Mode
}

func nrgbaKey(c color.NRGBA) uint32 {
	return uint32(c.R)<<24 | uint32(c.G)<<16 | uint32(c.B)<<8 | uint32(c.A)
}

func toNRGBA(c color.Color) color.NRGBA {
	if c == nil || style.IsTerminalDefault(c) {
		return color.NRGBA{}
	}
	switch v := c.(type) {
	case color.NRGBA:
		if v.A == 0 {
			return color.NRGBA{}
		}
		return v
	case color.RGBA:
		switch v.A {
		case 255:
			return color.NRGBA{R: v.R, G: v.G, B: v.B, A: 255}
		case 0:
			return color.NRGBA{}
		default:
			a := uint32(v.A)
			return color.NRGBA{
				R: uint8(min(255, (uint32(v.R)*255)/a)),
				G: uint8(min(255, (uint32(v.G)*255)/a)),
				B: uint8(min(255, (uint32(v.B)*255)/a)),
				A: v.A,
			}
		}
	default:
		return color.NRGBAModel.Convert(c).(color.NRGBA)
	}
}

func (fb *FrameBuffer) blendColors(parent, child color.Color) color.Color {
	if child == nil || isTransparent(child) {
		return parent
	}
	if style.IsTerminalDefault(child) {
		return style.TerminalDefault
	}
	if cRGBA, ok := child.(color.RGBA); ok && cRGBA.A == 255 {
		return child
	}

	cNRGBA := toNRGBA(child)
	if cNRGBA.A == 0 {
		return parent
	}
	if cNRGBA.A == 255 {
		return child
	}

	pNRGBA := toNRGBA(parent)
	if pNRGBA.A == 0 {
		def := fb.DefaultBg()
		pNRGBA = color.NRGBA{R: def.R, G: def.G, B: def.B, A: 255}
	}

	if fb.blendCache == nil {
		fb.blendCache = make(map[uint64]color.Color)
	}

	key := uint64(nrgbaKey(pNRGBA))<<32 | uint64(nrgbaKey(cNRGBA))

	if cached, ok := fb.blendCache[key]; ok {
		return cached
	}

	a := uint16(cNRGBA.A)
	invA := 255 - a

	r := uint8((uint16(cNRGBA.R)*a + uint16(pNRGBA.R)*invA) / 255)
	g := uint8((uint16(cNRGBA.G)*a + uint16(pNRGBA.G)*invA) / 255)
	b := uint8((uint16(cNRGBA.B)*a + uint16(pNRGBA.B)*invA) / 255)

	blended := fb.boxNRGBA(color.NRGBA{R: r, G: g, B: b, A: 255})
	fb.blendCache[key] = blended
	return blended
}

func (fb *FrameBuffer) blendModeNRGBA(dst, src color.NRGBA, mode blend.Mode) color.Color {
	if fb.blendModeCache == nil {
		fb.blendModeCache = make(map[blendModeKey]color.Color)
	}
	key := blendModeKey{
		parent: nrgbaKey(dst),
		child:  nrgbaKey(src),
		mode:   mode,
	}
	if cached, ok := fb.blendModeCache[key]; ok {
		return cached
	}
	blended := fb.boxNRGBA(blend.BlendNRGBA(dst, src, mode))
	fb.blendModeCache[key] = blended
	return blended
}

func (fb *FrameBuffer) boxNRGBA(c color.NRGBA) color.Color {
	if c.A == 0 {
		return color.Transparent
	}
	if fb.colorCache == nil {
		fb.colorCache = make(map[uint32]color.Color)
	}
	key := nrgbaKey(c)
	if cached, ok := fb.colorCache[key]; ok {
		return cached
	}
	boxed := nrgbaToColor(c)
	fb.colorCache[key] = boxed
	return boxed
}

func nrgbaToColor(c color.NRGBA) color.Color {
	if c.A == 255 {
		return color.RGBA{R: c.R, G: c.G, B: c.B, A: 255}
	}
	if c.A == 0 {
		return color.Transparent
	}
	return c
}
