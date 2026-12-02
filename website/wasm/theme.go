//go:build js && wasm

package main

import "github.com/masterkeysrd/kite/style"

var (
	colorCanvasBg   = style.Hex("#0b1120")
	colorCardBg     = style.Hex("#111a2e")
	colorSurfaceBg  = style.Hex("#17233b")
	colorBorder     = style.Hex("#334866")
	colorText       = style.Hex("#e2e8f0")
	colorMuted      = style.Hex("#8ca0ba")
	colorAccent     = style.Hex("#38bdf8")
	colorAccentSoft = style.Hex("#16354d")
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
			Gap(0, 1)

	buttonHoverStyle = style.S().
				Border(style.SingleBorder().Color(colorAccent)).
				Background(colorAccentSoft).
				Foreground(style.Hex("#ffffff"))

	buttonStyle = style.S().
			Border(style.SingleBorder().Color(colorBorder)).
			Padding(0, 2).
			Background(colorSurfaceBg).
			Foreground(colorText).
			Reverse(false).
			Hover(buttonHoverStyle).
			Focus(buttonHoverStyle).
			Active(style.S().
				Border(style.SingleBorder().Color(colorAccent)).
				Background(style.Hex("#1e4361")).
				Reverse(false))

	activeButtonStyle = style.S().
				Border(style.SingleBorder().Color(colorAccent)).
				Padding(0, 2).
				Background(colorAccentSoft).
				Foreground(style.Hex("#ffffff")).
				Bold(true).
				Reverse(false).
				Hover(buttonHoverStyle).
				Focus(buttonHoverStyle).
				Active(style.S().
					Border(style.SingleBorder().Color(colorAccent)).
					Background(style.Hex("#1e4361")).
					Reverse(false))

	primaryButtonStyle = style.S().
				Border(style.SingleBorder().Color(colorAccent)).
				Padding(0, 2).
				Background(style.Hex("#0e4a6b")).
				Foreground(style.Hex("#ffffff")).
				Bold(true).
				Reverse(false).
				Hover(style.S().
					Border(style.SingleBorder().Color(style.Hex("#7dd3fc"))).
					Background(style.Hex("#0284c7"))).
				Focus(style.S().
					Border(style.SingleBorder().Color(style.Hex("#7dd3fc"))).
					Background(style.Hex("#0284c7"))).
				Active(style.S().
					Border(style.SingleBorder().Color(style.Hex("#7dd3fc"))).
					Background(style.Hex("#0369a1")).
					Reverse(false))
)
