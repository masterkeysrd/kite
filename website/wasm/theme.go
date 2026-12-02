//go:build js && wasm

package main

import (
	"image/color"

	"github.com/masterkeysrd/kite/style"
)

func selectedButtonStyle(accent, background, hover, pressed color.Color) style.Style {
	tone := style.S().Foreground(accent).Bold(true).Reverse(false)
	return tone.Background(background).
		Border(style.EmptyBorder()).
		Padding(0, 1).
		Hover(tone.Background(hover)).
		Focus(tone.Background(hover)).
		Active(tone.Background(pressed))
}

var (
	colorCanvasBg   = style.Hex("#0b1120")
	colorCardBg     = style.Hex("#111a2e")
	colorSurfaceBg  = style.Hex("#182235")
	colorBorder     = style.Hex("#334866")
	colorText       = style.Hex("#e2e8f0")
	colorMuted      = style.Hex("#8ca0ba")
	colorAccent     = style.Hex("#38bdf8")
	colorAccentSoft = style.Hex("#163a59")
	colorSuccess    = style.Hex("#34d399")
	colorSuccessBg  = style.Hex("#12352c")
	colorWarn       = style.Hex("#fbbf24")
	colorWarnBg     = style.Hex("#362b14")
)

var (
	demoContainerStyle = style.S().
				Width(style.Percent(100)).
				Height(style.Percent(100)).
				Padding(1, 2).
				Background(colorCanvasBg).
				Foreground(colorText)

	sectionLabelStyle = style.S().
				Foreground(colorAccent).
				Bold(true).
				Margin(0, 0, 1, 0)

	mutedTextStyle = style.S().
			Foreground(colorMuted)

	buttonRowStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			Gap(0, 1)

	buttonHoverStyle = style.S().
				Background(style.Hex("#24324d")).
				Foreground(style.Hex("#f8fafc")).
				Bold(true).
				Reverse(false)

	buttonPressedStyle = style.S().
				Background(colorAccentSoft).
				Foreground(colorAccent).
				Bold(true).
				Reverse(false)

	buttonStyle = style.S().
			Border(style.EmptyBorder()).
			Padding(0, 1).
			Background(colorSurfaceBg).
			Foreground(colorText).
			Reverse(false).
			Hover(buttonHoverStyle).
			Focus(buttonHoverStyle).
			Active(buttonPressedStyle)

	activeButtonStyle = selectedButtonStyle(
		colorAccent, colorAccentSoft, style.Hex("#1c486e"), style.Hex("#122f49"),
	)

	primaryTone        = style.S().Bold(true).Reverse(false)
	primaryHover       = primaryTone.Background(style.Hex("#1a476d")).Foreground(style.Hex("#ffffff"))
	primaryFocus       = primaryHover.Foreground(colorAccent)
	primaryActive      = primaryFocus.Background(style.Hex("#0e283e"))
	primaryButtonStyle = style.S().
				Border(style.EmptyBorder()).
				Padding(0, 1).
				Background(style.Hex("#133450")).
				Foreground(style.Hex("#f8fafc")).
				Bold(true).
				Reverse(false).
				Hover(primaryHover).
				Focus(primaryFocus).
				Active(primaryActive)

	inputStyle = style.S().
			Border(style.EmptyBorder()).Padding(0, 1).
			Background(style.Hex("#1e293b")).Foreground(colorText).
			Focus(style.S().Background(style.Hex("#25354f")).Foreground(style.Hex("#ffffff")))
)
