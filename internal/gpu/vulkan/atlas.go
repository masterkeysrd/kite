//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"fmt"

	"github.com/masterkeysrd/kite/internal/gpu"
)

// textureKey identifies one atlas page image. A page is recreated whenever its format, page
// number or extent changes, mirroring the Metal driver's texture table.
type textureKey struct {
	format gpu.TextureFormat
	page   uint16
}

// atlasPage is the sampled image for one atlas page plus the extent it was created for.
type atlasPage struct {
	block  *allocation
	view   uintptr
	width  uint16
	height uint16
}

// atlas owns the page images sampled by glyph and image batches.
type atlas struct {
	allocator *allocator
	pages     map[textureKey]*atlasPage
}

func newAtlas(al *allocator) *atlas {
	return &atlas{allocator: al, pages: make(map[textureKey]*atlasPage)}
}

// page returns the image view for an upload, creating or recreating the page image when the
// requested extent differs from the one on file.
func (at *atlas) page(upload gpu.AtlasUpload) (*atlasPage, error) {
	key := textureKey{upload.Format, upload.Page}
	page, ok := at.pages[key]
	if ok && page.width == upload.PageWidth && page.height == upload.PageHeight {
		return page, nil
	}
	if ok {
		// The engine grew a page: the old contents are gone, so the new image starts empty
		// and the caller's uploads refill it.
		at.allocator.free(page.block)
	}
	block, err := at.allocator.newImage(uint32(upload.PageWidth), uint32(upload.PageHeight),
		atlasFormat(upload.Format), imageUsageSampledBit|imageUsageTransferDstBit)
	if err != nil {
		return nil, fmt.Errorf("vulkan: atlas page %d: %w", upload.Page, err)
	}
	view, err := at.allocator.imageView(block.image, atlasFormat(upload.Format))
	if err != nil {
		at.allocator.free(block)
		return nil, err
	}
	block.view = view
	page = &atlasPage{block: block, view: view, width: upload.PageWidth, height: upload.PageHeight}
	at.pages[key] = page
	return page, nil
}

// upload copies a sub-rectangle into a page image, leaving the page in shader-read-only
// layout. The upload is validated before any page image is created so a malformed request
// cannot allocate.
func (at *atlas) upload(upload gpu.AtlasUpload) error {
	width, height := int(upload.Width), int(upload.Height)
	stride := width * upload.Format.BytesPerPixel()
	if stride == 0 || height == 0 || len(upload.Pixels) != stride*height ||
		int(upload.X)+width > int(upload.PageWidth) || int(upload.Y)+height > int(upload.PageHeight) {
		return errInvalidAtlasUpload
	}
	page, err := at.page(upload)
	if err != nil {
		return err
	}
	return at.allocator.uploadRegion(page.block, atlasFormat(upload.Format), upload, stride)
}

// get returns the view bound to a page, or zero when nothing has been uploaded for it.
func (at *atlas) get(format gpu.TextureFormat, page uint16) uintptr {
	entry := at.pages[textureKey{format, page}]
	if entry == nil {
		return 0
	}
	return entry.view
}

// destroy releases every page image.
func (at *atlas) destroy() {
	if at == nil {
		return
	}
	for key, page := range at.pages {
		at.allocator.free(page.block)
		delete(at.pages, key)
	}
}
