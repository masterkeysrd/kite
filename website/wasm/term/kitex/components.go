package kitex

import (
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name: "doc-kitex-card",
		Cols: 24,
		Rows: 11,
		Node: CardDemo,
	})
	demo.Register(demo.Spec{
		Name: "doc-kitex-error-boundary",
		Rows: 3,
		Node: ErrorBoundaryDemo,
	})
}

func ActionButton(label string, press func()) kitex.Node {
	return term.Button(term.ButtonProps{
		Style:   demo.Default.Button,
		OnPress: press,
	}, kitex.Text(label))
}

//snippet:start doc-kitex-card
type CardProps struct {
	Title string
}

var Card = kitex.FCC("Card", func(p CardProps, children ...kitex.Node) kitex.Node {
	heading := term.Box.Style(
		demo.Default.SectionLabel.Margin(0),
		kitex.Text(p.Title),
	)
	return term.Box.Style(
		demo.Default.Column(),
		heading,
		kitex.Fragment(children...),
	)
})

var CardDemo = kitex.FC("CardDemo", func(kitex.NoProps) kitex.Node {
	items, setItems := kitex.UseState([]string{"Build", "Test", "Ship"})
	rotate := func() {
		current := items()
		last := len(current) - 1
		setItems(append([]string{current[last]}, current[:last]...))
	}

	return Card.Props(
		CardProps{Title: "Tasks"},
		kitex.Map(items(), func(item string, _ int) kitex.Node {
			return term.Box(term.BoxProps{Key: item}, kitex.Text(item))
		}),
		ActionButton("Reorder", rotate),
	)
})

//snippet:end

var ErrorBoundaryDemo = kitex.FC("ErrorBoundaryDemo", func(kitex.NoProps) kitex.Node {
	return PreviewPane("document", Preview(), nil)
})

//snippet:start doc-kitex-error-boundary
var Preview = kitex.FC("Preview", func(kitex.NoProps) kitex.Node {
	failed, setFailed := kitex.UseState(false)
	if failed() {
		panic("preview failed")
	}

	return term.Button(term.ButtonProps{
		Style:   demo.Default.PrimaryButton,
		OnPress: func() { setFailed(true) },
	}, kitex.Text("Crash preview"))
})

func PreviewPane(
	documentID string,
	child kitex.Node,
	report func(any, []byte),
) kitex.Node {
	return term.Box.Style(
		demo.Default.Column(),
		kitex.ErrorBoundary(kitex.ErrorBoundaryProps{
			Key:       "preview",
			ResetKeys: []any{documentID},
			OnError:   report,
			Fallback: func(err any, reset func()) kitex.Node {
				return term.Button(term.ButtonProps{
					Style:   demo.Default.PrimaryButton,
					OnPress: reset,
				}, kitex.Text("Retry preview"))
			},
		}, child),
	)
}

//snippet:end
