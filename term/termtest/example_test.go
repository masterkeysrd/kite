package termtest_test

import (
	"fmt"

	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

func ExampleNew() {
	env := termtest.New(nil, termtest.Config{Width: 24, Height: 3})
	defer env.Close()

	checkbox := element.Checkbox(false)
	env.Mount(element.Box(checkbox, "Notify me"))
	env.Flush()

	env.ClickElement(checkbox)
	env.Flush()
	fmt.Println("notifications enabled:", checkbox.Checked())
	// Output: notifications enabled: true
}
