package tuitest_test

import (
	"fmt"

	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/tuitest"
)

func ExampleNew() {
	env := tuitest.New(nil, 24, 3)
	defer env.Close()

	checkbox := element.Checkbox(false)
	env.Mount(element.Box(checkbox, "Notify me"))
	env.Flush()

	env.ClickElement(checkbox)
	env.Flush()
	fmt.Println("notifications enabled:", checkbox.Checked())
	// Output: notifications enabled: true
}
