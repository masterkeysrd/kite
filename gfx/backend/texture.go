package backend

import "github.com/masterkeysrd/kite/core/geom"

// TextureID identifies immutable pixels across the windows of one app.
// Compare IDs for equality; their values do not describe GPU placement.
type TextureID struct {
	owner         uint64
	item, variant uint32
	image         bool
}

// GlyphTextureID identifies a glyph at one raster size and subpixel phase.
func GlyphTextureID(font uint64, glyph, variant uint32) TextureID {
	return TextureID{owner: font, item: glyph, variant: variant}
}

// ImageTextureID identifies an immutable source image.
func ImageTextureID(image uint64) TextureID { return TextureID{owner: image, image: true} }

// TextureData holds tightly packed pixels in top-to-bottom row order.
type TextureData struct {
	Format        TextureFormat
	Width, Height int
	Pixels        []byte
}

// TextureFormat is the pixel layout of a texture page.
type TextureFormat uint8

// Texture formats.
const (
	// FormatR8 is one 8-bit coverage channel per pixel, used by glyphs that
	// take the color of the text.
	FormatR8 TextureFormat = iota
	// FormatRGBA8 is four 8-bit straight-alpha channels per pixel, used by
	// color glyphs and images.
	FormatRGBA8
)

// BytesPerPixel returns the size of one pixel in bytes, or 0 for an unknown
// format.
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

// TextureRegion locates one glyph or image inside the app-wide texture pages
// that [App.UploadTextures] fills. A display list command draws a region by
// sampling its UV rectangle.
type TextureRegion struct {
	// Page is the index of the texture page holding the region.
	Page uint16
	// Format is the pixel layout of the page.
	Format TextureFormat
	// X and Y are the top-left texel of the region in the page.
	X, Y uint16
	// Width and Height are the region size in texels.
	Width, Height uint16
	// UV is the region as a fraction of the page, with the origin at the
	// top-left.
	UV geom.Rect
}

// TextureUpload is one pixel update to a texture page. The first upload that
// names a page creates it with the given page size; later uploads write into
// it.
type TextureUpload struct {
	// Page is the index of the texture page to update.
	Page uint16
	// Format is the pixel layout of the page and of Pixels.
	Format TextureFormat
	// PageWidth and PageHeight are the page size in texels.
	PageWidth, PageHeight uint16
	// X and Y are the top-left texel of the updated rectangle.
	X, Y uint16
	// Width and Height are the updated rectangle size in texels.
	Width, Height uint16
	// Pixels holds Width*Height pixels, tightly packed, top row first. It is
	// borrowed for the duration of the call.
	Pixels []byte
}
