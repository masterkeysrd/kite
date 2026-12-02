package kitex_test

import (
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/testenv"
)

func ExampleFC() {
	switcher := kitex.FC("Sound", func(kitex.NoProps) kitex.Node {
		label, setLabel := kitex.UseState("Mute")
		return kitex.Button(kitex.ButtonProps{
			OnPress: func() {
				setLabel("Muted")
			},
		}, kitex.Text(label()))
	})

	env := testenv.New(nil, 8, 3)
	defer env.Close()
	root := kitex.CreateRoot(env.Engine)
	root.Render(switcher())
	env.Flush()

	fmt.Println(strings.TrimSpace(env.DumpText()))
	// Output:
	// ┌──────┐
	// │ Mute │
	// └──────┘
}

func ExampleFCC() {
	panel := kitex.FCC("Panel", func(_ kitex.NoProps, children ...kitex.Node) kitex.Node {
		return kitex.Box(kitex.BoxProps{}, children...)
	})

	env := testenv.New(nil, 20, 3)
	defer env.Close()
	root := kitex.CreateRoot(env.Engine)
	root.Render(panel(kitex.Text("Release notes")))
	env.Flush()

	fmt.Println(strings.TrimSpace(env.DumpText()))
	// Output: Release notes
}

func ExampleUseState() {
	counter := kitex.FC("Counter", func(kitex.NoProps) kitex.Node {
		count, setCount := kitex.UseState(0)
		return kitex.Button(kitex.ButtonProps{
			OnPress: func() {
				setCount.Update(func(previous int) int {
					return previous + 1
				})
			},
		}, kitex.Textf("Count: %d", count()))
	})

	env := testenv.New(nil, 12, 3)
	defer env.Close()
	root := kitex.CreateRoot(env.Engine)
	root.Render(counter())
	env.Flush()
	fmt.Print(env.DumpText())

	env.ClickElement(env.QueryByText("Count: 0"))
	env.Flush()
	fmt.Print(env.DumpText())
	// Output:
	// ┌──────────┐
	// │ Count: 0 │
	// └──────────┘
	// ┌──────────┐
	// │ Count: 1 │
	// └──────────┘
}
