//go:build js && wasm

package main

import (
	"strings"

	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/style"
)

type statusTone uint8

const (
	statusIdle statusTone = iota
	statusError
	statusSuccess
)

var (
	formInputStyle = style.S().
			Width(style.Cells(34)).
			Border(style.SingleBorder().Color(colorBorder)).
			Background(colorCardBg).
			Foreground(colorText).
			Margin(0, 0, 1, 0).
			Focus(style.S().
				Border(style.SingleBorder().Color(colorAccent)))

	checkboxRowStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				Gap(0, 1).
				Margin(0, 0, 1, 0)

	formActionsRowStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexRow).
				AlignItems(style.AlignCenter).
				Gap(0, 2)
)

func formStatusStyle(tone statusTone) style.Style {
	switch tone {
	case statusError:
		return style.S().Foreground(colorWarn).Bold(true)
	case statusSuccess:
		return style.S().Foreground(colorSuccess).Bold(true)
	default:
		return mutedTextStyle
	}
}

var SignupForm = kitex.FC("SignupForm", func(_ kitex.NoProps) kitex.Node {
	message, setMessage := kitex.UseState("Ready to enroll.")
	tone, setTone := kitex.UseState(statusIdle)

	handleSubmit := func(fields map[string]any) {
		rawName, _ := fields["name"].(string)
		name := strings.TrimSpace(rawName)
		if name == "" {
			setTone(statusError)
			setMessage("Please enter your name first.")
			return
		}

		setTone(statusSuccess)
		if fields["updates"] == true {
			setMessage("✓ Welcome, " + name + "! Notes enabled.")
			return
		}
		setMessage("✓ Welcome, " + name + "!")
	}

	return kitex.Form(
		kitex.FormProps{
			OnSubmit: handleSubmit,
			Style:    demoContainerStyle,
		},
		kitex.Box.Style(sectionLabelStyle, kitex.Text("FLIGHT SCHOOL  ·  ENROLL")),
		kitex.Input(kitex.InputProps{
			Name:        "name",
			Placeholder: "Your name",
			Style:       formInputStyle,
		}),
		kitex.Label(kitex.LabelProps{Style: checkboxRowStyle},
			kitex.Checkbox(kitex.CheckboxProps{Name: "updates"}),
			kitex.Text("Send release notes"),
		),
		kitex.Box.Style(
			formActionsRowStyle,
			kitex.Button(kitex.ButtonProps{
				Style: primaryButtonStyle,
			}, kitex.Text("Join")),
			kitex.Span.Style(formStatusStyle(tone()), kitex.Text(message())),
		),
	)
})
