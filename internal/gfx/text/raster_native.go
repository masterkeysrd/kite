package text

import (
	"os"
	"strings"
	"sync/atomic"
)

type nativeFace interface {
	Rasterize(glyphID uint16, ppem, opticalSize, subpixelX float32, isColor bool) (GlyphBitmap, bool)
	Close()
}

// nativeRasterizerOverride allows tests to force native (1) or pure-Go (2)
// rasterization without mutating process-wide environment variables.
// 0 means follow KITE_GFX_RASTERIZER.
var nativeRasterizerOverride atomic.Int32

func nativeRasterizerEnabled() bool {
	switch nativeRasterizerOverride.Load() {
	case 1:
		return true
	case 2:
		return false
	}
	v := strings.TrimSpace(strings.ToLower(os.Getenv("KITE_GFX_RASTERIZER")))
	return v != "go"
}
