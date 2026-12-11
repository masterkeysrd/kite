package backend

// BlendMode identifies a CSS Compositing Level 1 separable blend mode used
// by [DisplayList.PushBlend]. The values and order match the CSS
// mix-blend-mode enumeration.
type BlendMode uint8

// Blend modes.
const (
	// BlendNormal draws the source over the backdrop without mixing.
	BlendNormal BlendMode = iota
	// BlendMultiply multiplies source and backdrop.
	BlendMultiply
	// BlendScreen inverts, multiplies and inverts again.
	BlendScreen
	// BlendOverlay multiplies or screens depending on the backdrop.
	BlendOverlay
	// BlendDarken keeps the darker channel.
	BlendDarken
	// BlendLighten keeps the lighter channel.
	BlendLighten
	// BlendColorDodge brightens the backdrop to reflect the source.
	BlendColorDodge
	// BlendColorBurn darkens the backdrop to reflect the source.
	BlendColorBurn
	// BlendHardLight multiplies or screens depending on the source.
	BlendHardLight
	// BlendSoftLight darkens or lightens depending on the source.
	BlendSoftLight
	// BlendDifference subtracts the darker channel from the lighter one.
	BlendDifference
	// BlendExclusion is a lower-contrast variant of BlendDifference.
	BlendExclusion
)
