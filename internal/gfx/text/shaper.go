package text

import (
	"bytes"
	"math"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"github.com/go-text/typesetting/di"
	"github.com/go-text/typesetting/font"
	"github.com/go-text/typesetting/shaping"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx"
	"github.com/masterkeysrd/kite/internal/layout"
	"github.com/masterkeysrd/kite/internal/render"
	"golang.org/x/image/math/fixed"
	"golang.org/x/text/unicode/bidi"
)

type PositionedGlyph struct {
	FontID  FontID
	GlyphID uint16
	X       float32
	Y       float32
	Advance float32
}

type ShapedLine struct {
	Glyphs []PositionedGlyph
	// AscentPx is the baseline offset from the top of the line box,
	// including half-leading when the line height exceeds the font height.
	AscentPx float32
	// FontAscentPx is the font's own ascent, excluding half-leading.
	FontAscentPx float32
	DescentPx    float32
	LineHeightPx float32
}

type shapeKey struct {
	text       string
	id         FontID
	size       fixed.Int26_6
	lineHeight layout.Unit
}

type cachedShape struct {
	run  layout.ShapedRun
	line *ShapedLine
}

type Shaper struct {
	mu        sync.Mutex
	registry  *FontRegistry
	hb        map[FontID]*shaping.HarfbuzzShaper
	segmenter shaping.Segmenter
	faceSizes map[FontID]float32
	faces     map[FontID]*font.Face
	cache     map[shapeKey]cachedShape
	keys      [256]shapeKey
	next      int
}

var _ layout.TextShaper = (*Shaper)(nil)
var _ layout.FragmentTextShaper = (*Shaper)(nil)

func NewShaper(reg *FontRegistry) *Shaper {
	if reg == nil {
		reg = NewFontRegistry()
	}
	return &Shaper{
		registry:  reg,
		hb:        make(map[FontID]*shaping.HarfbuzzShaper),
		faceSizes: make(map[FontID]float32),
		faces:     make(map[FontID]*font.Face),
		cache:     make(map[shapeKey]cachedShape),
	}
}

func (s *Shaper) ShapeRun(text string, node layout.Node) layout.ShapedRun {
	return s.shape(text, typography(node)).run
}

func (s *Shaper) ShapeFragment(clusters []layout.ShapedCluster, node layout.Node) any {
	var text strings.Builder
	for _, cluster := range clusters {
		b := cluster.Bytes
		if cluster.Advance == 0 && len(b) == 1 && (b[0] == ' ' || b[0] == '\t' || b[0] == '\v') {
			continue
		}
		text.Write(bytes.Trim(b, "\r\n"))
	}
	return s.shape(text.String(), typography(node)).line
}

func typography(node layout.Node) *style.Computed {
	if text, ok := node.(*render.Text); ok && text.Parent() != nil {
		if c, ok := text.Parent().Computed().(*style.Computed); ok && c != nil {
			return c
		}
	}
	if node != nil {
		if ro, ok := node.(interface{ Computed() any }); ok {
			if c, ok := ro.Computed().(*style.Computed); ok && c != nil {
				return c
			}
		}
		if n := node.LogicalNode(); n != nil {
			if c, ok := style.ComputedFor(n); ok {
				return &c
			}
			if c, ok := style.ComputedFor(n.Parent()); ok {
				return &c
			}
		}
	}
	return nil
}

func (s *Shaper) ShapeGlyphs(text string, c *style.Computed) ShapedLine {
	return *s.shape(text, c).line
}

func (s *Shaper) shape(text string, c *style.Computed) cachedShape {
	if c == nil {
		defaults := style.DefaultStyle()
		c = &defaults
	}
	size := c.FontSize
	if !(size > 0) {
		size = 14
	}
	record := s.registry.resolve(
		c.FontFamily,
		c.FontWeight,
		c.FontStyle == style.FontStyleItalic,
	)
	key := shapeKey{
		text,
		record.id,
		fixed.Int26_6(gfx.PxToUnit(size)),
		gfx.PxToUnit(c.LineHeight),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if result, ok := s.cache[key]; ok {
		return result
	}
	face := s.faces[record.id]
	if face == nil || s.faceSizes[record.id] != size {
		face = record.newFace(size)
		s.faceSizes[record.id] = size
		s.hb[record.id] = new(shaping.HarfbuzzShaper)
		s.faces[record.id] = face
	}
	result := s.shapeText(key, face)
	delete(s.cache, s.keys[s.next])
	s.keys[s.next] = key
	s.next = (s.next + 1) % len(s.keys)
	s.cache[key] = result
	return result
}

type singleFace struct {
	face *font.Face
}

var _ shaping.Fontmap = singleFace{}

func (f singleFace) ResolveFace(rune) *font.Face {
	return f.face
}

func (s *Shaper) shapeText(key shapeKey, face *font.Face) cachedShape {
	var result cachedShape
	extents, _ := face.FontHExtents()
	scale := float64(key.size) / float64(face.Upem())
	metric := func(v float32) layout.Unit {
		return layout.Unit(math.Round(float64(v) * scale))
	}
	run := &result.run
	run.Ascent, run.Descent = metric(extents.Ascender), -metric(extents.Descender)
	run.LineHeight = key.lineHeight
	if run.LineHeight <= 0 {
		run.LineHeight = run.Ascent + run.Descent + metric(extents.LineGap)
	}
	height := max(run.Ascent+run.Descent, run.LineHeight)
	baseline := run.Ascent + (height-run.Ascent-run.Descent)/2
	result.line = &ShapedLine{
		AscentPx:     gfx.UnitToPx(baseline),
		FontAscentPx: gfx.UnitToPx(run.Ascent),
		DescentPx:    gfx.UnitToPx(run.Descent),
		LineHeightPx: gfx.UnitToPx(run.LineHeight),
	}
	start := 0
	var y float32
	for i := 0; i < len(key.text); {
		r, n := utf8.DecodeRuneInString(key.text[i:])
		if !mandatory(r) {
			i += n
			continue
		}
		s.shapeParagraph(key.text[start:i], key, face, y, &result)
		if r == '\r' && i+n < len(key.text) && key.text[i+n] == '\n' {
			n++
		}
		run.Clusters = append(run.Clusters, layout.ShapedCluster{
			Bytes:      []byte(key.text[i : i+n]),
			BreakClass: layout.BreakMandatory,
		})
		i += n
		start = i
		y += result.line.LineHeightPx
	}
	s.shapeParagraph(key.text[start:], key, face, y, &result)
	if start == 0 {
		run.TextShape = result.line
	}
	return result
}

func mandatory(r rune) bool {
	switch r {
	case '\n', '\r', '\f', '\u0085', '\u2028', '\u2029':
		return true
	}
	return false
}

func applyFractionalSize(out *shaping.Output, requested fixed.Int26_6) {
	rounded := fixed.I(requested.Ceil())
	if requested == rounded {
		return
	}
	scale := float64(requested) / float64(rounded)
	resize := func(v fixed.Int26_6) fixed.Int26_6 {
		return fixed.Int26_6(math.Round(float64(v) * scale))
	}
	for i := range out.Glyphs {
		g := &out.Glyphs[i]
		g.Advance = resize(g.Advance)
		g.XOffset = resize(g.XOffset)
		g.YOffset = resize(g.YOffset)
	}
	out.RecomputeAdvance()
}

func paragraphDirection(text []rune) di.Direction {
	for _, r := range text {
		p, _ := bidi.LookupRune(r)
		switch p.Class() {
		case bidi.L:
			return di.DirectionLTR
		case bidi.R, bidi.AL:
			return di.DirectionRTL
		}
	}
	return di.DirectionLTR
}

func (s *Shaper) shapeParagraph(
	text string,
	key shapeKey,
	face *font.Face,
	y float32,
	result *cachedShape,
) {
	if text == "" {
		return
	}
	runes := []rune(text)
	offsets := make([]int, 0, len(runes)+1)
	for i := range text {
		offsets = append(offsets, i)
	}
	offsets = append(offsets, len(text))
	direction := paragraphDirection(runes)
	input := shaping.Input{
		Text:      runes,
		RunEnd:    len(runes),
		Size:      key.size,
		Direction: direction,
		Face:      face,
	}
	var outputs []shaping.Output
	advances := make([]layout.Unit, len(runes))
	starts := make([]bool, len(runes))
	starts[0] = true
	for _, part := range s.segmenter.Split(input, singleFace{face}) {
		out := s.hb[key.id].Shape(part)
		applyFractionalSize(&out, key.size)
		outputs = append(outputs, out)
		for _, g := range out.Glyphs {
			index := g.TextIndex()
			starts[index] = true
			advances[index] += layout.Unit(g.Advance)
		}
	}
	for i := 0; i < len(runes); {
		end := i + 1
		for end < len(runes) && !starts[end] {
			end++
		}
		class := layout.BreakNone
		switch {
		case unicode.In(
			runes[i], unicode.Han, unicode.Hangul, unicode.Katakana, unicode.Hiragana,
		) || runes[i] >= 0x1f300 && runes[i] <= 0x1faff:
			class = layout.BreakAnywhere
		case runes[i] == '\u00ad' ||
			i > 0 && unicode.IsSpace(runes[i-1]) && !unicode.IsSpace(runes[i]):
			class = layout.BreakSoft
		}
		result.run.Clusters = append(result.run.Clusters, layout.ShapedCluster{
			Bytes:      []byte(text[offsets[i]:offsets[end]]),
			Advance:    advances[i],
			BreakClass: class,
		})
		i = end
	}
	var wrapper shaping.LineWrapper
	lines, _ := wrapper.WrapParagraphF(
		shaping.WrapConfig{
			Direction:                     direction,
			DisableTrailingWhitespaceTrim: true,
		},
		math.MaxInt32,
		runes,
		shaping.NewSliceIterator(outputs),
	)
	var x fixed.Int26_6
	for _, line := range lines {
		slices.SortFunc(line, func(a, b shaping.Output) int {
			return int(a.VisualIndex - b.VisualIndex)
		})
		for _, out := range line {
			for _, g := range out.Glyphs {
				if g.GlyphID <= math.MaxUint16 {
					result.line.Glyphs = append(
						result.line.Glyphs,
						PositionedGlyph{
							FontID:  key.id,
							GlyphID: uint16(g.GlyphID),
							X:       float32(x+g.XOffset) / 64,
							Y:       y - float32(g.YOffset)/64,
							Advance: float32(g.Advance) / 64,
						},
					)
				}
				x += g.Advance
			}
		}
	}
}
