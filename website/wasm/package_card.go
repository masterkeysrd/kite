//go:build js && wasm

package main

import (
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/style"
)

var (
	packageCardStyle = style.S().
				Border(style.SingleBorder().Color(colorBorder)).
				Background(colorCardBg).
				Padding(1, 2).
				Width(style.Percent(100))

	cardHeaderRowStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				JustifyContent(style.JustifyBetween).
				Margin(0, 0, 1, 0)

	versionBadgeStyle = style.S().
				Foreground(colorSuccess).
				Bold(true)

	packageTitleStyle = style.S().
				Foreground(style.Hex("#ffffff")).
				Bold(true)

	packageDescStyle = style.S().
				Foreground(colorMuted).
				Margin(0, 0, 1, 0)

	starredButtonStyle = style.S().
				Border(style.SingleBorder().Color(colorWarn)).
				Padding(0, 2).
				Background(colorWarnBg).
				Foreground(colorWarn).
				Bold(true).
				Reverse(false).
				Hover(style.S().
					Border(style.SingleBorder().Color(colorWarn)).
					Background(style.Hex("#473717")).
					Foreground(colorWarn)).
				Active(style.S().
					Border(style.SingleBorder().Color(colorWarn)).
					Background(style.Hex("#544019")).
					Foreground(colorWarn).
					Reverse(false))

	installedButtonStyle = style.S().
				Border(style.SingleBorder().Color(colorSuccess)).
				Padding(0, 2).
				Background(colorSuccessBg).
				Foreground(colorSuccess).
				Bold(true).
				Reverse(false).
				Hover(style.S().
					Border(style.SingleBorder().Color(colorSuccess)).
					Background(style.Hex("#184539")).
					Foreground(colorSuccess)).
				Active(style.S().
					Border(style.SingleBorder().Color(colorSuccess)).
					Background(style.Hex("#1d5445")).
					Foreground(colorSuccess).
					Reverse(false))
)

var StarButton = kitex.FC("StarButton", func(_ kitex.NoProps) kitex.Node {
	starred, setStarred := kitex.UseState(false)

	count := 128
	btnStyle := buttonStyle
	if starred() {
		count = 129
		btnStyle = starredButtonStyle
	}

	return kitex.Button(kitex.ButtonProps{
		Style: btnStyle,
		OnPress: func() {
			setStarred(!starred())
		},
	}, kitex.Textf("★ %d", count))
})

var PackageCard = kitex.FC("PackageCard", func(_ kitex.NoProps) kitex.Node {
	installed, setInstalled := kitex.UseState(false)

	installLabel := "Install"
	installStyle := primaryButtonStyle
	if installed() {
		installLabel = "✓ Installed"
		installStyle = installedButtonStyle
	}

	return kitex.Box.Style(
		demoContainerStyle.
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			JustifyContent(style.JustifyCenter),
		kitex.Box.Style(
			packageCardStyle,
			kitex.Box.Style(
				cardHeaderRowStyle,
				kitex.Span.Style(sectionLabelStyle.Margin(0), kitex.Text("● REGISTRY / PACKAGE")),
				kitex.Span.Style(versionBadgeStyle, kitex.Text("v0.0.6")),
			),
			kitex.Box.Style(packageTitleStyle, kitex.Text("masterkeysrd / kite")),
			kitex.Box.Style(packageDescStyle, kitex.Text("DOM, Flexbox & Grid toolkit for Go TUIs.")),
			kitex.Box.Style(
				buttonRowStyle,
				StarButton(),
				kitex.Button(kitex.ButtonProps{
					Style: installStyle,
					OnPress: func() {
						setInstalled(!installed())
					},
				}, kitex.Text(installLabel)),
			),
		),
	)
})
