package gpu

import (
	"fmt"
	"math"
	"slices"
	"sync"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// AtlasKey identifies one rasterized glyph or image.
type AtlasKey = backend.TextureID

// GlyphAtlasKey identifies a glyph at a particular raster size and phase.
func GlyphAtlasKey(fontID uint64, glyphID, scaleBits uint32) AtlasKey {
	return backend.GlyphTextureID(fontID, glyphID, scaleBits)
}

// ImageAtlasKey identifies an immutable source image.
func ImageAtlasKey(imageID uint64) AtlasKey { return backend.ImageTextureID(imageID) }

type atlasPage struct {
	format                     backend.TextureFormat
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
//
// An Atlas is shared by every window of an app, so every method is safe for
// concurrent use. [Atlas.Flush] keeps a window from drawing with regions whose
// pixels another window drained but has not uploaded yet.
type Atlas struct {
	// flushMu serializes Flush; lock order: flushMu, then mu.
	flushMu sync.Mutex
	mu      sync.Mutex
	atlasStorage
	glyphBearings map[AtlasKey]geom.Point
}

type atlasStorage struct {
	maxPageSize int
	regions     map[backend.TextureID]backend.TextureRegion
	pages       []atlasPage
	uploads     []backend.TextureUpload
}

func newStorage(size int) atlasStorage {
	if size <= 0 {
		size = 1024
	}
	return atlasStorage{
		maxPageSize: min(size, math.MaxUint16),
		regions:     make(map[backend.TextureID]backend.TextureRegion),
	}
}

// DeviceAtlas owns the placement of immutable textures on one device.
// Only the backend's GPU goroutine may use it.
type DeviceAtlas struct{ atlasStorage }

// NewDeviceAtlas creates empty texture pages with the given maximum side.
func NewDeviceAtlas(size int) *DeviceAtlas {
	return &DeviceAtlas{newStorage(size)}
}

// Apply places new definitions, retaining their pixels until Upload succeeds.
func (a *DeviceAtlas) Apply(list *backend.DisplayList) {
	for id, t := range list.Defines() {
		_, _ = a.insert(id, t.Format, t.Width, t.Height, t.Pixels)
	}
}

// Resolve returns the placement of a previously defined texture.
func (a *DeviceAtlas) Resolve(id backend.TextureID) (backend.TextureRegion, bool) {
	return a.lookup(id)
}

// Upload writes outstanding definitions after the device has opened a surface.
// On failure the pixels remain available for the next drawn frame.
func (a *DeviceAtlas) Upload(drv Driver) error {
	if len(a.uploads) == 0 {
		return nil
	}
	if err := drv.UploadAtlas(a.uploads); err != nil {
		return err
	}
	clear(a.uploads)
	a.uploads = a.uploads[:0]
	return nil
}

// NewAtlas returns an atlas whose pages are at most maxPageSize texels on a
// side (1024 when maxPageSize <= 0). No single item may exceed that size.
func NewAtlas(maxPageSize int) *Atlas {
	return &Atlas{
		atlasStorage:  newStorage(maxPageSize),
		glyphBearings: make(map[AtlasKey]geom.Point),
	}
}
func (a *Atlas) Lookup(key AtlasKey) (backend.TextureRegion, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lookup(key)
}

func (a *atlasStorage) lookup(key backend.TextureID) (backend.TextureRegion, bool) {
	r, ok := a.regions[key]
	return r, ok
}

func (a *Atlas) LookupGlyph(key AtlasKey) (backend.TextureRegion, geom.Point, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.lookupGlyph(key)
}

func (a *Atlas) lookupGlyph(key AtlasKey) (backend.TextureRegion, geom.Point, bool) {
	region, ok := a.regions[key]
	if !ok {
		return backend.TextureRegion{}, geom.Point{}, false
	}
	bearing, ok := a.glyphBearings[key]
	if !ok {
		return backend.TextureRegion{}, geom.Point{}, false
	}
	return region, bearing, true
}

func (a *Atlas) InsertGlyph(key AtlasKey, format backend.TextureFormat, width, height int, bearing geom.Point, pixels []byte) (backend.TextureRegion, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if region, _, ok := a.lookupGlyph(key); ok {
		return region, nil
	}
	if width <= 0 || height <= 0 {
		a.regions[key] = backend.TextureRegion{}
		a.glyphBearings[key] = bearing
		return backend.TextureRegion{}, nil
	}
	region, err := a.insert(key, format, width, height, pixels)
	if err != nil {
		return backend.TextureRegion{}, err
	}
	a.glyphBearings[key] = bearing
	return region, nil
}

func (a *Atlas) Insert(key AtlasKey, format backend.TextureFormat, width, height int, pixels []byte) (backend.TextureRegion, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.insert(key, format, width, height, pixels)
}

func (a *atlasStorage) insert(
	key backend.TextureID,
	format backend.TextureFormat,
	width, height int,
	pixels []byte,
) (backend.TextureRegion, error) {
	if r, ok := a.lookup(key); ok {
		return r, nil
	}

	if width <= 0 || height <= 0 || width > a.maxPageSize || height > a.maxPageSize {
		return backend.TextureRegion{}, fmt.Errorf(
			"atlas: dimensions %dx%d outside page size %d",
			width, height, a.maxPageSize,
		)
	}

	bpp := format.BytesPerPixel()
	if bpp == 0 {
		return backend.TextureRegion{}, fmt.Errorf("atlas: unsupported texture format %d", format)
	}

	expected := int64(width) * int64(height) * int64(bpp)
	if int64(len(pixels)) != expected {
		return backend.TextureRegion{}, fmt.Errorf("atlas: got %d pixel bytes, want %d", len(pixels), expected)
	}

	page, pageSize, origin, err := a.place(format, width, height)
	if err != nil {
		return backend.TextureRegion{}, err
	}

	bounds := geom.RectAs[float32](geom.RectOf[int]{
		Origin: origin,
		Size: geom.CellSize{
			Width:  width,
			Height: height,
		},
	})
	size := float32(pageSize)
	region := backend.TextureRegion{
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
	a.uploads = append(a.uploads, backend.TextureUpload{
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
func (a *atlasStorage) place(
	format backend.TextureFormat, width, height int,
) (uint16, int, geom.CellPoint, error) {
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
func (a *Atlas) PendingUploads() []backend.TextureUpload {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.uploads
}

func (a *Atlas) DrainUploads() []backend.TextureUpload {
	a.mu.Lock()
	defer a.mu.Unlock()
	uploads := a.uploads
	a.uploads = nil
	return uploads
}

// Flush hands every pending upload to upload and returns its error. Flushes
// do not overlap, so when Flush returns, everything inserted before it was
// called has reached upload, whichever window's flush drained it.
func (a *Atlas) Flush(upload func([]backend.TextureUpload) error) error {
	a.flushMu.Lock()
	defer a.flushMu.Unlock()
	uploads := a.DrainUploads()
	if len(uploads) == 0 || upload == nil {
		return nil
	}
	return upload(uploads)
}

func (a *Atlas) ClearUploads() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.clearUploads()
}

func (a *Atlas) clearUploads() { clear(a.uploads); a.uploads = a.uploads[:0] }

func (a *Atlas) PageCount() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return len(a.pages)
}

func (a *Atlas) Reset() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.clearUploads()
	clear(a.regions)
	clear(a.glyphBearings)
	a.pages = a.pages[:0]
}
