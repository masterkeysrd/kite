// Regression tests for the flex algorithm — covers wrapped lines that overflow a
// fixed-height flex container being dropped from the fragment tree.
package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

// A wrapping flex container with a definite height must still lay out every
// line. Lines that do not fit overflow the container (and are clipped or
// scrolled by its overflow); they are never removed from the tree.
func TestFlexWrapKeepsLinesThatOverflowAFixedHeight(t *testing.T) {
	for _, tc := range []struct {
		name     string
		overflow style.Overflow
	}{
		{"visible", style.OverflowVisible},
		{"auto", style.OverflowAuto},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 40, Height: 10})
			defer env.Close()

			const items = 12
			grid := element.Box().WithID("grid").Style(style.S().
				Display(style.DisplayFlex).
				FlexWrap(style.FlexWrapOn).
				Width(style.Cells(20)).
				Height(style.Cells(4)).
				OverflowY(tc.overflow))
			for i := range items {
				grid.AddChild(element.Box().WithID("item-" + string(rune('a'+i))).Style(style.S().
					Width(style.Cells(5)).
					Height(style.Cells(2))))
			}

			env.Mount(grid)
			env.Flush()

			for i := range items {
				id := "item-" + string(rune('a'+i))
				if _, ok := env.GetNodeByID(id).GetBoundingClientRect(); !ok {
					t.Errorf("%s has no layout: wrapped lines past the container's height were dropped", id)
				}
			}
		})
	}
}
