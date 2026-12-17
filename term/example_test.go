package term_test

import (
	"fmt"

	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
)

func Example() {
	b := headless.New(5, 1)
	app := term.New(b, term.WithMouseMode(term.MouseModeClick))
	defer app.Stop()

	app.Mount(element.Box("Ready"))
	app.Frame()

	screen := b.LastFrame().Surface
	for x := range screen.Bounds().Size.Width {
		fmt.Print(screen.CellAt(x, 0).Content)
	}
	fmt.Println()
	// Output: Ready
}
