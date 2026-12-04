package style_test

import (
	"fmt"
	"image/color"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/ports/tui/style"
)

func ExampleS() {
	panel := style.S().
		Display(style.DisplayFlex).
		Padding(1, 2).
		Foreground(color.White).
		Border(style.SingleBorder())

	box := panel.Apply(style.Computed{})
	fmt.Println("horizontal padding:", box.Padding.Left, box.Padding.Right)
	// Output: horizontal padding: 2 2
}

func ExampleStyle_Hover() {
	button := style.S().
		Hover(style.S().Underline(true)).
		Focus(style.S().Bold(true)).
		Active(style.S().Reverse(true))

	hovered := button.EvaluatePseudo(style.PseudoHover).Apply(style.Computed{})
	fmt.Println("underlined:", hovered.Underline)
	// Output: underlined: true
}

func ExampleStyle_Media() {
	panel := style.S().
		Padding(1).
		Media(style.Query().MinWidth(80), style.S().Padding(3))

	for _, width := range []int{40, 100} {
		viewport := geom.Size{Width: float32(width), Height: 24}
		box := panel.EvaluateMedia(viewport).Apply(style.Computed{})
		fmt.Printf("%d columns: padding %d\n", width, box.Padding.Left)
	}
	// Output:
	// 40 columns: padding 1
	// 100 columns: padding 3
}
