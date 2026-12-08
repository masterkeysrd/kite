package style

import (
	"encoding/json"

	"github.com/masterkeysrd/kite/internal/blend"
)

// MixBlendMode selects how an element's content blends with its backdrop using
// CSS Compositing Level 1 separable blend modes.
type MixBlendMode uint8

const (
	BlendNormal     MixBlendMode = MixBlendMode(blend.Normal)     // Default source-over compositing.
	BlendMultiply   MixBlendMode = MixBlendMode(blend.Multiply)   // Multiplies backdrop and source colors.
	BlendScreen     MixBlendMode = MixBlendMode(blend.Screen)     // Inverts, multiplies, and inverts again.
	BlendOverlay    MixBlendMode = MixBlendMode(blend.Overlay)    // Multiplies or screens depending on backdrop lightness.
	BlendDarken     MixBlendMode = MixBlendMode(blend.Darken)     // Selects the darker of backdrop and source per channel.
	BlendLighten    MixBlendMode = MixBlendMode(blend.Lighten)    // Selects the lighter of backdrop and source per channel.
	BlendColorDodge MixBlendMode = MixBlendMode(blend.ColorDodge) // Brightens the backdrop to reflect the source.
	BlendColorBurn  MixBlendMode = MixBlendMode(blend.ColorBurn)  // Darkens the backdrop to reflect the source.
	BlendHardLight  MixBlendMode = MixBlendMode(blend.HardLight)  // Multiplies or screens depending on source lightness.
	BlendSoftLight  MixBlendMode = MixBlendMode(blend.SoftLight)  // Softens or deepens colors depending on source lightness.
	BlendDifference MixBlendMode = MixBlendMode(blend.Difference) // Absolute difference between backdrop and source.
	BlendExclusion  MixBlendMode = MixBlendMode(blend.Exclusion)  // Lower-contrast difference blend.
)

// String returns the canonical CSS lowercase name of m.
func (m MixBlendMode) String() string {
	return blend.Mode(m).String()
}

// MarshalJSON serializes MixBlendMode as its CSS lowercase name.
func (m MixBlendMode) MarshalJSON() ([]byte, error) {
	return json.Marshal(m.String())
}

// BackdropFilter describes CSS backdrop-filter effects applied to pixels behind
// an element before painting the element's own background, border, and content.
// It supports Gaussian blur and composable 4x5 color-space filters.
type BackdropFilter struct {
	blurRadius float32
	matrix     blend.Matrix
	hasMatrix  bool
}

// BackdropBlur creates a BackdropFilter with a Gaussian blur radius in logical pixels.
func BackdropBlur(radiusPx float32) BackdropFilter {
	return BackdropFilter{}.Blur(radiusPx)
}

// BackdropBrightness creates a BackdropFilter applying CSS brightness(amount).
func BackdropBrightness(amount float32) BackdropFilter {
	return BackdropFilter{}.Brightness(amount)
}

// BackdropContrast creates a BackdropFilter applying CSS contrast(amount).
func BackdropContrast(amount float32) BackdropFilter {
	return BackdropFilter{}.Contrast(amount)
}

// BackdropGrayscale creates a BackdropFilter applying CSS grayscale(amount).
func BackdropGrayscale(amount float32) BackdropFilter {
	return BackdropFilter{}.Grayscale(amount)
}

// BackdropSaturate creates a BackdropFilter applying CSS saturate(amount).
func BackdropSaturate(amount float32) BackdropFilter {
	return BackdropFilter{}.Saturate(amount)
}

// BackdropInvert creates a BackdropFilter applying CSS invert(amount).
func BackdropInvert(amount float32) BackdropFilter {
	return BackdropFilter{}.Invert(amount)
}

// BackdropSepia creates a BackdropFilter applying CSS sepia(amount).
func BackdropSepia(amount float32) BackdropFilter {
	return BackdropFilter{}.Sepia(amount)
}

// BackdropHueRotate creates a BackdropFilter applying CSS hue-rotate(degrees).
func BackdropHueRotate(degrees float32) BackdropFilter {
	return BackdropFilter{}.HueRotate(degrees)
}

// Blur sets the Gaussian blur standard deviation in logical pixels.
// Non-positive or NaN values clear the blur radius to zero.
func (f BackdropFilter) Blur(radiusPx float32) BackdropFilter {
	if radiusPx > 0 {
		f.blurRadius = radiusPx
	} else {
		f.blurRadius = 0
	}
	return f
}

func (f BackdropFilter) compose(m blend.Matrix) BackdropFilter {
	var next blend.Matrix
	if !f.hasMatrix {
		next = m
	} else {
		next = f.matrix.Then(m)
	}
	if next.IsIdentity() {
		f.matrix = blend.Matrix{}
		f.hasMatrix = false
	} else {
		f.matrix = next
		f.hasMatrix = true
	}
	return f
}

// Brightness composes a CSS brightness(amount) filter (0 = black, 1 = unchanged).
func (f BackdropFilter) Brightness(amount float32) BackdropFilter {
	return f.compose(blend.Brightness(amount))
}

// Contrast composes a CSS contrast(amount) filter (0 = flat gray, 1 = unchanged).
func (f BackdropFilter) Contrast(amount float32) BackdropFilter {
	return f.compose(blend.Contrast(amount))
}

// Grayscale composes a CSS grayscale(amount) filter (0 = unchanged, 1 = full gray).
func (f BackdropFilter) Grayscale(amount float32) BackdropFilter {
	return f.compose(blend.Grayscale(amount))
}

// Saturate composes a CSS saturate(amount) filter (0 = grayscale, 1 = unchanged).
func (f BackdropFilter) Saturate(amount float32) BackdropFilter {
	return f.compose(blend.Saturate(amount))
}

// Invert composes a CSS invert(amount) filter (0 = unchanged, 1 = full inverse).
func (f BackdropFilter) Invert(amount float32) BackdropFilter {
	return f.compose(blend.Invert(amount))
}

// Sepia composes a CSS sepia(amount) filter (0 = unchanged, 1 = full sepia).
func (f BackdropFilter) Sepia(amount float32) BackdropFilter {
	return f.compose(blend.Sepia(amount))
}

// HueRotate composes a CSS hue-rotate(degrees) filter.
func (f BackdropFilter) HueRotate(degrees float32) BackdropFilter {
	return f.compose(blend.HueRotate(degrees))
}

// BlurRadius returns the Gaussian blur radius in logical pixels.
func (f BackdropFilter) BlurRadius() float32 {
	return f.blurRadius
}

// Matrix returns the composed 4x5 color matrix, or the identity matrix if unset.
func (f BackdropFilter) Matrix() blend.Matrix {
	if !f.hasMatrix {
		return blend.Identity()
	}
	return f.matrix
}

// HasMatrix reports whether f applies a non-identity color matrix.
func (f BackdropFilter) HasMatrix() bool {
	return f.hasMatrix
}

// IsZero reports whether f performs neither blur nor color-matrix transformation.
func (f BackdropFilter) IsZero() bool {
	return f.blurRadius <= 0 && !f.hasMatrix
}

// Equal reports whether f and other produce the same blur and color matrix.
func (f BackdropFilter) Equal(other BackdropFilter) bool {
	if f.blurRadius != other.blurRadius || f.hasMatrix != other.hasMatrix {
		return false
	}
	return !f.hasMatrix || f.matrix == other.matrix
}

// MarshalJSON serializes the active backdrop filter fields for DevTools inspection.
func (f BackdropFilter) MarshalJSON() ([]byte, error) {
	m := make(map[string]any, 2)
	if f.blurRadius > 0 {
		m["BlurRadius"] = f.blurRadius
	}
	if f.hasMatrix {
		m["Matrix"] = f.matrix
	}
	return json.Marshal(m)
}
