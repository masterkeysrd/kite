package backend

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

// TextureFormat is the pixel layout of a texture.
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
