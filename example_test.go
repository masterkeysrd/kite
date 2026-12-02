package kite_test

import (
	"fmt"

	"github.com/masterkeysrd/kite"
	"github.com/masterkeysrd/kite/backend/mock"
	"github.com/masterkeysrd/kite/element"
)

func Example() {
	b := mock.New(5, 1)
	app := kite.New(b, kite.WithMouseMode(kite.MouseModeClick))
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
