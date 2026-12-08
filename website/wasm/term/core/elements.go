package core

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:    "doc-elements",
		Rows:    13,
		Element: Preferences,
	})
	demo.Register(demo.Spec{
		Name:        "doc-elements-login",
		Cols:        34,
		Rows:        9,
		CursorBlink: true,
		Node:        func() kitex.Node { return LoginForm() },
	})
	demo.Register(demo.Spec{
		Name: "doc-elements-button",
		Cols: 34,
		Rows: 6,
		Node: func() kitex.Node { return ButtonDemo() },
	})
	demo.Register(demo.Spec{
		Name:        "doc-elements-input",
		Cols:        36,
		Rows:        6,
		CursorBlink: true,
		Node:        func() kitex.Node { return InputDemo() },
	})
	demo.Register(demo.Spec{
		Name:        "doc-elements-textarea",
		Cols:        36,
		Rows:        9,
		CursorBlink: true,
		Node:        func() kitex.Node { return TextAreaDemo() },
	})
	demo.Register(demo.Spec{
		Name: "doc-elements-checkbox",
		Cols: 34,
		Rows: 6,
		Node: func() kitex.Node { return CheckboxDemo() },
	})
	demo.Register(demo.Spec{
		Name: "doc-elements-radio",
		Cols: 34,
		Rows: 8,
		Node: func() kitex.Node { return RadioDemo() },
	})
	demo.Register(demo.Spec{
		Name: "doc-elements-select",
		Cols: 36,
		Rows: 10,
		Node: func() kitex.Node { return SelectDemo() },
	})
	demo.Register(demo.Spec{
		Name:        "doc-elements-label",
		Cols:        34,
		Rows:        8,
		CursorBlink: true,
		Node:        func() kitex.Node { return LabelDemo() },
	})
	demo.Register(demo.Spec{
		Name:        "doc-elements-form",
		Cols:        38,
		Rows:        10,
		CursorBlink: true,
		Node:        func() kitex.Node { return FormDemo() },
	})
	demo.Register(demo.Spec{
		Name: "doc-elements-lists",
		Cols: 34,
		Rows: 10,
		Node: func() kitex.Node { return ListsDemo() },
	})
	demo.Register(demo.Spec{
		Name: "doc-elements-table",
		Cols: 34,
		Rows: 12,
		Node: func() kitex.Node { return TableDemo() },
	})
	demo.Register(demo.Spec{
		Name: "doc-elements-overlay",
		Cols: 42,
		Rows: 7,
		Node: func() kitex.Node { return OverlayDemo() },
	})
	demo.Register(demo.Spec{
		Name: "doc-elements-dialog",
		Cols: 34,
		Rows: 9,
		Node: func() kitex.Node { return DialogDemo() },
	})
}

var elemStyles = func() struct {
	Container  style.Style
	Column     style.Style
	Stack      style.Style
	Row        style.Style
	Group      style.Style
	Primary    style.Style
	Button     style.Style
	Input      style.Style
	TextArea   style.Style
	Select     style.Style
	Muted      style.Style
	Accent     style.Style
	HeaderCell style.Style
	Cell       style.Style
	Hint       style.Style
	Panel      style.Style
	Backdrop   style.Style
} {
	c := demo.Default.Colors
	disabled := style.S().
		Background(c.Surface).
		Foreground(c.Muted).
		Bold(false)

	return struct {
		Container  style.Style
		Column     style.Style
		Stack      style.Style
		Row        style.Style
		Group      style.Style
		Primary    style.Style
		Button     style.Style
		Input      style.Style
		TextArea   style.Style
		Select     style.Style
		Muted      style.Style
		Accent     style.Style
		HeaderCell style.Style
		Cell       style.Style
		Hint       style.Style
		Panel      style.Style
		Backdrop   style.Style
	}{
		Container: demo.Default.Container,
		Column:    demo.Default.Column(),
		Stack: demo.Default.Container.
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Gap(1, 0),
		Row: demo.Default.ButtonRow,
		Group: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignStart),
		Primary:  demo.Default.PrimaryButton.Disabled(disabled),
		Button:   demo.Default.Button.Disabled(disabled),
		Input:    demo.Default.Input.Width(style.Cells(24)),
		TextArea: demo.Default.Input.Width(style.Cells(28)).Height(style.Cells(4)),
		Select: style.S().
			Width(style.Cells(22)).
			Border(style.SingleBorder().Color(c.Border)).
			Background(c.CardBg).
			Foreground(c.Text).
			PaddingHorizontal(1),
		Muted:  demo.Default.MutedText,
		Accent: style.S().Foreground(c.Accent).Bold(true),
		HeaderCell: style.S().
			Border(style.SingleBorder().Color(c.Border)).
			Background(c.AccentSoft).
			Foreground(c.Text).
			Bold(true).
			Padding(0, 1),
		Cell: style.S().
			Border(style.SingleBorder().Color(c.Border)).
			Background(c.CardBg).
			Foreground(c.Text).
			Padding(0, 1),
		Hint: style.S().
			Border(style.RoundedBorder().Color(c.Accent)).
			Background(c.CardBg).
			Foreground(c.Text).
			Padding(0, 1),
		Panel: style.S().
			Border(style.RoundedBorder().Color(c.Border)).
			Background(c.CardBg).
			Foreground(c.Text).
			Padding(1, 2).
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignStart).
			Gap(1, 0),
		Backdrop: style.S().Background(c.CanvasBg),
	}
}()

func Preferences() dom.Element {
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

	return root
}

//snippet:start doc-elements-login-reactive
var LoginForm = kitex.FC("LoginForm", func(_ kitex.NoProps) kitex.Node {
	pw, setPw := kitex.UseState("")
	status, setStatus := kitex.UseState("Enter a password")

	handleEdit := func(v string) {
		setPw(v)
		if v == "" {
			setStatus("Enter a password")
			return
		}
		setStatus("Ready to sign in")
	}
	handleSubmit := func(map[string]any) {
		if pw() != "" {
			setStatus("Signed in")
		}
	}

	return term.Form(term.FormProps{
		ID:       "login",
		Style:    elemStyles.Column,
		OnSubmit: handleSubmit,
	},
		term.Box(term.BoxProps{},
			term.Span(term.SpanProps{}, kitex.Text("Password")),
			term.Br(term.BrProps{}),
			term.Input(term.InputProps{
				Name:          "password",
				Password:      true,
				Placeholder:   "Enter password",
				Style:         elemStyles.Input,
				OnValueChange: handleEdit,
			}),
		),
		term.Button(term.ButtonProps{
			Disabled: pw() == "",
			Style:    elemStyles.Primary,
		}, kitex.Text("Sign in")),
		term.Box.Style(elemStyles.Muted, kitex.Text(status())),
	)
})

//snippet:end

//snippet:start doc-elements-login-imperative
func LoginFormElement() dom.Element {
	var (
		pw     *element.InputElement
		submit *element.ButtonElement
		status *element.BoxElement
	)

	form := element.Form(elemStyles.Column,
		element.Box(
			element.Span("Password"),
			element.Br(),
			element.Input("").
				WithName("password").
				WithPassword(true).
				WithPlaceholder("Enter password").
				Style(elemStyles.Input).
				Ref(&pw),
		),
		element.Button(elemStyles.Primary, "Sign in").
			Disabled(true).
			Ref(&submit),
		element.Box(elemStyles.Muted, "Enter a password").
			Ref(&status),
	).WithID("login")

	pw.OnChange(func(v string) {
		submit.SetDisabled(v == "")
		if v == "" {
			status.SetText("Enter a password")
			return
		}
		status.SetText("Ready to sign in")
	})

	form.OnEvent(event.EventSubmit, func(event.Event) {
		if !submit.IsDisabled() {
			status.SetText("Signed in")
		}
	})

	return form
}

//snippet:end

//snippet:start doc-elements-button-reactive
var ButtonDemo = kitex.FC("ButtonDemo", func(_ kitex.NoProps) kitex.Node {
	count, setCount := kitex.UseState(0)
	locked, setLocked := kitex.UseState(false)

	label := "Disable"
	if locked() {
		label = "Enable"
	}

	handleDeploy := func() {
		setCount.Update(func(n int) int { return n + 1 })
	}
	handleToggle := func() {
		setLocked.Update(func(v bool) bool { return !v })
	}

	return term.Box.Style(elemStyles.Column,
		term.Box.Style(elemStyles.Row,
			term.Button(term.ButtonProps{
				Disabled: locked(),
				Style:    elemStyles.Primary,
				OnPress:  handleDeploy,
			}, kitex.Text("Deploy")),
			term.Button(term.ButtonProps{
				Style:   elemStyles.Button,
				OnPress: handleToggle,
			}, kitex.Text(label)),
		),
		term.Box.Style(elemStyles.Muted,
			kitex.Textf("Pressed %d times", count()),
		),
	)
})

//snippet:end

//snippet:start doc-elements-button-imperative
func ButtonDemoElement() dom.Element {
	var (
		deploy *element.ButtonElement
		toggle *element.ButtonElement
		status *element.BoxElement
	)

	root := element.Box(elemStyles.Column,
		element.Box(elemStyles.Row,
			element.Button(elemStyles.Primary, "Deploy").
				Ref(&deploy),
			element.Button(elemStyles.Button, "Disable").
				Ref(&toggle),
		),
		element.Box(elemStyles.Muted, "Pressed 0 times").
			Ref(&status),
	)

	count := 0
	deploy.OnPress(func() {
		count++
		status.SetTextf("Pressed %d times", count)
	})

	toggle.OnPress(func() {
		locked := !deploy.IsDisabled()
		deploy.SetDisabled(locked)
		if locked {
			toggle.SetText("Enable")
		} else {
			toggle.SetText("Disable")
		}
	})

	return root
}

//snippet:end

//snippet:start doc-elements-input-reactive
var InputDemo = kitex.FC("InputDemo", func(_ kitex.NoProps) kitex.Node {
	name, setName := kitex.UseState("")

	status := "0 chars"
	if n := utf8.RuneCountInString(name()); n > 0 {
		status = fmt.Sprintf("%s (%d chars)", name(), n)
	}

	return term.Box.Style(elemStyles.Column,
		term.Input(term.InputProps{
			Placeholder:   "Branch name",
			Style:         elemStyles.Input,
			OnValueChange: setName,
		}),
		term.Box.Style(elemStyles.Muted, kitex.Text(status)),
	)
})

//snippet:end

//snippet:start doc-elements-input-imperative
func InputDemoElement() dom.Element {
	var (
		input  *element.InputElement
		status *element.BoxElement
	)

	root := element.Box(elemStyles.Column,
		element.Input("").
			WithPlaceholder("Branch name").
			Style(elemStyles.Input).
			Ref(&input),
		element.Box(elemStyles.Muted, "0 chars").
			Ref(&status),
	)

	input.OnChange(func(v string) {
		n := utf8.RuneCountInString(v)
		if n == 0 {
			status.SetText("0 chars")
			return
		}
		status.SetTextf("%s (%d chars)", v, n)
	})

	return root
}

//snippet:end

//snippet:start doc-elements-textarea-reactive
var TextAreaDemo = kitex.FC("TextAreaDemo", func(_ kitex.NoProps) kitex.Node {
	notes, setNotes := kitex.UseState("Fix build\nAdd tests")

	lines := 0
	if notes() != "" {
		lines = strings.Count(notes(), "\n") + 1
	}

	return term.Box.Style(elemStyles.Column,
		term.TextArea(term.TextAreaProps{
			Value:         notes(),
			Placeholder:   "Release notes",
			Style:         elemStyles.TextArea,
			OnValueChange: setNotes,
		}),
		term.Box.Style(elemStyles.Muted,
			kitex.Textf("Lines: %d", lines),
		),
	)
})

//snippet:end

//snippet:start doc-elements-textarea-imperative
func TextAreaDemoElement() dom.Element {
	var (
		notes  *element.TextAreaElement
		status *element.BoxElement
	)

	root := element.Box(elemStyles.Column,
		element.TextArea("Fix build\nAdd tests").
			WithPlaceholder("Release notes").
			Style(elemStyles.TextArea).
			Ref(&notes),
		element.Box(elemStyles.Muted, "Lines: 2").
			Ref(&status),
	)

	notes.OnChange(func(v string) {
		lines := 0
		if v != "" {
			lines = strings.Count(v, "\n") + 1
		}
		status.SetTextf("Lines: %d", lines)
	})

	return root
}

//snippet:end

//snippet:start doc-elements-checkbox-reactive
var CheckboxDemo = kitex.FC("CheckboxDemo", func(_ kitex.NoProps) kitex.Node {
	enabled, setEnabled := kitex.UseState(false)

	state := "Off"
	if enabled() {
		state = "On"
	}

	return term.Box.Style(elemStyles.Column,
		term.Label(term.LabelProps{},
			term.Checkbox(term.CheckboxProps{
				Checked:         enabled(),
				OnCheckedChange: setEnabled,
			}),
			kitex.Text(" Email alerts"),
		),
		term.Box.Style(elemStyles.Muted,
			kitex.Textf("Notifications: %s", state),
		),
	)
})

//snippet:end

//snippet:start doc-elements-checkbox-imperative
func CheckboxDemoElement() dom.Element {
	var (
		alerts *element.CheckboxElement
		status *element.BoxElement
	)

	root := element.Box(elemStyles.Column,
		element.Label(
			element.Checkbox(false).
				Ref(&alerts),
			" Email alerts",
		),
		element.Box(elemStyles.Muted, "Notifications: Off").
			Ref(&status),
	)

	alerts.OnChange(func(on bool) {
		if on {
			status.SetText("Notifications: On")
			return
		}
		status.SetText("Notifications: Off")
	})

	return root
}

//snippet:end

//snippet:start doc-elements-radio-reactive
var RadioDemo = kitex.FC("RadioDemo", func(_ kitex.NoProps) kitex.Node {
	freq, setFreq := kitex.UseState("daily")

	return term.Box.Style(elemStyles.Column,
		term.RadioGroup(term.RadioGroupProps{
			Value:         freq(),
			Style:         elemStyles.Group,
			OnValueChange: setFreq,
		},
			term.Label(term.LabelProps{},
				term.Radio(term.RadioProps{Value: "daily"}),
				kitex.Text(" Daily"),
			),
			term.Label(term.LabelProps{},
				term.Radio(term.RadioProps{Value: "weekly"}),
				kitex.Text(" Weekly"),
			),
			term.Label(term.LabelProps{},
				term.Radio(term.RadioProps{Value: "never"}),
				kitex.Text(" Never"),
			),
		),
		term.Box.Style(elemStyles.Muted,
			kitex.Textf("Digest: %s", freq()),
		),
	)
})

//snippet:end

//snippet:start doc-elements-radio-imperative
func RadioDemoElement() dom.Element {
	var (
		group  *element.RadioGroupElement
		status *element.BoxElement
	)

	root := element.Box(elemStyles.Column,
		element.RadioGroup(elemStyles.Group,
			element.Label(element.Radio("daily"), " Daily"),
			element.Label(element.Radio("weekly"), " Weekly"),
			element.Label(element.Radio("never"), " Never"),
		).DefaultValue("daily").
			Ref(&group),
		element.Box(elemStyles.Muted, "Digest: daily").
			Ref(&status),
	)

	group.OnChange(func(v string) {
		status.SetTextf("Digest: %s", v)
	})

	return root
}

//snippet:end

//snippet:start doc-elements-select-reactive
var SelectDemo = kitex.FC("SelectDemo", func(_ kitex.NoProps) kitex.Node {
	region, setRegion := kitex.UseState("eu")

	return term.Box.Style(elemStyles.Column,
		term.Select(term.SelectProps{
			Value:         region(),
			Style:         elemStyles.Select,
			OnValueChange: setRegion,
		},
			term.Option(term.OptionProps{
				Text:  "Europe",
				Value: "eu",
			}),
			term.Option(term.OptionProps{
				Text:  "North America",
				Value: "na",
			}),
			term.Option(term.OptionProps{
				Text:  "Asia Pacific",
				Value: "ap",
			}),
		),
		term.Box.Style(elemStyles.Muted,
			kitex.Textf("Selected value: %s", region()),
		),
	)
})

//snippet:end

//snippet:start doc-elements-select-imperative
func SelectDemoElement() dom.Element {
	var (
		region *element.SelectElement
		status *element.BoxElement
	)

	root := element.Box(elemStyles.Column,
		element.Select(elemStyles.Select,
			element.Option("Europe", "eu"),
			element.Option("North America", "na"),
			element.Option("Asia Pacific", "ap"),
		).DefaultValue("eu").
			Ref(&region),
		element.Box(elemStyles.Muted, "Selected value: eu").
			Ref(&status),
	)

	region.OnChange(func(v string) {
		status.SetTextf("Selected value: %s", v)
	})

	return root
}

//snippet:end

//snippet:start doc-elements-label-reactive
var LabelDemo = kitex.FC("LabelDemo", func(_ kitex.NoProps) kitex.Node {
	notes, setNotes := kitex.UseState(false)

	return term.Box.Style(elemStyles.Column,
		term.Label(term.LabelProps{},
			term.Checkbox(term.CheckboxProps{
				Checked:         notes(),
				OnCheckedChange: setNotes,
			}),
			kitex.Text(" Send release notes"),
		),
		term.Label(term.LabelProps{For: "name"},
			kitex.Text("Your name"),
		),
		term.Input(term.InputProps{
			ID:          "name",
			Placeholder: "Type here",
			Style:       elemStyles.Input,
		}),
	)
})

//snippet:end

//snippet:start doc-elements-label-imperative
func LabelDemoElement() dom.Element {
	return element.Box(elemStyles.Column,
		element.Label(
			element.Checkbox(false),
			" Send release notes",
		),
		element.Label("Your name").
			For("name"),
		element.Input("").
			WithID("name").
			WithPlaceholder("Type here").
			Style(elemStyles.Input),
	)
}

//snippet:end

//snippet:start doc-elements-form-reactive
var FormDemo = kitex.FC("FormDemo", func(_ kitex.NoProps) kitex.Node {
	formRef := kitex.UseRef[*element.FormElement](nil)
	status, setStatus := kitex.UseState("Edit fields or Fill")

	showValues := func(vals map[string]any) {
		setStatus(fmt.Sprintf(
			"user=%q admin=%v", vals["user"], vals["admin"],
		))
	}
	handleSubmit := showValues
	handleFill := func() {
		if f := formRef.Current; f != nil {
			f.SetValues(map[string]any{
				"user":  "ada",
				"admin": true,
			})
			showValues(f.Values())
		}
	}
	handleReset := func() {
		if f := formRef.Current; f != nil {
			f.Reset()
			showValues(f.Values())
		}
	}

	return term.Form(term.FormProps{
		Ref:      formRef,
		Style:    elemStyles.Column,
		OnSubmit: handleSubmit,
	},
		term.Input(term.InputProps{
			Name:        "user",
			Placeholder: "Username",
			Style:       elemStyles.Input,
		}),
		term.Label(term.LabelProps{},
			term.Checkbox(term.CheckboxProps{Name: "admin"}),
			kitex.Text(" Admin"),
		),
		term.Box.Style(elemStyles.Row,
			term.Button(term.ButtonProps{
				Type:  "submit",
				Style: elemStyles.Primary,
			}, kitex.Text("Submit")),
			term.Button(term.ButtonProps{
				Type:    "button",
				Style:   elemStyles.Button,
				OnPress: handleFill,
			}, kitex.Text("Fill")),
			term.Button(term.ButtonProps{
				Type:    "button",
				Style:   elemStyles.Button,
				OnPress: handleReset,
			}, kitex.Text("Reset")),
		),
		term.Box.Style(elemStyles.Muted, kitex.Text(status())),
	)
})

//snippet:end

//snippet:start doc-elements-form-imperative
func FormDemoElement() dom.Element {
	var (
		fillBtn  *element.ButtonElement
		resetBtn *element.ButtonElement
		status   *element.BoxElement
	)

	form := element.Form(elemStyles.Column,
		element.Input("").
			WithName("user").
			WithPlaceholder("Username").
			Style(elemStyles.Input),
		element.Label(
			element.Checkbox(false).WithName("admin"),
			" Admin",
		),
		element.Box(elemStyles.Row,
			element.Button(elemStyles.Primary, "Submit").
				Type("submit"),
			element.Button(elemStyles.Button, "Fill").
				Type("button").
				Ref(&fillBtn),
			element.Button(elemStyles.Button, "Reset").
				Type("button").
				Ref(&resetBtn),
		),
		element.Box(elemStyles.Muted, "Edit fields or Fill").
			Ref(&status),
	)

	showValues := func(vals map[string]any) {
		status.SetTextf("user=%q admin=%v", vals["user"], vals["admin"])
	}

	form.OnEvent(event.EventSubmit, func(event.Event) {
		showValues(form.Values())
	})

	fillBtn.OnPress(func() {
		form.SetValues(map[string]any{
			"user":  "ada",
			"admin": true,
		})
		showValues(form.Values())
	})

	resetBtn.OnPress(func() {
		form.Reset()
		showValues(form.Values())
	})

	return form
}

//snippet:end

//snippet:start doc-elements-lists-reactive
var ListsDemo = kitex.FC("ListsDemo", func(_ kitex.NoProps) kitex.Node {
	return term.Box.Style(elemStyles.Stack,
		term.Box(term.BoxProps{},
			term.Box.Style(elemStyles.Accent,
				kitex.Text("Requirements"),
			),
			term.UL(term.ULProps{},
				term.LI(term.LIProps{}, kitex.Text("Go toolchain")),
				term.LI(term.LIProps{}, kitex.Text("Git")),
			),
		),
		term.Box(term.BoxProps{},
			term.Box.Style(elemStyles.Accent,
				kitex.Text("Release steps"),
			),
			term.OL(term.OLProps{},
				term.LI(term.LIProps{}, kitex.Text("Build the binary")),
				term.LI(term.LIProps{}, kitex.Text("Run the tests")),
			),
		),
	)
})

//snippet:end

//snippet:start doc-elements-lists-imperative
func ListsDemoElement() dom.Element {
	return element.Box(elemStyles.Stack,
		element.Box(
			element.Box(elemStyles.Accent, "Requirements"),
			element.UL(
				element.LI("Go toolchain"),
				element.LI("Git"),
			),
		),
		element.Box(
			element.Box(elemStyles.Accent, "Release steps"),
			element.OL(
				element.LI("Build the binary"),
				element.LI("Run the tests"),
			),
		),
	)
}

//snippet:end

//snippet:start doc-elements-table-reactive
var TableDemo = kitex.FC("TableDemo", func(_ kitex.NoProps) kitex.Node {
	return term.Box.Style(elemStyles.Container,
		term.Table(term.TableProps{Style: style.S().BorderCollapse(style.BorderCollapse)},
			term.THead(term.THeadProps{},
				term.TR(term.TRProps{},
					term.TH(term.THProps{Style: elemStyles.HeaderCell},
						kitex.Text("Platform"),
					),
					term.TH(term.THProps{Style: elemStyles.HeaderCell},
						kitex.Text("Job"),
					),
				),
			),
			term.TBody(term.TBodyProps{},
				term.TR(term.TRProps{},
					term.TD(term.TDProps{
						RowSpan: 2,
						Style:   elemStyles.Cell,
					}, kitex.Text("Linux")),
					term.TD(term.TDProps{Style: elemStyles.Cell},
						kitex.Text("Build"),
					),
				),
				term.TR(term.TRProps{},
					term.TD(term.TDProps{Style: elemStyles.Cell},
						kitex.Text("Test"),
					),
				),
			),
			term.TFoot(term.TFootProps{},
				term.TR(term.TRProps{},
					term.TD(term.TDProps{
						ColSpan: 2,
						Style:   elemStyles.Cell,
					}, kitex.Text("2 jobs")),
				),
			),
		),
	)
})

//snippet:end

//snippet:start doc-elements-table-imperative
func TableDemoElement() dom.Element {
	return element.Box(elemStyles.Container,
		element.Table(
			element.THead(
				element.TR(
					element.TH(elemStyles.HeaderCell, "Platform"),
					element.TH(elemStyles.HeaderCell, "Job"),
				),
			),
			element.TBody(
				element.TR(
					element.TD(elemStyles.Cell, "Linux").SetRowSpan(2),
					element.TD(elemStyles.Cell, "Build"),
				),
				element.TR(
					element.TD(elemStyles.Cell, "Test"),
				),
			),
			element.TFoot(
				element.TR(
					element.TD(elemStyles.Cell, "2 jobs").SetColSpan(2),
				),
			),
		).Style(style.S().BorderCollapse(style.BorderCollapse)),
	)
}

//snippet:end

//snippet:start doc-elements-overlay-reactive
var OverlayDemo = kitex.FC("OverlayDemo", func(_ kitex.NoProps) kitex.Node {
	open, setOpen := kitex.UseState(false)
	btnRef := kitex.UseRef[*element.ButtonElement](nil)

	handleToggle := func() {
		setOpen.Update(func(v bool) bool { return !v })
	}

	return term.Box.Style(elemStyles.Column,
		term.Button(term.ButtonProps{
			Ref:     btnRef,
			Style:   elemStyles.Button,
			OnPress: handleToggle,
		}, kitex.Text("Help")),
		kitex.If(open(), func() kitex.Node {
			return term.Overlay(term.OverlayProps{
				Anchor:    btnRef.Current,
				Placement: geom.PlacementBottom,
				Flip:      true,
				Style:     elemStyles.Hint,
			}, kitex.Text("Press Tab to move between fields"))
		}),
	)
})

//snippet:end

//snippet:start doc-elements-overlay-imperative
func OverlayDemoElement() dom.Element {
	var btn *element.ButtonElement

	root := element.Box(elemStyles.Column,
		element.Button(elemStyles.Button, "Help").
			Ref(&btn),
	)

	hint := element.Overlay(
		btn,
		elemStyles.Hint,
		"Press Tab to move between fields",
	).WithPlacement(geom.PlacementBottom).
		WithFlip(true)

	btn.OnPress(func() {
		if hint.IsConnected() {
			root.RemoveChild(hint)
			return
		}
		root.AddChild(hint)
	})

	return root
}

//snippet:end

//snippet:start doc-elements-dialog-reactive
var DialogDemo = kitex.FC("DialogDemo", func(_ kitex.NoProps) kitex.Node {
	open, setOpen := kitex.UseState(false)

	handleOpen := func() { setOpen(true) }
	handleClose := func() { setOpen(false) }

	return term.Box.Style(elemStyles.Column,
		term.Button(term.ButtonProps{
			Style:   elemStyles.Button,
			OnPress: handleOpen,
		}, kitex.Text("About")),
		kitex.If(open(), func() kitex.Node {
			return term.Dialog(term.DialogProps{
				Style: elemStyles.Backdrop,
			},
				term.Box.Style(elemStyles.Panel,
					term.Box(term.BoxProps{},
						kitex.Text("Release monitor"),
					),
					term.Button(term.ButtonProps{
						Style:   elemStyles.Primary,
						OnPress: handleClose,
					}, kitex.Text("Close")),
				),
			)
		}),
	)
})

//snippet:end

//snippet:start doc-elements-dialog-imperative
func DialogDemoElement() dom.Element {
	var (
		openBtn  *element.ButtonElement
		closeBtn *element.ButtonElement
	)

	root := element.Box(elemStyles.Column,
		element.Button(elemStyles.Button, "About").
			Ref(&openBtn),
	)

	dialog := element.Dialog(elemStyles.Backdrop,
		element.Box(elemStyles.Panel,
			element.Box("Release monitor"),
			element.Button(elemStyles.Primary, "Close").
				Ref(&closeBtn),
		),
	)

	openBtn.OnPress(func() {
		root.AddChild(dialog)
	})

	closeBtn.OnPress(func() {
		root.RemoveChild(dialog)
	})

	return root
}

//snippet:end
