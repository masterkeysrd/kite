package element

import "github.com/masterkeysrd/kite/gfx/style"

// Neutral browser-style UA system tokens (CSS Color 4 Field / ButtonFace /
// AccentColor equivalents) so unstyled controls always pair background and
// foreground colors with high contrast in both light and dark modes.
var (
	uaDarkQuery = style.Q().Dark()

	// Light mode system tokens
	uaFieldBg         = style.White
	uaFieldText       = style.Hex("#111827")
	uaFieldBorder     = style.Hex("#8f8f9d")
	uaPlaceholderInk  = style.Hex("#757575")
	uaAccent          = style.Hex("#0066cc")
	uaTrackBg         = style.Hex("#e5e7eb")
	uaMenuBorderColor = style.Hex("#d1d5db")
	uaMenuHoverBg     = style.Hex("#f3f4f6")
	uaMenuFocusBg     = style.Hex("#e5e7eb")
	uaMenuShadow      = style.BoxShadow{OffsetY: 6, Blur: 18, Color: style.RGBA(0, 0, 0, 48)}

	// Dark mode system tokens
	uaDarkFieldBg         = style.Hex("#1e2028")
	uaDarkFieldText       = style.Hex("#f3f4f6")
	uaDarkFieldBorder     = style.Hex("#525560")
	uaDarkPlaceholderInk  = style.Hex("#9ca3af")
	uaDarkAccent          = style.Hex("#0a84ff")
	uaDarkTrackBg         = style.Hex("#2b2d38")
	uaDarkMenuBorderColor = style.Hex("#3a3d4a")
	uaDarkMenuHoverBg     = style.Hex("#2b2e3b")
	uaDarkMenuFocusBg     = style.Hex("#353949")
	uaDarkMenuShadow      = style.BoxShadow{OffsetY: 8, Blur: 22, Color: style.RGBA(0, 0, 0, 128)}

	uaPlaceholderStyle = style.S().
				Color(uaPlaceholderInk).
				Media(uaDarkQuery, style.S().Color(uaDarkPlaceholderInk))

	uaControlBorder4     = style.BorderRounded(1, uaFieldBorder, 4)
	uaDarkControlBorder4 = style.BorderRounded(1, uaDarkFieldBorder, 4)
	uaControlBorder6     = style.BorderRounded(1, uaFieldBorder, 6)
	uaDarkControlBorder6 = style.BorderRounded(1, uaDarkFieldBorder, 6)

	uaDarkFocusRing = style.S().Outline(style.Outline{Width: 2, Offset: 1, Color: uaDarkAccent})

	uaDarkTextInputFocus = style.S().
				Border(style.BorderRounded(1, uaDarkAccent, 4)).
				Outline(style.Outline{Width: 1, Color: uaDarkAccent})
)
