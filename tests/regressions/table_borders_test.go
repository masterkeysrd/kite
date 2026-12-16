package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestTableBorders(t *testing.T) {
	env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
	defer env.Close()

	// Table with borders on every cell, no manual margins
	root := element.Box(
		element.Table(
			element.TR(
				element.TD("A").Style(style.S().Border(style.SingleBorder())),
				element.TD("B").Style(style.S().Border(style.SingleBorder())),
			),
			element.TR(
				element.TD("C").Style(style.S().Border(style.SingleBorder())),
				element.TD("D").Style(style.S().Border(style.SingleBorder())),
			),
		).Style(style.S().Width(style.Pct(100)).Border(style.SingleBorder()).BorderCollapse(style.BorderCollapse)),
	).Style(style.S().Padding(1))

	env.Mount(root)
	env.RenderFrame()

	// Expect a border junction character somewhere in the rendered frame.
	termtest.Expect(t, root).ToHaveCellContentInFrame(env, "┼")
}
