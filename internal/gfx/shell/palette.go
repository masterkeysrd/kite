package shell

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

// Palette holds the geometry and ink tokens of Kite's built-in menu look. It
// is derived from the theme and the platform [platform.Traits], never from
// the operating system name.
type Palette struct {
	BarBg              style.Color
	BarBorder          style.Color
	PopupBg            style.Color
	PopupBorder        style.Border
	MinWidth           float32
	PopupPad           float32
	ItemGap            float32
	RowPadV            float32
	RowPadLeft         float32
	RowPadRight        float32
	RowRadius          float32
	FontSize           float32
	IconSize           float32
	LeftGap            float32
	SepMarginV         float32
	SepMarginH         float32
	SubmenuOverlap     float32
	ChevronInk         style.Color
	ThinChevron        bool
	CheckBox           bool
	CheckAccent        style.Color
	CheckEmptyBorder   style.Color
	SeparateChevronCol bool
	Shadow             style.BoxShadow
	Text               style.Color
	HoverStyle         style.Style
	FocusStyle         style.Style
	DisabledInk        style.Color
	Disabled           style.Style
	ShortcutInk        style.Color
	DividerBg          style.Color
}

// PaletteFor returns the palette for the platform look in tr.
func PaletteFor(tr platform.Traits, th theme.Theme, backdropActive bool) Palette {
	return PaletteForLook(tr.MenuOverlay, th, backdropActive)
}

// PaletteForLook returns the palette of one visual family for th.
func PaletteForLook(
	look platform.MenuOverlayLook,
	th theme.Theme,
	backdropActive bool,
) Palette {
	dark := th.Scheme == event.ColorSchemeDark
	isMacOS := look == platform.MenuOverlayMacOS
	isWindows := look == platform.MenuOverlayWindows
	isKDE := look == platform.MenuOverlayKDE

	var minWidth, cornerRadius, popupPad, itemGap float32
	var rowPadV, rowPadLeft, rowPadRight, rowRadius float32
	var fontSize, iconSize, leftGap, sepMarginV, sepMarginH float32
	switch {
	case isMacOS:
		minWidth = 220
		cornerRadius = 13
		popupPad = 5
		itemGap = 0
		rowPadV, rowPadLeft, rowPadRight = 4, 6, 10
		rowRadius = 8
		fontSize = 13
		iconSize = 14
		leftGap = 5
		sepMarginV, sepMarginH = 4, 10
	case isWindows:
		// WinUI 3 MenuFlyout (Windows 11 Fluent 2) geometry.
		minWidth = 220
		cornerRadius = 8
		popupPad = 4
		itemGap = 2
		rowPadV, rowPadLeft, rowPadRight = 6, 10, 11
		rowRadius = 4
		fontSize = 14
		iconSize = 16
		leftGap = 10
		sepMarginV, sepMarginH = 4, 0
	case isKDE:
		// KDE Plasma 6 Breeze QMenu geometry.
		minWidth = 220
		cornerRadius = 6
		popupPad = 4
		itemGap = 1
		rowPadV, rowPadLeft, rowPadRight = 4, 8, 10
		rowRadius = 4
		fontSize = 13
		iconSize = 16
		leftGap = 8
		sepMarginV, sepMarginH = 4, 4
	default:
		// GNOME Adwaita GtkPopoverMenu (and generic Linux/WASM) geometry.
		minWidth = 260
		cornerRadius = 12
		popupPad = 6
		itemGap = 2
		rowPadV, rowPadLeft, rowPadRight = 5, 8, 10
		rowRadius = 6
		fontSize = 13.5
		iconSize = 16
		leftGap = 8
		sepMarginV, sepMarginH = 4, 0
	}

	var barBg, barBorder, popupBg, popupBorderColor style.Color
	var text, shortcutInk, disabledInk, dividerBg style.Color
	var shadow style.BoxShadow
	if dark {
		switch {
		case isWindows:
			barBg = style.Hex("#1f1f22")
			barBorder = style.RGBA(255, 255, 255, 26)
			popupBg = style.Hex("#2c2c2c")
			popupBorderColor = style.RGBA(255, 255, 255, 31)
			text = style.White
			shortcutInk = style.RGBA(255, 255, 255, 155) // WinUI TextFillColorSecondary (~61%)
			disabledInk = style.RGBA(255, 255, 255, 92)  // WinUI TextFillColorDisabled (~36%)
			dividerBg = style.RGBA(255, 255, 255, 21)    // WinUI DividerStrokeColorDefault (~8.4%)
		case isKDE:
			barBg = style.Hex("#232629")
			barBorder = style.RGBA(255, 255, 255, 26)
			popupBg = style.Hex("#1b1e20")
			popupBorderColor = style.RGBA(255, 255, 255, 41)
			text = style.Hex("#eff0f1")
			shortcutInk = style.Hex("#9da5ad")
			disabledInk = style.Hex("#6e767d")
			dividerBg = style.RGBA(255, 255, 255, 30)
		case isMacOS:
			barBg = style.Hex("#1f1f22")
			barBorder = style.RGBA(255, 255, 255, 26)
			popupBg = style.Hex("#262629")
			popupBorderColor = style.RGBA(255, 255, 255, 31)
			text = style.Hex("#f3f4f6")
			shortcutInk = style.Hex("#9ca3af")
			disabledInk = style.Hex("#6b7280")
			dividerBg = style.RGBA(255, 255, 255, 26)
		default:
			// GNOME Adwaita Dark
			barBg = style.Hex("#242424")
			barBorder = style.RGBA(255, 255, 255, 22)
			popupBg = style.Hex("#363636")
			popupBorderColor = style.RGBA(255, 255, 255, 31)
			text = style.White
			shortcutInk = style.RGBA(255, 255, 255, 140)
			disabledInk = style.RGBA(255, 255, 255, 97)
			dividerBg = style.RGBA(255, 255, 255, 26)
		}
		shadow = style.BoxShadow{OffsetY: 8, Blur: 22, Color: style.RGBA(0, 0, 0, 140)}
		if backdropActive {
			barBg = style.Transparent
			switch {
			case isMacOS:
				// Subtle dark tint matching macOS NSMenu over NSGlassEffectView.
				popupBg = style.RGBA(28, 28, 32, 28)
			case isWindows:
				// Windows 11 DWMSBT_TRANSIENTWINDOW (Desktop Acrylic) provides its own
				// tint and luminosity layer; keep the client surface clear so Acrylic shines.
				popupBg = style.Transparent
			case isKDE:
				// KDE Breeze QMenu surfaces are opaque rather than blurred.
				popupBg = style.Hex("#1b1e20")
			default:
				popupBg = style.RGBA(48, 48, 48, 178)
			}
			popupBorderColor = style.RGBA(255, 255, 255, 41)
		}
	} else {
		switch {
		case isWindows:
			barBg = style.Hex("#f3f3f3")
			barBorder = style.RGBA(0, 0, 0, 20)
			popupBg = style.Hex("#f7f7f7")
			popupBorderColor = style.RGBA(0, 0, 0, 20) // WinUI CardStrokeColorDefault
			text = style.RGBA(0, 0, 0, 228)            // WinUI TextFillColorPrimary (~89.5%)
			shortcutInk = style.RGBA(0, 0, 0, 155)     // WinUI TextFillColorSecondary (~61%)
			disabledInk = style.RGBA(0, 0, 0, 92)      // WinUI TextFillColorDisabled (~36%)
			dividerBg = style.RGBA(0, 0, 0, 18)        // WinUI DividerStrokeColorDefault
			shadow = style.BoxShadow{OffsetY: 8, Blur: 16, Color: style.RGBA(0, 0, 0, 36)}
		case isKDE:
			barBg = style.Hex("#eff0f1")
			barBorder = style.RGBA(0, 0, 0, 24)
			popupBg = style.Hex("#fcfcfc")
			popupBorderColor = style.RGBA(0, 0, 0, 41)
			text = style.Hex("#232629")
			shortcutInk = style.Hex("#6e767d")
			disabledInk = style.Hex("#95a5a6")
			dividerBg = style.RGBA(0, 0, 0, 26)
			shadow = style.BoxShadow{OffsetY: 8, Blur: 20, Color: style.RGBA(0, 0, 0, 48)}
		case isMacOS:
			barBg = style.Hex("#f6f6f7")
			barBorder = style.RGBA(0, 0, 0, 20)
			popupBg = style.White
			popupBorderColor = style.RGBA(0, 0, 0, 26)
			text = style.Hex("#111827")
			shortcutInk = style.Hex("#6b7280")
			disabledInk = style.Hex("#9ca3af")
			dividerBg = style.RGBA(0, 0, 0, 20)
			shadow = style.BoxShadow{OffsetY: 8, Blur: 22, Color: style.RGBA(0, 0, 0, 48)}
		default:
			// GNOME Adwaita Light
			barBg = style.Hex("#fafafa")
			barBorder = style.RGBA(0, 0, 0, 20)
			popupBg = style.White
			popupBorderColor = style.RGBA(0, 0, 0, 28)
			text = style.RGBA(0, 0, 0, 217)
			shortcutInk = style.RGBA(0, 0, 0, 128)
			disabledInk = style.RGBA(0, 0, 0, 90)
			dividerBg = style.RGBA(0, 0, 0, 23)
			shadow = style.BoxShadow{OffsetY: 8, Blur: 22, Color: style.RGBA(0, 0, 0, 44)}
		}
		if backdropActive {
			barBg = style.Transparent
			switch {
			case isMacOS:
				popupBg = style.RGBA(255, 255, 255, 24)
			case isWindows:
				popupBg = style.Transparent
			case isKDE:
				popupBg = style.Hex("#fcfcfc")
			default:
				popupBg = style.RGBA(255, 255, 255, 195)
			}
			popupBorderColor = style.RGBA(0, 0, 0, 26)
		}
	}

	chevronInk := text
	var thinChevron, checkBox, separateChevronCol bool
	var checkAccent, checkEmptyBorder style.Color
	var hoverStyle, focusStyle style.Style
	switch {
	case isMacOS:
		accent := style.ColorFromStd(th.Accent)
		if !th.HasAccent() {
			accent = style.Hex("#007aff")
		}
		hoverStyle = style.S().Background(accent).Color(style.White)
		focusStyle = style.S().Background(accent).Color(style.White)
	case isWindows:
		chevronInk = shortcutInk
		thinChevron = true
		if dark {
			// WinUI 3 SubtleFillColorSecondary / Tertiary
			hoverStyle = style.S().Background(style.RGBA(255, 255, 255, 16))
			focusStyle = style.S().Background(style.RGBA(255, 255, 255, 24))
		} else {
			hoverStyle = style.S().Background(style.RGBA(0, 0, 0, 10))
			focusStyle = style.S().Background(style.RGBA(0, 0, 0, 16))
		}
	case isKDE:
		// KDE Breeze translucent accent fill + 1px accent outline + checkbox indicator.
		accent := style.ColorFromStd(th.Accent)
		if !th.HasAccent() {
			accent = style.Hex("#3daee9")
		}
		checkBox = true
		separateChevronCol = true
		checkAccent = accent
		if dark {
			checkEmptyBorder = style.RGBA(255, 255, 255, 64)
		} else {
			checkEmptyBorder = style.RGBA(0, 0, 0, 72)
		}
		fillA := uint8(46)
		focusA := uint8(68)
		if dark {
			fillA = 58
			focusA = 84
		}
		hoverStyle = style.S().
			Background(style.RGBA(accent.R, accent.G, accent.B, fillA)).
			Border(style.BorderRounded(1, accent, rowRadius))
		focusStyle = style.S().
			Background(style.RGBA(accent.R, accent.G, accent.B, focusA)).
			Border(style.BorderRounded(1, accent, rowRadius))
	default:
		// GNOME Adwaita subtle neutral hover pill and thin muted submenu chevron.
		chevronInk = shortcutInk
		thinChevron = true
		if dark {
			hoverStyle = style.S().Background(style.RGBA(255, 255, 255, 20))
			focusStyle = style.S().Background(style.RGBA(255, 255, 255, 33))
		} else {
			hoverStyle = style.S().Background(style.RGBA(0, 0, 0, 15))
			focusStyle = style.S().Background(style.RGBA(0, 0, 0, 26))
		}
	}

	popupBorder := style.BorderRounded(1, popupBorderColor, cornerRadius)
	if backdropActive && (isMacOS || isWindows) {
		// macOS NSGlassEffectView and Windows 11 DWMWCP_ROUND already render the
		// OS's native rounded hairline rim; avoid drawing a duplicate inner stroke.
		popupBorder = style.BorderRounded(0, style.Transparent, cornerRadius)
	}

	return Palette{
		BarBg:              barBg,
		BarBorder:          barBorder,
		PopupBg:            popupBg,
		PopupBorder:        popupBorder,
		MinWidth:           minWidth,
		PopupPad:           popupPad,
		ItemGap:            itemGap,
		RowPadV:            rowPadV,
		RowPadLeft:         rowPadLeft,
		RowPadRight:        rowPadRight,
		RowRadius:          rowRadius,
		FontSize:           fontSize,
		IconSize:           iconSize,
		LeftGap:            leftGap,
		SepMarginV:         sepMarginV,
		SepMarginH:         sepMarginH,
		ChevronInk:         chevronInk,
		ThinChevron:        thinChevron,
		CheckBox:           checkBox,
		CheckAccent:        checkAccent,
		CheckEmptyBorder:   checkEmptyBorder,
		SeparateChevronCol: separateChevronCol,
		Shadow:             shadow,
		Text:               text,
		HoverStyle:         hoverStyle,
		FocusStyle:         focusStyle,
		DisabledInk:        disabledInk,
		Disabled: style.S().
			Color(disabledInk).
			Background(style.Transparent).
			Border(style.BorderRounded(1, style.Transparent, rowRadius)).
			Cursor(style.CursorDefault),
		ShortcutInk: shortcutInk,
		DividerBg:   dividerBg,

		SubmenuOverlap: 2,
	}
}
