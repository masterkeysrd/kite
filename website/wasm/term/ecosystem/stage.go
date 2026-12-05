package ecosystem

import (
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
	"github.com/masterkeysrd/kite/x/stage"
	termstage "github.com/masterkeysrd/kite/x/stage/term"
)

func init() {
	demo.Register(demo.Spec{
		Name:        "doc-stage",
		Cols:        96,
		Rows:        40,
		CursorBlink: true,
		Node:        TaskStage,
	})
}

//snippet:start doc-stage
func TaskStage() kitex.Node {
	s := stage.New()
	s.Register("Task actions", []stage.Scene{{
		Name: "Submit button",
		Render: func(c *stage.Context) kitex.Node {
			label := c.Text("Label", "Save task")
			disabled := c.Bool("Disabled", false)
			priority := c.Select("Priority", []string{"Normal", "High"}, "Normal")

			return term.Button(term.ButtonProps{
				Style:    demo.Default.PrimaryButton,
				Disabled: disabled,
				OnPress:  func() { c.Log("Submitted: " + priority) },
			}, kitex.Text(label))
		},
	}})

	return termstage.Root(s)
}

//snippet:end
