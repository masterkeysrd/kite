package gpu

import (
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/blend"
)

type Quad struct {
	Bounds                  geom.Rect
	Background, BorderColor Color
	BorderWidths            BorderWidths
	CornerRadii             CornerRadii
}
type Shadow struct {
	Bounds                   geom.Rect
	Offset                   geom.Point
	BlurRadius, SpreadRadius float32
	CornerRadii              CornerRadii
	Color                    Color
}
type GlyphInstance struct {
	Bounds  geom.Rect
	Region  AtlasRegion
	Color   Color
	IsColor bool
}
type ImageQuad struct {
	Bounds      geom.Rect
	Region      AtlasRegion
	CornerRadii CornerRadii
	Tint        Color
	Opacity     float32
}
type BackdropFilterCmd struct {
	Bounds      geom.Rect
	CornerRadii CornerRadii
	BlurRadius  float32
	Matrix      [20]float32
	HasMatrix   bool
}
type CommandKind uint8

const (
	CmdPushClip CommandKind = iota
	CmdPopClip
	CmdShadow
	CmdQuad
	CmdGlyphs
	CmdImage
	CmdBackdropFilter
	CmdPushBlend
	CmdPopBlend
)

// Command references a contiguous range in the payload slice for its kind.
type Command struct {
	Kind         CommandKind
	Index, Count int
}

// Scene owns its payload slices. Getters return borrowed, read-only views.
type Scene struct {
	viewport        geom.Size
	scaleFactor     float32
	clearColor      Color
	commands        []Command
	quads           []Quad
	shadows         []Shadow
	glyphs          []GlyphInstance
	images          []ImageQuad
	clips           []Clip
	clipStack       []int
	backdropFilters []BackdropFilterCmd
	blends          []blend.Mode
	blendStack      []blend.Mode
}

func NewScene() *Scene { return &Scene{scaleFactor: 1} }

// Reset discards commands and payloads while preserving storage and viewport settings.
func (s *Scene) Reset() {
	s.commands = s.commands[:0]
	s.quads = s.quads[:0]
	s.shadows = s.shadows[:0]
	s.glyphs = s.glyphs[:0]
	s.images = s.images[:0]
	s.clips = s.clips[:0]
	s.clipStack = s.clipStack[:0]
	s.backdropFilters = s.backdropFilters[:0]
	s.blends = s.blends[:0]
	s.blendStack = s.blendStack[:0]
}
func (s *Scene) SetViewport(size geom.Size, scaleFactor float32) {
	if scaleFactor <= 0 {
		scaleFactor = 1
	}
	s.viewport = size
	s.scaleFactor = scaleFactor
}
func (s *Scene) Viewport() geom.Size { return s.viewport }
func (s *Scene) ScaleFactor() float32 {
	if s.scaleFactor <= 0 {
		return 1
	}
	return s.scaleFactor
}
func (s *Scene) SetClearColor(c Color) { s.clearColor = c }
func (s *Scene) ClearColor() Color     { return s.clearColor }
func (s *Scene) record(kind CommandKind, index, count int) {
	s.commands = append(s.commands, Command{kind, index, count})
}
func (s *Scene) CurrentClip() (Clip, bool) {
	if len(s.clipStack) == 0 {
		return Clip{}, false
	}
	return s.clips[s.clipStack[len(s.clipStack)-1]], true
}
func (s *Scene) PushClip(bounds geom.Rect, radii CornerRadii) {
	clip := newClip(bounds, radii)
	if parent, ok := s.CurrentClip(); ok {
		clip = parent.Intersect(bounds, radii)
	}
	index := len(s.clips)
	s.record(CmdPushClip, index, 1)
	s.clipStack = append(s.clipStack, index)
	s.clips = append(s.clips, clip)
}
func (s *Scene) PopClip() {
	if len(s.clipStack) == 0 {
		return
	}
	s.clipStack = s.clipStack[:len(s.clipStack)-1]
	s.record(CmdPopClip, 0, 0)
}
func (s *Scene) DrawShadow(shadow Shadow) {
	s.record(CmdShadow, len(s.shadows), 1)
	s.shadows = append(s.shadows, shadow)
}
func (s *Scene) DrawQuad(q Quad) { s.record(CmdQuad, len(s.quads), 1); s.quads = append(s.quads, q) }
func (s *Scene) DrawGlyphs(glyphs ...GlyphInstance) {
	if len(glyphs) == 0 {
		return
	}
	s.record(CmdGlyphs, len(s.glyphs), len(glyphs))
	s.glyphs = append(s.glyphs, glyphs...)
}
func (s *Scene) DrawImage(img ImageQuad) {
	s.record(CmdImage, len(s.images), 1)
	s.images = append(s.images, img)
}
func (s *Scene) DrawBackdropFilter(f BackdropFilterCmd) {
	s.record(CmdBackdropFilter, len(s.backdropFilters), 1)
	s.backdropFilters = append(s.backdropFilters, f)
}
func (s *Scene) PushBlend(mode blend.Mode) {
	index := len(s.blends)
	s.record(CmdPushBlend, index, 1)
	s.blends = append(s.blends, mode)
	s.blendStack = append(s.blendStack, mode)
}
func (s *Scene) PopBlend() {
	if len(s.blendStack) == 0 {
		return
	}
	s.blendStack = s.blendStack[:len(s.blendStack)-1]
	s.record(CmdPopBlend, 0, 0)
}
func (s *Scene) HasEffects() bool {
	return len(s.backdropFilters) > 0 || len(s.blends) > 0
}
func (s *Scene) Commands() []Command                  { return s.commands }
func (s *Scene) Quads() []Quad                        { return s.quads }
func (s *Scene) Shadows() []Shadow                    { return s.shadows }
func (s *Scene) Glyphs() []GlyphInstance              { return s.glyphs }
func (s *Scene) Images() []ImageQuad                  { return s.images }
func (s *Scene) Clips() []Clip                        { return s.clips }
func (s *Scene) BackdropFilters() []BackdropFilterCmd { return s.backdropFilters }
func (s *Scene) Blends() []blend.Mode                 { return s.blends }
