package gpu

import (
	"fmt"
	"math"
	"slices"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// Region locates immutable pixels on a device page.
type Region struct {
	Page          uint16
	Format        backend.TextureFormat
	X, Y          uint16
	Width, Height uint16
	UV            geom.Rect
}

// Upload updates a rectangle of a device page with tightly packed pixels.
type Upload struct {
	Page                  uint16
	Format                backend.TextureFormat
	PageWidth, PageHeight uint16
	X, Y                  uint16
	Width, Height         uint16
	Pixels                []byte
}

type atlasPage struct {
	format                     backend.TextureFormat
	size                       int
	nextX, shelfY, shelfHeight int
}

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

// DeviceAtlas owns the placement of immutable textures on one device.
// Only the backend's GPU goroutine may use it.
type DeviceAtlas struct {
	maxPageSize int
	regions     map[backend.TextureID]Region
	pages       []atlasPage
	uploads     []Upload
}

// NewDeviceAtlas creates empty texture pages with the given maximum side.
func NewDeviceAtlas(size int) *DeviceAtlas {
	if size <= 0 {
		size = 1024
	}
	return &DeviceAtlas{
		maxPageSize: min(size, math.MaxUint16),
		regions:     make(map[backend.TextureID]Region),
	}
}

// Apply places new definitions, retaining their pixels until Upload succeeds.
func (a *DeviceAtlas) Apply(list *backend.DisplayList) {
	for id, t := range list.Defines() {
		_, _ = a.insert(id, t)
	}
}

// Resolve returns the placement of a previously defined texture.
func (a *DeviceAtlas) Resolve(id backend.TextureID) (Region, bool) {
	if a == nil {
		return Region{}, false
	}
	r, ok := a.regions[id]
	return r, ok
}

// Upload writes outstanding definitions after the device has opened a surface.
// On failure the pixels remain available for the next drawn frame.
func (a *DeviceAtlas) Upload(drv Driver) error {
	if len(a.uploads) == 0 {
		return nil
	}
	if err := drv.UploadAtlas(a, a.uploads); err != nil {
		return err
	}
	clear(a.uploads)
	a.uploads = a.uploads[:0]
	return nil
}

func (a *DeviceAtlas) insert(key backend.TextureID, data backend.TextureData) (Region, error) {
	if r, ok := a.Resolve(key); ok {
		return r, nil
	}
	format, width, height := data.Format, data.Width, data.Height
	if width <= 0 || height <= 0 || width > a.maxPageSize || height > a.maxPageSize {
		return Region{}, fmt.Errorf(
			"atlas: dimensions %dx%d outside page size %d",
			width, height, a.maxPageSize,
		)
	}
	bpp := format.BytesPerPixel()
	if bpp == 0 {
		return Region{}, fmt.Errorf("atlas: unsupported texture format %d", format)
	}
	expected := int64(width) * int64(height) * int64(bpp)
	if int64(len(data.Pixels)) != expected {
		return Region{}, fmt.Errorf("atlas: got %d pixel bytes, want %d",
			len(data.Pixels), expected)
	}
	page, pageSize, origin, err := a.place(format, width, height)
	if err != nil {
		return Region{}, err
	}
	size := float32(pageSize)
	region := Region{
		Page: page, Format: format,
		X: uint16(origin.X), Y: uint16(origin.Y),
		Width: uint16(width), Height: uint16(height),
		UV: geom.Rect{
			Origin: geom.Point{X: float32(origin.X) / size, Y: float32(origin.Y) / size},
			Size:   geom.Size{Width: float32(width) / size, Height: float32(height) / size},
		},
	}
	a.regions[key] = region
	a.uploads = append(a.uploads, Upload{
		Page:       page,
		Format:     format,
		PageWidth:  uint16(pageSize),
		PageHeight: uint16(pageSize),
		X:          region.X,
		Y:          region.Y,
		Width:      region.Width,
		Height:     region.Height,
		Pixels:     slices.Clone(data.Pixels),
	})
	return region, nil
}

// place finds room for a width×height item in a page of format, opening a
// new page when none fits. It returns the page index and its size.
func (a *DeviceAtlas) place(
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
