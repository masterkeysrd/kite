package ui_test

import (
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
)

func ExampleButton_component() {
	switcher := kitex.FC("Sound", func(kitex.NoProps) kitex.Node {
		label, setLabel := kitex.UseState("Mute")
		return ui.Button(ui.ButtonProps{
			OnPress: func() {
				setLabel("Muted")
			},
		}, kitex.Text(label()))
	})

	env := termtest.New(nil, termtest.Config{Width: 8, Height: 3})
	defer env.Close()
	root := ui.CreateRoot(env.Document().Body())
	root.Render(switcher())
	env.Flush()

	fmt.Println(strings.TrimSpace(env.DumpText()))
	// Output:
	// ┌──────┐
	// │ Mute │
	// └──────┘
}

func ExampleBox_container() {
	panel := kitex.FCC("Panel", func(_ kitex.NoProps, children ...kitex.Node) kitex.Node {
		return ui.Box(ui.BoxProps{}, children...)
	})

	env := termtest.New(nil, termtest.Config{Width: 20, Height: 3})
	defer env.Close()
	root := ui.CreateRoot(env.Document().Body())
	root.Render(panel(kitex.Text("Release notes")))
	env.Flush()

	fmt.Println(strings.TrimSpace(env.DumpText()))
	// Output: Release notes
}

func ExampleButton_state() {
	counter := kitex.FC("Counter", func(kitex.NoProps) kitex.Node {
		count, setCount := kitex.UseState(0)
		return ui.Button(ui.ButtonProps{
			OnPress: func() {
				setCount.Update(func(previous int) int {
					return previous + 1
				})
			},
		}, kitex.Textf("Count: %d", count()))
	})

	env := termtest.New(nil, termtest.Config{Width: 12, Height: 3})
	defer env.Close()
	root := ui.CreateRoot(env.Document().Body())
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
