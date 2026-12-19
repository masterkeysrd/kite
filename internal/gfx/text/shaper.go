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
	"github.com/masterkeysrd/kite/core/dom"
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
	version    uint64
}

type cachedShape struct {
	run  layout.ShapedRun
	line *ShapedLine
}

type Shaper struct {
	// LookupStyle reads the pipeline's shared style without forcing layout.
	LookupStyle func(dom.Node) *style.Computed
	mu          sync.Mutex
	registry    *FontRegistry
	hb          map[FontID]*shaping.HarfbuzzShaper
	segmenter   shaping.Segmenter
	wrapper     shaping.LineWrapper
	faceSizes   map[FontID]float32
	faces       map[FontID]*font.Face
	faceIDs     map[*font.Face]FontID
	fontmap     fallbackFontmap
	cache       map[shapeKey]cachedShape
	keys        [256]shapeKey
	next        int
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
		faceIDs:   make(map[*font.Face]FontID),
		cache:     make(map[shapeKey]cachedShape),
	}
}

func (s *Shaper) ShapeRun(text string, node layout.Node) layout.ShapedRun {
	return s.shape(text, s.typography(node)).run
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

	return s.shape(text.String(), s.typography(node)).line
}

func (s *Shaper) typography(node layout.Node) *style.Computed {
	if node == nil {
		return nil
	}
	if text, ok := node.(*render.Text); ok && text.Parent() != nil {
		if c, ok := text.Parent().Computed().(*style.Computed); ok && c != nil {
			return c
		}
	}
	if ro, ok := node.(render.Object); ok {
		if c, ok := ro.Computed().(*style.Computed); ok && c != nil {
			return c
		}
	}

	n := node.LogicalNode()
	if n == nil || s.LookupStyle == nil {
		return nil
	}
	if c := s.LookupStyle(n); c != nil {
		return c
	}

	return s.LookupStyle(n.Parent())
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
		RegistryVersion(s.registry),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if result, ok := s.cache[key]; ok {
		return result
	}
	face := s.faceForRecord(record, size)
	result := s.shapeText(key, record, face, size)
	delete(s.cache, s.keys[s.next])
	s.keys[s.next] = key
	s.next = (s.next + 1) % len(s.keys)
	s.cache[key] = result
	return result
}

func (s *Shaper) faceForRecord(record *fontRecord, size float32) *font.Face {
	face := s.faces[record.id]
	if face == nil || s.faceSizes[record.id] != size {
		if face != nil {
			delete(s.faceIDs, face)
		}
		face = record.newFace(size)
		s.faceSizes[record.id] = size
		s.hb[record.id] = new(shaping.HarfbuzzShaper)
		s.faces[record.id] = face
		s.faceIDs[face] = record.id
	}
	return face
}

func (s *Shaper) faceID(face *font.Face, fallback FontID) FontID {
	if id := s.faceIDs[face]; id != 0 {
		return id
	}
	return fallback
}

type fallbackFontmap struct {
	shaper      *Shaper
	primary     *fontRecord
	primaryFace *font.Face
	size        float32
}

var _ shaping.Fontmap = (*fallbackFontmap)(nil)

func (m *fallbackFontmap) ResolveFace(r rune) *font.Face {
	preferColor := r >= 0x2000 && !m.primary.isColor && prefersColorEmoji(r)
	if !preferColor {
		if _, ok := m.primaryFace.NominalGlyph(r); ok {
			return m.primaryFace
		}
	}
	if rec := m.shaper.registry.resolveFallback(r, m.primary, preferColor); rec != nil && rec != m.primary {
		return m.shaper.faceForRecord(rec, m.size)
	}
	return m.primaryFace
}

func prefersColorEmoji(r rune) bool {
	if r >= 0x1F300 && r <= 0x1FAFF {
		return true
	}
	if r >= 0x1F000 && r <= 0x1F2FF {
		switch {
		case r == 0x1F004 || r == 0x1F0CF || r == 0x1F18E:
			return true
		case r >= 0x1F191 && r <= 0x1F19A:
			return true
		case r >= 0x1F1E6 && r <= 0x1F1FF:
			return true
		case r == 0x1F201 || r == 0x1F21A || r == 0x1F22F:
			return true
		case r >= 0x1F232 && r <= 0x1F236:
			return true
		case r >= 0x1F238 && r <= 0x1F23A:
			return true
		case r == 0x1F250 || r == 0x1F251:
			return true
		}
		return false
	}
	switch {
	case r == 0x231A || r == 0x231B || r == 0x23F0 || r == 0x23F3:
		return true
	case r >= 0x23E9 && r <= 0x23EC:
		return true
	case r == 0x25FD || r == 0x25FE:
		return true
	case r == 0x2614 || r == 0x2615 || (r >= 0x2648 && r <= 0x2653):
		return true
	case r == 0x267F || r == 0x2693 || r == 0x26A1 || r == 0x26AA || r == 0x26AB:
		return true
	case r == 0x26BD || r == 0x26BE || r == 0x26C4 || r == 0x26C5 || r == 0x26CE:
		return true
	case r == 0x26D4 || r == 0x26EA || r == 0x26F2 || r == 0x26F3 || r == 0x26F5 || r == 0x26FA || r == 0x26FD:
		return true
	case r == 0x2705 || r == 0x270A || r == 0x270B || r == 0x2728 || r == 0x274C || r == 0x274E:
		return true
	case (r >= 0x2753 && r <= 0x2755) || r == 0x2757 || (r >= 0x2795 && r <= 0x2797):
		return true
	case r == 0x27B0 || r == 0x27BF || r == 0x2B1B || r == 0x2B1C || r == 0x2B50 || r == 0x2B55:
		return true
	}
	return false
}

func (s *Shaper) shapeText(key shapeKey, record *fontRecord, face *font.Face, size float32) cachedShape {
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
		s.shapeParagraph(key.text[start:i], key, record, face, size, y, &result)
		if r == '\r' && i+n < len(key.text) && key.text[i+n] == '\n' {
			n++
		}
		run.Clusters = append(run.Clusters, layout.ShapedCluster{
			Bytes:      slices.Clip([]byte(key.text[i : i+n])),
			BreakClass: layout.BreakMandatory,
		})
		i += n
		start = i
		y += result.line.LineHeightPx
	}
	s.shapeParagraph(key.text[start:], key, record, face, size, y, &result)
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
	record *fontRecord,
	face *font.Face,
	size float32,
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
	clusterCount, glyphCount := 1, 0
	s.fontmap = fallbackFontmap{
		shaper:      s,
		primary:     record,
		primaryFace: face,
		size:        size,
	}
	for _, part := range splitFallbackSpaces(s.segmenter.Split(input, &s.fontmap), face) {
		partID := s.faceID(part.Face, key.id)
		hb := s.hb[partID]
		if hb == nil {
			hb = new(shaping.HarfbuzzShaper)
			s.hb[partID] = hb
		}
		out := hb.Shape(part)
		applyFractionalSize(&out, key.size)
		outputs = append(outputs, out)
		glyphCount += len(out.Glyphs)
		for _, g := range out.Glyphs {
			index := g.TextIndex()
			if !starts[index] {
				starts[index] = true
				clusterCount++
			}
			advances[index] += layout.Unit(g.Advance)
		}
	}
	result.run.Clusters = slices.Grow(result.run.Clusters, clusterCount)
	result.line.Glyphs = slices.Grow(result.line.Glyphs, glyphCount)
	paragraph := []byte(text)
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
			Bytes:      paragraph[offsets[i]:offsets[end]:offsets[end]],
			Advance:    advances[i],
			BreakClass: class,
		})
		i = end
	}
	lines, _ := s.wrapper.WrapParagraphF(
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
			outID := s.faceID(out.Face, key.id)
			for _, g := range out.Glyphs {
				if g.GlyphID <= math.MaxUint16 {
					result.line.Glyphs = append(
						result.line.Glyphs,
						PositionedGlyph{
							FontID:  outID,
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

func splitFallbackSpaces(parts []shaping.Input, primaryFace *font.Face) []shaping.Input {
	if len(parts) == 0 || primaryFace == nil {
		return parts
	}
	hasFallbackSpace := false
	for i := range parts {
		p := &parts[i]
		if p.Face != primaryFace && slices.Contains(p.Text[p.RunStart:p.RunEnd], ' ') {
			hasFallbackSpace = true
			break
		}
	}
	if !hasFallbackSpace {
		return parts
	}
	if _, ok := primaryFace.NominalGlyph(' '); !ok {
		return parts
	}
	out := make([]shaping.Input, 0, len(parts)+2)
	for _, part := range parts {
		if part.Face == primaryFace || part.RunStart >= part.RunEnd {
			out = append(out, part)
			continue
		}
		runes := part.Text
		pos := part.RunStart
		for pos < part.RunEnd {
			isSpace := runes[pos] == ' '
			end := pos + 1
			for end < part.RunEnd && (runes[end] == ' ') == isSpace {
				end++
			}
			sub := part
			sub.RunStart = pos
			sub.RunEnd = end
			if isSpace {
				sub.Face = primaryFace
			}
			out = append(out, sub)
			pos = end
		}
	}
	return out
}
