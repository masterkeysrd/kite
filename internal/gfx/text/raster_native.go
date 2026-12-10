package text

import "sync/atomic"

type nativeFace interface {
	Rasterize(glyphID uint16, ppem, opticalSize, subpixelX float32, isColor bool) (GlyphBitmap, bool)
	Close()
}

// Rasterizer selects the glyph rasterizer. The zero value [RasterizerAuto]
// prefers the OS-native rasterizer and falls back to pure Go.
type Rasterizer uint32

const (
	// RasterizerAuto prefers the native rasterizer where available.
	RasterizerAuto Rasterizer = iota
	// RasterizerNative forces the OS-native glyph rasterizer.
	RasterizerNative
	// RasterizerGo forces the pure-Go glyph rasterizer.
	RasterizerGo
)

var activeRasterizer atomic.Uint32

// SetRasterizer selects the process-wide glyph rasterizer. The host resolves
// KITE_GFX_RASTERIZER and the app's rasterizer setting into this call.
func SetRasterizer(r Rasterizer) {
	activeRasterizer.Store(uint32(r))
}

// CurrentRasterizer returns the rasterizer selected with [SetRasterizer].
func CurrentRasterizer() Rasterizer {
	return Rasterizer(activeRasterizer.Load())
}

func nativeRasterizerEnabled() bool {
	return CurrentRasterizer() != RasterizerGo
}
