package gpu

// BlendMode identifies a CSS Compositing Level 1 separable blend mode used
// by [Scene.PushBlend]. The values and order match the CSS mix-blend-mode
// enumeration.
type BlendMode uint8

// Blend modes.
const (
	BlendNormal BlendMode = iota
	BlendMultiply
	BlendScreen
	BlendOverlay
	BlendDarken
	BlendLighten
	BlendColorDodge
	BlendColorBurn
	BlendHardLight
	BlendSoftLight
	BlendDifference
	BlendExclusion
)
