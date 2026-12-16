package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestBorderSnapping_Integration(t *testing.T) {
	e := termtest.New(t, termtest.Config{Width: 20, Height: 10})
	defer e.Close()

	box := style.S().Width(style.Cells(10)).Height(style.Cells(3)).Border(style.SingleBorder())
	root := element.Box(
		element.Box().Style(box),
		element.Box().Style(box.Margin(-1, 0, 0, 0)),
	).Style(style.S().Padding(1).BorderCollapse(style.BorderCollapse))

	e.Mount(root)
	e.RenderFrame()

	termtest.ExpectScreen(t, e).
		CellAt(1, 3).ToHaveContent("├").
		CellAt(10, 3).ToHaveContent("┤")
}
