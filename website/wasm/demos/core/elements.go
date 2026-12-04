package core

import (
	"fmt"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/website/wasm/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:    "doc-elements",
		Rows:    13,
		Element: Preferences,
	})
	demo.Register(demo.Spec{
		Name:        "doc-elements-login",
		Cols:        30,
		Rows:        8,
		CursorBlink: true,
		Element:     LoginForm,
	})
	demo.Register(demo.Spec{
		Name:        "doc-elements-label",
		Cols:        28,
		Rows:        7,
		CursorBlink: true,
		Element:     AssociatedLabels,
	})
	demo.Register(demo.Spec{
		Name:    "doc-elements-dialog",
		Cols:    28,
		Rows:    7,
		Element: AboutDialog,
	})
}

func Preferences() dom.Element {
	//snippet:start doc-elements
	emailOn := false
	freq := "daily"
	reg := "eu"

	summary := element.Text("Email: off · daily · eu")
	refresh := func() {
		state := "off"
		if emailOn {
			state = "on"
		}
		summary.SetData(fmt.Sprintf("Email: %s · %s · %s", state, freq, reg))
	}

	root := element.Box(
		element.Label(
			element.Checkbox(false).OnChange(func(on bool) {
				emailOn = on
				refresh()
			}),
			" Email notifications",
		),
		element.RadioGroup(
			element.Label(element.Radio("daily"), " Daily"),
			element.Label(element.Radio("weekly"), " Weekly"),
		).DefaultValue("daily").OnChange(func(v string) {
			freq = v
			refresh()
		}),
		element.Label(
			"Region: ",
			element.Select(
				element.Option("Europe", "eu"),
				element.Option("North America", "na"),
			).OnChange(func(v string) {
				reg = v
				refresh()
			}),
		),
		element.Box(summary).Style(demo.Default.MutedText),
	).Style(demo.Default.Column())
	//snippet:end

	return root
}

func LoginForm() dom.Element {
	//snippet:start doc-elements-login
	status := element.Text("Enter a password")
	feedback := element.Box(status).Style(demo.Default.MutedText)

	password := element.Input("").
		WithName("password").
		WithPassword(true).
		WithPlaceholder("Enter password").
		Style(demo.Default.Input.Width(style.Cells(22)))

	submit := element.Button("Sign in").
		Style(demo.Default.PrimaryButton).
		Disabled(true)

	password.OnChange(func(value string) {
		empty := value == ""
		submit.Disabled(empty)
		if empty {
			status.SetData("Enter a password")
			feedback.Style(demo.Default.MutedText)
			return
		}
		status.SetData("Ready to sign in")
		feedback.Style(style.S().Foreground(demo.Default.Colors.Accent))
	})

	field := element.Box(element.Span("Password"), element.Br(), password)
	login := element.Form(field, submit, feedback).WithID("login")
	login.Style(demo.Default.Column())
	login.AddEventListener(event.EventSubmit, func(event.Event) {
		if !submit.IsDisabled() {
			status.SetData("✓ Signed in")
			feedback.Style(demo.Default.StatusSuccess)
		}
	})
	//snippet:end

	return login
}

func AssociatedLabels() dom.Element {
	//snippet:start doc-elements-label
	form := element.Box(
		element.Label(element.Checkbox(false), " Send release notes"),
		element.Label("Your name").For("name"),
		element.Input("").
			WithID("name").
			WithPlaceholder("Type here").
			Style(demo.Default.Input),
	)
	//snippet:end

	return form.Style(demo.Default.Column())
}

func AboutDialog() dom.Element {
	//snippet:start doc-elements-dialog
	open := element.Button("About").Style(demo.Default.Button)
	root := element.Box(open).Style(demo.Default.Column())
	closeButton := element.Button("Close").Style(demo.Default.PrimaryButton)

	panel := element.Box(
		element.Box("Release monitor"),
		closeButton,
	).Style(
		style.S().
			Background(demo.Default.Colors.CardBg).
			Padding(1, 2),
	)

	dialog := element.Dialog(panel).Style(
		style.S().Background(demo.Default.Colors.CanvasBg),
	)

	open.OnPress(func() { root.AddChild(dialog) })
	closeButton.OnPress(func() { root.RemoveChild(dialog) })
	//snippet:end

	return root
}
