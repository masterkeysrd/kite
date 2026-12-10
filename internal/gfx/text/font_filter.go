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

// tableFilter is a font resource that serves the bytes of an underlying
// sfnt or TTC file unchanged, except that the gvar tag in the table
// directory of every variable face that also has an HVAR table is renamed.
//
// go-text eagerly unpacks every glyph's variation deltas from gvar, which
// costs several times the size of the table in heap. Shaping does not need
// them when HVAR supplies advance deltas; only outline extraction at
// non-default coordinates does, and that path loads the full font lazily
// (see [fontSource.rasterFont]). Offsets and lengths are untouched, and
// go-text neither sorts the directory nor verifies checksums.
type tableFilter struct {
	src    io.ReaderAt
	size   int64
	pos    int64
	hide   []int64
	hidden map[int]bool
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
		if pos, ok := f.gvarEntry(offset); ok {
			f.hide = append(f.hide, pos)
			f.hidden[i] = true
		}
	}
}

// gvarEntry returns the absolute position of the gvar tag in the directory
// of the face at offset, if the face has both gvar and HVAR.
func (f *tableFilter) gvarEntry(offset int64) (int64, bool) {
	var head [12]byte
	if !readFullAt(f.src, head[:], offset) {
		return 0, false
	}
	count := int(binary.BigEndian.Uint16(head[4:]))
	dir := make([]byte, count*16)
	if !readFullAt(f.src, dir, offset+12) {
		return 0, false
	}
	gvar, hvar := ot.MustNewTag("gvar"), ot.MustNewTag("HVAR")
	gvarPos, hasHVAR := int64(-1), false
	for i := range count {
		entry := dir[i*16:]
		switch ot.NewTag(entry[0], entry[1], entry[2], entry[3]) {
		case gvar:
			if gvarPos < 0 {
				gvarPos = offset + 12 + int64(i)*16
			}
		case hvar:
			hasHVAR = true
		}
	}
	return gvarPos, gvarPos >= 0 && hasHVAR
}

// ReadAt implements [io.ReaderAt].
func (f *tableFilter) ReadAt(p []byte, off int64) (int, error) {
	n, err := f.src.ReadAt(p, off)
	end := off + int64(n)
	for _, pos := range f.hide {
		if pos+4 <= off || pos >= end {
			continue
		}
		for k, b := range hiddenGvarTag {
			if idx := pos + int64(k) - off; idx >= 0 && idx < int64(n) {
				p[idx] = b
			}
		}
	}
	return n, err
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
