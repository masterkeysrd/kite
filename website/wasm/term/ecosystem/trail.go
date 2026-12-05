package ecosystem

import (
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name: "doc-trail",
		Cols: 30,
		Rows: 8,
		Node: TrailProgress,
	})
}

//snippet:start doc-trail
var TrailProgress = kitex.FC("TrailProgress", func(kitex.NoProps) kitex.Node {
	steps := []string{"lint", "build", "test"}
	completed, setCompleted := kitex.UseState(0)

	n := completed()
	current := "All steps complete"
	if n < len(steps) {
		current = "Working on " + steps[n] + "…"
	}

	history := kitex.Map(steps[:n], func(name string, _ int) kitex.Node {
		return term.Box(term.BoxProps{
			Key:   name,
			Style: demo.Default.MutedText,
		}, kitex.Text("Done: "+name))
	})

	complete := term.Button(term.ButtonProps{
		Style:    demo.Default.PrimaryButton,
		Disabled: n == len(steps),
		OnPress:  func() { setCompleted(n + 1) },
	}, kitex.Text("Complete step"))

	reset := term.Button(term.ButtonProps{
		Style:   demo.Default.Button,
		OnPress: func() { setCompleted(0) },
	}, kitex.Text("Reset"))

	return term.Box.Style(
		demo.Default.Container,
		history,
		term.Box.Style(style.S().BorderTop(true), kitex.Text(current)),
		term.Box.Style(demo.Default.ButtonRow, complete, reset),
	)
})

//snippet:end
