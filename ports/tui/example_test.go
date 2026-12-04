package tui_test

import (
	"fmt"

	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/mock"
	"github.com/masterkeysrd/kite/ports/tui/element"
)

func Example() {
	b := mock.New(5, 1)
	app := tui.New(b, tui.WithMouseMode(tui.MouseModeClick))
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
