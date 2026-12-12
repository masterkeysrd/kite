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

// Canvas composites directly into a borrowed backend surface.
type Canvas struct {
	bounds geom.CellRect
	depth  int
	*canvasState
}

type canvasState struct {
	target         backend.Surface
	clips          []Canvas
	borders        borderIndex
	row            []backend.Cell
	uniform        [16]uniformBlend
	blendCache     map[uint64]color.Color
	blendModeCache map[blendModeKey]color.Color
	colorCache     map[uint32]color.Color
	scheme         style.ColorScheme
	defaultFg      color.RGBA
	defaultBg      color.RGBA
}

// NewFrameBuffer positions a standalone canvas at (ox, oy).
func NewFrameBuffer(ox, oy, width, height int) *Canvas {
	buf := backend.NewBuffer(ox+width, oy+height)
	fb := new(Canvas)
	if ox == 0 && oy == 0 {
		fb.Bind(buf)
	} else {
		fb.Bind(buf.Clip(geom.CellRect{
			Origin: geom.CellPoint{X: ox, Y: oy},
			Size:   geom.CellSize{Width: width, Height: height},
		}))
	}
	return fb
}

func (fb *Canvas) initState() {
	if fb.canvasState == nil {
		fb.canvasState = new(canvasState)
	}
}

// SetColorScheme configures the fallback colors used for terminal defaults.
func (fb *Canvas) SetColorScheme(scheme style.ColorScheme) {
	fb.initState()
	fg, bg := defaultDarkFg, defaultDarkBg
	if scheme == style.ColorSchemeLight {
		fg, bg = defaultLightFg, defaultLightBg
	}
	if fb.scheme == scheme && fb.defaultFg == fg && fb.defaultBg == bg {
		return
	}
	fb.scheme = scheme
	fb.defaultFg = fg
	fb.defaultBg = bg
	clear(fb.blendCache)
	clear(fb.blendModeCache)
}

// DefaultFg returns the active fallback foreground color.
func (fb *Canvas) DefaultFg() color.RGBA {
	if fb.canvasState == nil || fb.defaultFg.A == 0 {
		return defaultDarkFg
	}
	return fb.defaultFg
}

func (fb *Canvas) defaultFgColor() color.Color {
	if fb.DefaultFg() == defaultLightFg {
		return defaultLightFgColor
	}
	return defaultDarkFgColor
}

// DefaultBg returns the fallback for empty or terminal-default backdrops.
func (fb *Canvas) DefaultBg() color.RGBA {
	if fb.canvasState == nil || fb.defaultBg.A == 0 {
		return defaultDarkBg
	}
	return fb.defaultBg
}

// Reset clears a standalone frame.
func (fb *Canvas) Reset() {
	fb.target.Fill(fb.bounds, backend.Cell{})
	fb.resetMetadata()
}

// Bind attaches the canvas to a blank backend frame.
func (fb *Canvas) Bind(target backend.Surface) {
	fb.initState()
	fb.target = target
	fb.depth = 0
	fb.bounds = target.Bounds()
	fb.resetMetadata()
}

// Bound reports whether the canvas holds a backend frame.
func (fb *Canvas) Bound() bool { return fb.canvasState != nil && fb.target != nil }

// Release drops the borrowed surface without discarding reusable paint caches.
func (fb *Canvas) Release() {
	if fb.canvasState != nil {
		fb.target = nil
	}
	fb.bounds = geom.CellRect{}
}

func (fb *Canvas) resetMetadata() {
	fb.borders.reset(fb.bounds)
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

// Set composites one glyph at absolute coordinates.
func (fb *Canvas) Set(x, y int, c Cell) {
	fb.set(geom.CellPoint{X: x, Y: y}, c, 1)
}

func (fb *Canvas) set(pt geom.CellPoint, c Cell, group uint16) {
	if !fb.bounds.Contains(pt) {
		return
	}
	if rgba, ok := c.Bg.(color.RGBA); !ok || rgba.A != 255 {
		c.Bg = fb.blendColors(fb.target.CellAt(pt.X, pt.Y).Bg, c.Bg)
	}
	if isTranslucent(c.Fg) {
		c.Fg = fb.blendColors(c.Bg, c.Fg)
	}
	fb.target.Set(pt.X, pt.Y, c.Cell)
	if c.BorderStyle != BorderNone || len(fb.borders.entries) != 0 {
		fb.borders.record(pt, c, group)
	}
}

// CellAt returns a backend cell with its painter-owned border style.
func (fb *Canvas) CellAt(x, y int) Cell {
	pt := geom.CellPoint{X: x, Y: y}
	if !fb.bounds.Contains(pt) {
		return Cell{}
	}
	c := Cell{Cell: fb.target.CellAt(x, y)}
	if b := fb.borders.at(pt); b != nil {
		c.BorderStyle = b.BorderStyle
	}
	return c
}

// Bounds returns the absolute drawable area.
func (fb *Canvas) Bounds() geom.CellRect { return fb.bounds }

// Clip borrows the next stack slot until its parent clips again or the frame ends.
func (fb *Canvas) Clip(r geom.CellRect) *Canvas {
	if fb.depth == len(fb.clips) {
		fb.clips = append(fb.clips, Canvas{depth: fb.depth + 1, canvasState: fb.canvasState})
	}
	child := &fb.clips[fb.depth]
	child.bounds = fb.bounds.Intersect(r)
	return child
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

type uniformBlend struct {
	parent color.RGBA
	child  color.RGBA
	result color.Color
}

func (fb *Canvas) blendColors(parent, child color.Color) color.Color {
	if dst, ok := parent.(color.RGBA); ok && dst.A == 255 {
		var src color.RGBA
		index := (dst.R + dst.G + dst.B) & 7
		switch c := child.(type) {
		case color.RGBA:
			src = c
		case color.NRGBA:
			src = color.RGBA(c)
			index += 8
		default:
			return fb.resolveBlend(parent, child)
		}
		if src.A == 0 {
			return parent
		}
		if src.A == 255 {
			return child
		}
		entry := &fb.uniform[index]
		if entry.parent != dst || entry.child != src {
			*entry = uniformBlend{dst, src, fb.resolveBlend(parent, child)}
		}
		return entry.result
	}
	return fb.resolveBlend(parent, child)
}

func (fb *Canvas) resolveBlend(parent, child color.Color) color.Color {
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

	pNRGBA := fb.backdrop(parent)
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

func (fb *Canvas) blendModeNRGBA(dst, src color.NRGBA, mode blend.Mode) color.Color {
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

func (fb *Canvas) boxNRGBA(c color.NRGBA) color.Color {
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
