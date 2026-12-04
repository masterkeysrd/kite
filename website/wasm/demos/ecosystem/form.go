package ecosystem

import (
	"strings"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/website/wasm/demo"
	"github.com/masterkeysrd/kite/x/form"
)

func init() {
	demo.Register(demo.Spec{
		Name:        "doc-form",
		Rows:        7,
		CursorBlink: true,
		Node:        FormDemo,
	})
}

var FormDemo = kitex.FC("FormDemo", func(_ kitex.NoProps) kitex.Node {
	return DraftEditor.Props(DraftEditorProps{
		Save: func(Draft) error { return nil },
	})
})

type Draft struct {
	Title  string `form:"title"`
	Pinned bool   `form:"pinned"`
}

func validateDraft(d Draft) map[string]string {
	if strings.TrimSpace(d.Title) == "" {
		return map[string]string{"title": "Enter a title"}
	}
	return nil
}

//snippet:start doc-form
type DraftEditorProps struct {
	Save func(Draft) error
}

var DraftEditor = kitex.FC("DraftEditor", func(p DraftEditorProps) kitex.Node {
	initial := Draft{Title: "Review notes"}
	f := form.Use(form.Options[Draft]{
		InitialValues: initial,
		Validate:      validateDraft,
	})
	s := f.State()

	formStyle := demo.Default.Container.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Gap(1, 0)

	labelStyle := demo.Default.ButtonRow.
		Foreground(demo.Default.Colors.Text)

	return tui.Form(
		tui.FormProps{
			Ref:      f.Ref,
			OnSubmit: f.HandleSubmit(p.Save),
			Style:    formStyle,
		},
		tui.Box.Style(
			demo.Default.ButtonRow,
			tui.Input(tui.InputProps{
				Name:  "title",
				Value: initial.Title,
				Style: demo.Default.Input.Width(style.Cells(22)),
			}),
			tui.Label(
				tui.LabelProps{Style: labelStyle},
				tui.Checkbox(tui.CheckboxProps{
					Name:    "pinned",
					Checked: initial.Pinned,
				}),
				kitex.Text("Pinned"),
			),
		),
		kitex.If(s.Errors["title"] != "", func() kitex.Node {
			return tui.Box.Style(
				demo.Default.StatusWarn,
				kitex.Text(s.Errors["title"]),
			)
		}),
		tui.Box.Style(
			demo.Default.ButtonRow,
			tui.Button(tui.ButtonProps{
				Style:    demo.Default.PrimaryButton,
				Type:     "submit",
				Disabled: s.IsSubmitting,
			}, kitex.Text("Save")),
			tui.Button(tui.ButtonProps{
				Style: demo.Default.Button,
				Type:  "reset",
			}, kitex.Text("Discard edits")),
		),
		kitex.If(s.Errors["root"] != "", func() kitex.Node {
			return tui.Box.Style(
				style.S().Foreground(demo.Default.Colors.Warn),
				kitex.Text(s.Errors["root"]),
			)
		}),
	)
})

//snippet:end
