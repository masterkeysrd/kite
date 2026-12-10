package text

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"os"
	"sync"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
)

// hiddenGvarTag replaces the gvar tag in a filtered table directory. No
// OpenType table uses it, so go-text never finds the glyph variations.
var hiddenGvarTag = [4]byte{'g', 'v', 'r', '_'}

const maxFilteredFaces = 2048

// hiddenGlyfTag, hiddenLocaTag, hiddenCFFTag and hiddenCFF2Tag replace the
// outline table tags of a filtered table directory. No OpenType table uses
// them, so go-text never loads glyph outlines.
var (
	hiddenGlyfTag = [4]byte{'g', 'l', 'y', '_'}
	hiddenLocaTag = [4]byte{'l', 'o', 'c', '_'}
	hiddenCFFTag  = [4]byte{'C', 'F', 'F', '_'}
	hiddenCFF2Tag = [4]byte{'C', 'F', '2', '_'}
)

// tagPatch renames the tag stored at pos in a table directory.
type tagPatch struct {
	pos int64
	tag [4]byte
}

// tableFilter is a font resource that serves the bytes of an underlying
// sfnt or TTC file unchanged, except for table tags that are renamed in the
// table directory of some faces:
//
//   - gvar, in every variable face that also has an HVAR table;
//   - glyf, loca, CFF and CFF2, in every face that has GPOS lookups and is
//     either static or has HVAR.
//
// go-text eagerly unpacks every glyph's variation deltas from gvar, which
// costs several times the size of the table in heap, and keeps a copy of the
// whole CFF table (152 MB for the faces of one CJK collection). Shaping
// needs neither: advances come from hmtx and HVAR, and glyph extents are
// read only by harfbuzz's fallback mark positioning, which is off whenever
// GPOS has lookups. Outline extraction (and extents for it) loads the full
// font lazily (see [fontSource.rasterFont]). Offsets and lengths are
// untouched, and go-text neither sorts the directory nor verifies checksums.
type tableFilter struct {
	src     io.ReaderAt
	size    int64
	pos     int64
	hide    []int64
	outline []tagPatch
	hidden  map[int]bool
}

var _ ot.Resource = (*tableFilter)(nil)

func newTableFilter(src io.ReaderAt, size int64) *tableFilter {
	f := &tableFilter{src: src, size: size, hidden: make(map[int]bool)}
	f.scan()
	return f
}

func readFullAt(src io.ReaderAt, buf []byte, off int64) bool {
	n, err := src.ReadAt(buf, off)
	return n == len(buf) && (err == nil || errors.Is(err, io.EOF))
}

func (f *tableFilter) scan() {
	var head [12]byte
	if !readFullAt(f.src, head[:], 0) {
		return
	}
	offsets := []int64{0}
	switch tag := ot.NewTag(head[0], head[1], head[2], head[3]); tag {
	case ot.TrueType, ot.AppleTrueType, ot.PostScript1, ot.OpenType:
	case ot.MustNewTag("ttcf"):
		count := binary.BigEndian.Uint32(head[8:])
		if count == 0 || count > maxFilteredFaces {
			return
		}
		raw := make([]byte, count*4)
		if !readFullAt(f.src, raw, 12) {
			return
		}
		offsets = offsets[:0]
		for i := range count {
			offsets = append(offsets, int64(binary.BigEndian.Uint32(raw[i*4:])))
		}
	default:
		return
	}
	for i, offset := range offsets {
		gvarPos, outline := f.inspect(offset)
		if gvarPos >= 0 {
			f.hide = append(f.hide, gvarPos)
			f.hidden[i] = true
		}
		if len(outline) > 0 {
			f.outline = append(f.outline, outline...)
			f.hidden[i] = true
		}
	}
}

var (
	tagGvar = ot.MustNewTag("gvar")
	tagHVAR = ot.MustNewTag("HVAR")
	tagFvar = ot.MustNewTag("fvar")
	tagGPOS = ot.MustNewTag("GPOS")
	tagGlyf = ot.MustNewTag("glyf")
	tagLoca = ot.MustNewTag("loca")
	tagCFF  = ot.MustNewTag("CFF ")
	tagCFF2 = ot.MustNewTag("CFF2")
)

// inspect reads the table directory of the face at offset. It returns the
// absolute position of the gvar tag if the face has both gvar and HVAR (-1
// otherwise), and the outline tag patches if shaping the face does not need
// outlines.
func (f *tableFilter) inspect(offset int64) (gvarPos int64, outline []tagPatch) {
	gvarPos = -1
	var head [12]byte
	if !readFullAt(f.src, head[:], offset) {
		return gvarPos, nil
	}
	count := int(binary.BigEndian.Uint16(head[4:]))
	dir := make([]byte, count*16)
	if !readFullAt(f.src, dir, offset+12) {
		return gvarPos, nil
	}
	var (
		hasHVAR, hasFvar bool
		gposOffset       = int64(-1)
		patches          []tagPatch
		gvarAt           = int64(-1)
	)
	for i := range count {
		entry := dir[i*16:]
		pos := offset + 12 + int64(i)*16
		switch ot.NewTag(entry[0], entry[1], entry[2], entry[3]) {
		case tagGvar:
			if gvarAt < 0 {
				gvarAt = pos
			}
		case tagHVAR:
			hasHVAR = true
		case tagFvar:
			hasFvar = true
		case tagGPOS:
			gposOffset = int64(binary.BigEndian.Uint32(entry[8:]))
		case tagGlyf:
			patches = append(patches, tagPatch{pos, hiddenGlyfTag})
		case tagLoca:
			patches = append(patches, tagPatch{pos, hiddenLocaTag})
		case tagCFF:
			patches = append(patches, tagPatch{pos, hiddenCFFTag})
		case tagCFF2:
			patches = append(patches, tagPatch{pos, hiddenCFF2Tag})
		}
	}
	if gvarAt >= 0 && hasHVAR {
		gvarPos = gvarAt
	}
	if len(patches) > 0 && (!hasFvar || hasHVAR) && f.hasGPOSLookups(gposOffset) {
		outline = patches
	}
	return gvarPos, outline
}

// hasGPOSLookups reports whether the GPOS table at offset has lookups, the
// condition under which harfbuzz does not position marks from glyph extents.
func (f *tableFilter) hasGPOSLookups(offset int64) bool {
	if offset < 0 {
		return false
	}
	var head [10]byte
	if !readFullAt(f.src, head[:], offset) {
		return false
	}
	lookups := int64(binary.BigEndian.Uint16(head[8:]))
	if lookups == 0 {
		return false
	}
	var count [2]byte
	return readFullAt(f.src, count[:], offset+lookups) && binary.BigEndian.Uint16(count[:]) > 0
}

// patch overwrites the bytes of p, read at off, that fall on the tag at pos.
func patch(p []byte, off, pos int64, tag [4]byte) {
	end := off + int64(len(p))
	if pos+4 <= off || pos >= end {
		return
	}
	for k, b := range tag {
		if idx := pos + int64(k) - off; idx >= 0 && idx < int64(len(p)) {
			p[idx] = b
		}
	}
}

// ReadAt implements [io.ReaderAt].
func (f *tableFilter) ReadAt(p []byte, off int64) (int, error) {
	n, err := f.src.ReadAt(p, off)
	read := p[:n]
	for _, pos := range f.hide {
		patch(read, off, pos, hiddenGvarTag)
	}
	for _, entry := range f.outline {
		patch(read, off, entry.pos, entry.tag)
	}
	return n, err
}

// hasHiddenOutlines reports whether loader describes a face whose outline
// tables were hidden by a [tableFilter].
func hasHiddenOutlines(loader *ot.Loader) bool {
	for _, tag := range [][4]byte{hiddenGlyfTag, hiddenCFFTag, hiddenCFF2Tag} {
		if loader.HasTable(tagOf(tag)) {
			return true
		}
	}
	return false
}

func tagOf(tag [4]byte) ot.Tag {
	return ot.NewTag(tag[0], tag[1], tag[2], tag[3])
}

// Read implements [io.Reader].
func (f *tableFilter) Read(p []byte) (int, error) {
	n, err := f.ReadAt(p, f.pos)
	f.pos += int64(n)
	if n > 0 && errors.Is(err, io.EOF) {
		err = nil
	}
	return n, err
}

// Seek implements [io.Seeker].
func (f *tableFilter) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += f.pos
	case io.SeekEnd:
		offset += f.size
	default:
		return 0, errors.New("text: invalid seek whence")
	}
	if offset < 0 {
		return 0, errors.New("text: negative seek position")
	}
	f.pos = offset
	return offset, nil
}

// openLoader opens the loader of the face described by origin on an
// unfiltered resource. The returned function releases the resource and must
// be called after the loader is no longer used.
func openLoader(origin fontOrigin) (*ot.Loader, func(), error) {
	var (
		res     ot.Resource
		release = func() {}
	)
	if origin.path == "" {
		res = bytes.NewReader(origin.data)
	} else {
		file, err := os.Open(origin.path)
		if err != nil {
			return nil, nil, err
		}
		res, release = file, func() { _ = file.Close() }
	}
	loaders, err := ot.NewLoaders(res)
	if err != nil {
		release()
		return nil, nil, err
	}
	if origin.faceIndex < 0 || origin.faceIndex >= len(loaders) {
		release()
		return nil, nil, errors.New("text: font face index out of range")
	}
	return loaders[origin.faceIndex], release, nil
}

// loadFullFont parses the face described by origin including gvar. It
// returns nil if the font can no longer be read.
func loadFullFont(origin fontOrigin) *font.Font {
	loader, release, err := openLoader(origin)
	if err != nil {
		return nil
	}
	defer release()
	parsed, err := font.NewFont(loader)
	if err != nil {
		return nil
	}
	return parsed
}

func lazyFullFont(origin fontOrigin) func() *font.Font {
	return sync.OnceValue(func() *font.Font { return loadFullFont(origin) })
}
