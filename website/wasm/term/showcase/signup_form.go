package showcase

import (
	"strings"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:        "forms",
		Rows:        9,
		CursorBlink: true,
		Node:        SignupForm,
	})
}

type statusTone uint8

const (
	statusIdle statusTone = iota
	statusError
	statusSuccess
)

var formStyles = struct {
	input       style.Style
	checkboxRow style.Style
	actionsRow  style.Style
	section     style.Style
}{
	input: demo.Default.Input.
		Width(style.Cells(34)).
		Margin(0, 0, 1, 0),
	checkboxRow: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		Gap(0, 1).
		Margin(0, 0, 1, 0),
	actionsRow: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		AlignItems(style.AlignCenter).
		Gap(0, 2),
	section: demo.Default.SectionLabel,
}

func formStatusStyle(tone statusTone) style.Style {
	switch tone {
	case statusError:
		return demo.Default.StatusWarn
	case statusSuccess:
		return demo.Default.StatusSuccess
	default:
		return demo.Default.MutedText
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

	return term.Form(
		term.FormProps{
			OnSubmit: handleSubmit,
			Style:    demo.Default.Container,
		},
		term.Box.Style(
			formStyles.section,
			kitex.Text("FLIGHT SCHOOL  ·  ENROLL"),
		),
		term.Input(term.InputProps{
			Name:        "name",
			Placeholder: "Your name",
			Style:       formStyles.input,
		}),
		term.Label(
			term.LabelProps{Style: formStyles.checkboxRow},
			term.Checkbox(term.CheckboxProps{Name: "updates"}),
			kitex.Text("Send release notes"),
		),
		term.Box.Style(
			formStyles.actionsRow,
			term.Button(term.ButtonProps{
				Style: demo.Default.PrimaryButton,
			}, kitex.Text("Join")),
			term.Span.Style(
				formStatusStyle(tone()),
				kitex.Text(message()),
			),
		),
	)
})
