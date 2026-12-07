package ecosystem

import (
	"strings"

	"github.com/masterkeysrd/kite/form"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:   "doc-form",
		Width:  340,
		Height: 128,
		Node:   FormDemo,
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

	submit := func() {
		f.Submit()
		if cur := f.State(); p.Save != nil && cur.IsValid {
			if err := p.Save(cur.Values); err != nil {
				f.SetError("root", err.Error())
			}
		}
	}

	return gfx.View.Style(demo.Default.Column(),
		gfx.View.Style(demo.Default.ButtonRow,
			gfx.TextInput(gfx.TextInputProps{
				Name:  "title",
				Value: s.Values.Title,
				Style: demo.Default.Input.Width(style.Px(200)),
				OnChange: func(v string) {
					_ = f.SetField("title", v)
				},
			}),
			gfx.Label.Style(demo.Default.ButtonRow,
				gfx.Checkbox(gfx.CheckboxProps{
					Name:    "pinned",
					Checked: s.Values.Pinned,
					OnChange: func(checked bool) {
						_ = f.SetField("pinned", checked)
					},
				}),
				kitex.Text("Pinned"),
			),
		),
		kitex.If(s.Errors["title"] != "", func() kitex.Node {
			return gfx.View.Style(demo.Default.StatusWarn,
				kitex.Text(s.Errors["title"]),
			)
		}),
		gfx.View.Style(demo.Default.ButtonRow,
			gfx.Button(gfx.ButtonProps{
				Style:    demo.Default.PrimaryButton,
				Disabled: s.IsSubmitting,
				OnPress:  submit,
			}, kitex.Text("Save")),
			gfx.Button(gfx.ButtonProps{
				Style:   demo.Default.Button,
				OnPress: func() { f.Reset() },
			}, kitex.Text("Discard edits")),
		),
		kitex.If(s.Errors["root"] != "", func() kitex.Node {
			return gfx.View.Style(demo.Default.StatusWarn,
				kitex.Text(s.Errors["root"]),
			)
		}),
	)
})

//snippet:end
