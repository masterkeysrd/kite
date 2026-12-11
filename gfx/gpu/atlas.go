package gpu

import (
	"fmt"
	"math"
	"slices"

	"github.com/masterkeysrd/kite/core/geom"
)

type TextureFormat uint8

const (
	FormatR8 TextureFormat = iota
	FormatRGBA8
)

func (f TextureFormat) BytesPerPixel() int {
	switch f {
	case FormatR8:
		return 1
	case FormatRGBA8:
		return 4
	default:
		return 0
	}
}

type AtlasKey struct {
	Namespace       uint8
	OwnerID         uint64
	ItemID, Variant uint32
}

const (
	glyphNamespace uint8 = iota
	imageNamespace
)

func GlyphAtlasKey(fontID uint64, glyphID, scaleBits uint32) AtlasKey {
	return AtlasKey{
		Namespace: glyphNamespace,
		OwnerID:   fontID,
		ItemID:    glyphID,
		Variant:   scaleBits,
	}
}

func ImageAtlasKey(imageID uint64) AtlasKey {
	return AtlasKey{
		Namespace: imageNamespace,
		OwnerID:   imageID,
	}
}

type AtlasRegion struct {
	Page                uint16
	Format              TextureFormat
	X, Y, Width, Height uint16
	UV                  geom.Rect
}

type AtlasUpload struct {
	Page                  uint16
	Format                TextureFormat
	PageWidth, PageHeight uint16
	X, Y, Width, Height   uint16
	Pixels                []byte
}

type atlasPage struct {
	format                     TextureFormat
	size                       int
	nextX, shelfY, shelfHeight int
}

// minAtlasPageSize is the side of the first page of each format. Later pages
// of that format double up to the atlas maximum, so an app showing a few
// colour glyphs pays for a small texture instead of a full-size one.
const minAtlasPageSize = 512

// Adjacent entries share a one-texel gutter. Page edges need none with clamp-to-edge sampling.
func (p *atlasPage) place(size, width, height int) (geom.CellPoint, bool) {
	const gutter = 1
	x, y, shelfHeight := p.nextX, p.shelfY, p.shelfHeight
	if x+width > size {
		x = 0
		y += shelfHeight + gutter
		shelfHeight = 0
	}
	if y+height > size {
		return geom.CellPoint{}, false
	}
	p.nextX = x + width + gutter
	p.shelfY = y
	p.shelfHeight = max(shelfHeight, height)
	return geom.CellPoint{X: x, Y: y}, true
}

// Atlas packs glyphs and images into texture pages, one format per page.
// Pages start small and grow per format up to the maximum page size; each
// page keeps its size, so regions and their UVs never move.
type Atlas struct {
	maxPageSize   int
	regions       map[AtlasKey]AtlasRegion
	glyphBearings map[AtlasKey]geom.Point
	pages         []atlasPage
	uploads       []AtlasUpload
}

// NewAtlas returns an atlas whose pages are at most maxPageSize texels on a
// side (1024 when maxPageSize <= 0). No single item may exceed that size.
func NewAtlas(maxPageSize int) *Atlas {
	if maxPageSize <= 0 {
		maxPageSize = 1024
	}
	return &Atlas{
		maxPageSize:   min(maxPageSize, math.MaxUint16),
		regions:       make(map[AtlasKey]AtlasRegion),
		glyphBearings: make(map[AtlasKey]geom.Point),
	}
}
func (a *Atlas) Lookup(key AtlasKey) (AtlasRegion, bool) {
	r, ok := a.regions[key]
	return r, ok
}

func (a *Atlas) LookupGlyph(key AtlasKey) (AtlasRegion, geom.Point, bool) {
	region, ok := a.regions[key]
	if !ok {
		return AtlasRegion{}, geom.Point{}, false
	}
	bearing, ok := a.glyphBearings[key]
	if !ok {
		return AtlasRegion{}, geom.Point{}, false
	}
	return region, bearing, true
}

func (a *Atlas) InsertGlyph(key AtlasKey, format TextureFormat, width, height int, bearing geom.Point, pixels []byte) (AtlasRegion, error) {
	if region, _, ok := a.LookupGlyph(key); ok {
		return region, nil
	}
	if width <= 0 || height <= 0 {
		a.regions[key] = AtlasRegion{}
		a.glyphBearings[key] = bearing
		return AtlasRegion{}, nil
	}
	region, err := a.Insert(key, format, width, height, pixels)
	if err != nil {
		return AtlasRegion{}, err
	}
	a.glyphBearings[key] = bearing
	return region, nil
}

func (a *Atlas) Insert(key AtlasKey, format TextureFormat, width, height int, pixels []byte) (AtlasRegion, error) {
	if r, ok := a.Lookup(key); ok {
		return r, nil
	}

	if width <= 0 || height <= 0 || width > a.maxPageSize || height > a.maxPageSize {
		return AtlasRegion{}, fmt.Errorf(
			"atlas: dimensions %dx%d outside page size %d",
			width, height, a.maxPageSize,
		)
	}

	bpp := format.BytesPerPixel()
	if bpp == 0 {
		return AtlasRegion{}, fmt.Errorf("atlas: unsupported texture format %d", format)
	}

	expected := int64(width) * int64(height) * int64(bpp)
	if int64(len(pixels)) != expected {
		return AtlasRegion{}, fmt.Errorf("atlas: got %d pixel bytes, want %d", len(pixels), expected)
	}

	page, pageSize, origin, err := a.place(format, width, height)
	if err != nil {
		return AtlasRegion{}, err
	}

	bounds := geom.RectAs[float32](geom.RectOf[int]{
		Origin: origin,
		Size: geom.CellSize{
			Width:  width,
			Height: height,
		},
	})
	size := float32(pageSize)
	region := AtlasRegion{
		Page: page, Format: format,
		X:      uint16(origin.X),
		Y:      uint16(origin.Y),
		Width:  uint16(width),
		Height: uint16(height),
		UV: geom.Rect{
			Origin: geom.Point{
				X: bounds.Origin.X / size,
				Y: bounds.Origin.Y / size,
			},
			Size: geom.Size{
				Width: bounds.Size.Width / size, Height: bounds.Size.Height / size},
		},
	}
	a.regions[key] = region
	a.uploads = append(a.uploads, AtlasUpload{
		Page:       page,
		Format:     format,
		PageWidth:  uint16(pageSize),
		PageHeight: uint16(pageSize),
		X:          region.X,
		Y:          region.Y,
		Width:      region.Width,
		Height:     region.Height,
		Pixels:     slices.Clone(pixels),
	})
	return region, nil
}

// place finds room for a width×height item in a page of format, opening a
// new page when none fits. It returns the page index and its size.
func (a *Atlas) place(format TextureFormat, width, height int) (uint16, int, geom.CellPoint, error) {
	size := min(minAtlasPageSize, a.maxPageSize)
	for i := range a.pages {
		p := &a.pages[i]
		if p.format != format {
			continue
		}
		if origin, ok := p.place(p.size, width, height); ok {
			return uint16(i), p.size, origin, nil
		}
		size = min(2*p.size, a.maxPageSize)
	}
	for size < max(width, height) {
		size = min(2*size, a.maxPageSize)
	}
	if len(a.pages) > math.MaxUint16 {
		return 0, 0, geom.CellPoint{}, fmt.Errorf("atlas: no more page IDs")
	}
	page := atlasPage{format: format, size: size}
	origin, _ := page.place(size, width, height)
	index := uint16(len(a.pages))
	a.pages = append(a.pages, page)
	return index, size, origin, nil
}

// PendingUploads returns a borrowed, read-only view. DrainUploads transfers ownership instead.
func (a *Atlas) PendingUploads() []AtlasUpload { return a.uploads }
func (a *Atlas) DrainUploads() []AtlasUpload   { uploads := a.uploads; a.uploads = nil; return uploads }
func (a *Atlas) ClearUploads()                 { clear(a.uploads); a.uploads = a.uploads[:0] }
func (a *Atlas) PageCount() int                { return len(a.pages) }
func (a *Atlas) Reset() {
	a.ClearUploads()
	clear(a.regions)
	clear(a.glyphBearings)
	a.pages = a.pages[:0]
}
