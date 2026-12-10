package text

import (
	"errors"
	"os"
	"slices"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
	"github.com/masterkeysrd/kite/gfx/style"
)

// fallbackFace is one face of a fallback font file that has been inspected
// but not loaded: only its cmap was parsed. A file with many faces (a CJK
// collection) therefore costs one face when a rune needs it, not all of
// them.
type fallbackFace struct {
	path  string
	index int
	cmap  font.Cmap
	// color is a table-presence guess; the loaded record's isColor decides.
	color bool
	// rank orders the faces of one file like [orderFallbackSources].
	rank int
}

func (f *fallbackFace) has(ch rune) bool {
	_, ok := f.cmap.Lookup(ch)
	return ok
}

var (
	tagCmap = ot.MustNewTag("cmap")
	tagOS2  = ot.MustNewTag("OS/2")
	tagCOLR = ot.MustNewTag("COLR")
	tagCPAL = ot.MustNewTag("CPAL")
	tagSbix = ot.MustNewTag("sbix")
	tagCBDT = ot.MustNewTag("CBDT")
	tagEBDT = ot.MustNewTag("EBDT")
	tagSVG  = ot.MustNewTag("SVG ")
)

// hasGlyphTables reports whether loader describes a face with something to
// draw: outlines (possibly hidden by a [tableFilter]), bitmaps, SVG or color
// layers.
func hasGlyphTables(loader *ot.Loader) bool {
	if hasHiddenOutlines(loader) {
		return true
	}
	return slices.ContainsFunc([]ot.Tag{
		tagGlyf, tagCFF, tagCFF2, tagSbix, tagCBDT, tagEBDT, tagSVG, tagCOLR,
	}, loader.HasTable)
}

// fallbackRank scores a face for [orderFallbackSources]: the distance of its
// weight from Regular, with italics last.
func fallbackRank(weight int, italic bool) int {
	if weight == 0 {
		weight = int(style.FontWeightNormal)
	}
	rank := weightDistance(int(style.FontWeightNormal), weight)
	if italic {
		rank += 1 << 16
	}
	return rank
}

// scanFallbackFile parses only the cmap (and the OS/2 weight) of every face
// of the font file at path. Faces without anything to draw are skipped.
func scanFallbackFile(path string) ([]*fallbackFace, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	loaders, err := ot.NewLoaders(newTableFilter(file, info.Size()))
	if err != nil {
		return nil, err
	}
	var faces []*fallbackFace
	for i, loader := range loaders {
		if !hasGlyphTables(loader) {
			continue
		}
		face, ok := scanFallbackFace(loader)
		if !ok {
			continue
		}
		face.path, face.index = path, i
		faces = append(faces, face)
	}
	if len(faces) == 0 {
		return nil, errors.New("font has no rasterizable glyphs")
	}
	slices.SortStableFunc(faces, func(a, b *fallbackFace) int { return a.rank - b.rank })
	return faces, nil
}

func scanFallbackFace(loader *ot.Loader) (*fallbackFace, bool) {
	raw, err := loader.RawTable(tagCmap)
	if err != nil {
		return nil, false
	}
	table, _, err := tables.ParseCmap(raw)
	if err != nil {
		return nil, false
	}
	var (
		os2    tables.Os2
		weight int
		italic bool
	)
	if raw, err := loader.RawTable(tagOS2); err == nil {
		os2, _, _ = tables.ParseOs2(raw)
		weight = int(os2.USWeightClass)
		italic = os2.FsSelection&1 != 0
	}
	cmap, _, err := font.ProcessCmap(table, os2.FontPage())
	if err != nil {
		return nil, false
	}
	return &fallbackFace{
		cmap: cmap,
		color: loader.HasTable(tagCOLR) && loader.HasTable(tagCPAL) ||
			loader.HasTable(tagSbix) || loader.HasTable(tagCBDT),
		rank: fallbackRank(weight, italic),
	}, true
}

// load parses the whole face, through a [tableFilter] like any other
// path-backed font.
func (f *fallbackFace) load() (fontSource, error) {
	file, err := os.Open(f.path)
	if err != nil {
		return fontSource{}, err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return fontSource{}, err
	}
	filter := newTableFilter(file, info.Size())
	loaders, err := ot.NewLoaders(filter)
	if err != nil {
		return fontSource{}, err
	}
	if f.index < 0 || f.index >= len(loaders) {
		return fontSource{}, errors.New("text: font face index out of range")
	}
	origin := fontOrigin{path: f.path, faceIndex: f.index}
	return readFontSource(loaders[f.index], origin, filter.hidden[f.index])
}
