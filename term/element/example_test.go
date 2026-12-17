package element_test

import (
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func printScreen(root dom.Element) {
	env := termtest.New(nil, termtest.Config{Width: 24, Height: 8})
	defer env.Close()

	env.Mount(root)
	env.Flush()

	for line := range strings.SplitSeq(strings.TrimRight(env.DumpText(), " \n"), "\n") {
		fmt.Println(strings.TrimSpace(line))
	}
}

func ExampleBox() {
	heading := style.S().Bold(true)
	panel := element.Box(
		element.Box("Inbox").Style(heading),
		element.Box("No new messages"),
	)

	printScreen(panel)
	// Output:
	// Inbox
	// No new messages
}

func ExampleTable() {
	cell := style.S().Border(style.SingleBorder())
	table := element.Table(
		element.THead(element.TR(element.TD("Task").Style(cell))),
		element.TBody(element.TR(element.TD("Test").Style(cell))),
	).Style(style.S().BorderCollapse(style.BorderCollapse))

	printScreen(table)
	// Output:
	// ┌────┐
	// │Task│
	// ├────┤
	// │Test│
	// └────┘
}

func ExampleUL() {
	list := element.UL(
		element.LI("Tea"),
		element.LI("Coffee"),
	)

	printScreen(list)
	// Output:
	// • Tea
	// • Coffee
}

func ExampleOL() {
	list := element.OL(
		element.LI("Build"),
		element.LI("Test"),
	)

	printScreen(list)
	// Output:
	// 1. Build
	// 2. Test
}

func ExampleForm() {
	env := termtest.New(nil, termtest.Config{Width: 40, Height: 5})
	defer env.Close()

	save := element.Button("Save").Type("submit")
	form := element.Form(
		element.Input("Ada").WithName("name"),
		element.Checkbox(true).WithName("notify"),
		save,
	)
	form.AddEventListener(event.EventSubmit, func(e event.Event) {
		data := e.(*event.SubmitEvent).FormData
		fmt.Printf("%s: notifications %v\n", data["name"], data["notify"])
	})

	env.Mount(form)
	env.Flush()
	env.User().Click(save)
	// Output: Ada: notifications true
}
