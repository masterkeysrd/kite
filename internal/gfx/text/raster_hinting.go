package text

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"slices"
	"sync"

	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
	"github.com/golang/freetype/truetype"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

type hintedFont struct {
	font       *truetype.Font
	instructed []bool
	buffers    sync.Pool
}

// hintSource returns a lazy loader of the hinting data for origin. Path-backed
// fonts are reopened on demand so no file handle or file copy is kept around.
func hintSource(loader *ot.Loader, origin fontOrigin) func() *hintedFont {
	// Variable fonts have no static glyf hints. Fonts carrying legacy device-metric
	// tables (VDMX/LTSH/hdmx — e.g. Windows Segoe UI/Consolas and macOS Menlo)
	// rely on ClearType or hand-tuned bytecode instructions that golang/freetype/truetype's
	// Windows 98 (v35) VM mis-executes, corrupting glyphs and stem weights.
	if loader.HasTable(ot.MustNewTag("fvar")) ||
		(!loader.HasTable(tagGlyf) && !loader.HasTable(tagOf(hiddenGlyfTag))) ||
		loader.HasTable(ot.MustNewTag("VDMX")) ||
		loader.HasTable(ot.MustNewTag("LTSH")) ||
		loader.HasTable(ot.MustNewTag("hdmx")) {
		return nil
	}
	return sync.OnceValue(func() *hintedFont {
		if origin.path == "" {
			return loadHints(loader, origin.data)
		}
		data, err := os.ReadFile(origin.path)
		if err != nil {
			return nil
		}
		loaders, err := ot.NewLoaders(bytes.NewReader(data))
		if err != nil || origin.faceIndex >= len(loaders) {
			return nil
		}
		return loadHints(loaders[origin.faceIndex], data)
	})
}

func loadHints(loader *ot.Loader, data []byte) (result *hintedFont) {
	defer func() {
		if recover() != nil {
			result = nil
		}
	}()
	instructed := instructedGlyphs(loader)
	if !slices.Contains(instructed, true) {
		return nil
	}
	if len(data) < 4 || binary.BigEndian.Uint32(data) != uint32(ot.TrueType) {
		data = standaloneHintFace(loader)
	}
	parsed, err := truetype.Parse(data)
	if err != nil {
		return nil
	}
	return &hintedFont{
		font:       parsed,
		instructed: instructed,
		buffers:    sync.Pool{New: func() any { return new(truetype.GlyphBuf) }},
	}
}

func standaloneHintFace(loader *ot.Loader) []byte {
	var face []ot.Table
	for _, name := range []string{
		"OS/2", "cmap", "cvt ", "fpgm", "glyf", "hdmx", "head", "hhea", "hmtx", "loca", "maxp", "prep", "vmtx",
	} {
		tag := ot.MustNewTag(name)
		if !loader.HasTable(tag) {
			continue
		}
		content, err := loader.RawTable(tag)
		if err != nil {
			return nil
		}
		face = append(face, ot.Table{Tag: tag, Content: content})
	}
	return ot.WriteTTF(face)
}

func instructedGlyphs(loader *ot.Loader) []bool {
	headData, hErr := loader.RawTable(ot.MustNewTag("head"))
	maxpData, mErr := loader.RawTable(ot.MustNewTag("maxp"))
	locaData, lErr := loader.RawTable(ot.MustNewTag("loca"))
	glyfData, gErr := loader.RawTable(ot.MustNewTag("glyf"))
	if hErr != nil || mErr != nil || lErr != nil || gErr != nil {
		return nil
	}
	head, _, hErr := tables.ParseHead(headData)
	maxp, _, mErr := tables.ParseMaxp(maxpData)
	if hErr != nil || mErr != nil {
		return nil
	}
	loca, err := tables.ParseLoca(locaData, int(maxp.NumGlyphs), head.IndexToLocFormat == 1)
	if err != nil || len(loca) == 0 || !slices.IsSorted(loca) || loca[len(loca)-1] > uint32(len(glyfData)) {
		return nil
	}
	glyphs, err := tables.ParseGlyf(glyfData, loca)
	if err != nil {
		return nil
	}
	instructed := make([]bool, len(glyphs))
	for i, glyph := range glyphs {
		switch g := glyph.Data.(type) {
		case tables.SimpleGlyph:
			instructed[i] = len(g.Instructions) != 0
		case tables.CompositeGlyph:
			instructed[i] = len(g.Instructions) != 0
		}
	}
	return instructed
}

func loadHintedGlyph(glyph *truetype.GlyphBuf, face *truetype.Font, scale fixed.Int26_6, id uint16) (ok bool) {
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	return glyph.Load(face, scale, truetype.Index(id), font.HintingFull) == nil
}

func (f *hintedFont) rasterize(glyphID uint16, ppem, subpixelX float32) (GlyphBitmap, bool) {
	if int(glyphID) >= len(f.instructed) || !f.instructed[glyphID] {
		return GlyphBitmap{}, false
	}
	// Above 20 ppem, direct outline rasterization already has enough physical
	// pixels for crisp edges without v35 grid-fitting distortion.
	const maxHintedPPEM = 20
	if ppem > maxHintedPPEM {
		return GlyphBitmap{}, false
	}
	const maxHintedScale = math.MaxInt16 * 2
	scale := math.Round(float64(ppem) * 64)
	if scale < 1 || scale > maxHintedScale {
		return GlyphBitmap{}, false
	}
	glyph := f.buffers.Get().(*truetype.GlyphBuf)
	if !loadHintedGlyph(glyph, f.font, fixed.Int26_6(scale), glyphID) {
		return GlyphBitmap{}, false
	}
	defer f.buffers.Put(glyph)
	if len(glyph.Points) == 0 {
		return GlyphBitmap{}, false
	}
	minX, maxX := glyph.Points[0].X, glyph.Points[0].X
	minY, maxY := glyph.Points[0].Y, glyph.Points[0].Y
	for _, p := range glyph.Points[1:] {
		minX, maxX = min(minX, p.X), max(maxX, p.X)
		minY, maxY = min(minY, p.Y), max(maxY, p.Y)
	}
	return rasterGlyphMask(float32(minX)/64, float32(minY)/64, float32(maxX)/64, float32(maxY)/64, subpixelX,
		func(r *vector.Rasterizer, left, top float32) {
			start := 0
			for _, end := range glyph.Ends {
				drawHintedContour(r, glyph.Points[start:end], subpixelX-left, -top)
				start = end
			}
		})
}

func drawHintedContour(r *vector.Rasterizer, points []truetype.Point, dx, dy float32) {
	if len(points) == 0 {
		return
	}
	pixel := func(p truetype.Point) (float32, float32) {
		return float32(p.X)/64 + dx, -float32(p.Y)/64 + dy
	}
	startX, startY := pixel(points[0])
	last := points[len(points)-1]
	if points[0].Flags&1 != 0 {
		points = points[1:]
	} else if last.Flags&1 != 0 {
		startX, startY = pixel(last)
		points = points[:len(points)-1]
	} else {
		x, y := pixel(last)
		startX, startY = (startX+x)/2, (startY+y)/2
	}
	r.MoveTo(startX, startY)
	var cx, cy float32
	var pending bool
	for _, p := range points {
		x, y := pixel(p)
		if p.Flags&1 != 0 {
			if pending {
				r.QuadTo(cx, cy, x, y)
			} else {
				r.LineTo(x, y)
			}
			pending = false
		} else {
			if pending {
				r.QuadTo(cx, cy, (cx+x)/2, (cy+y)/2)
			}
			cx, cy, pending = x, y, true
		}
	}
	if pending {
		r.QuadTo(cx, cy, startX, startY)
	}
	r.ClosePath()
}
