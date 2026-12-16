package element_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

func BenchmarkCaretMovement(b *testing.B) {
	env := termtest.New(b, termtest.Config{Width: 80, Height: 25})

	// Create a cursor-navigable button
	btn := element.Button("  Hello World  ").WithID("btn").CursorNavigable(true)
	env.Mount(btn)
	env.Flush()

	// Focus the button initially
	btn.Focus()
	env.Flush()

	b.ReportAllocs()

	for b.Loop() {
		// Move caret right
		env.Engine.MoveCaret(dom.DirectionRight)
		// Move caret left
		env.Engine.MoveCaret(dom.DirectionLeft)
	}
}
