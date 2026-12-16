// Regression tests for text wrapping — covers scrollable flex containers.
package regressions

import (
	"fmt"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/internal/render"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
)

func TestTextWrappingInFlexScrollContainer(t *testing.T) {
	// A viewport of width 40, height 20.
	e := termtest.New(t, termtest.Config{Width: 40, Height: 20})
	defer e.Close()

	var textRef kitex.Ref[dom.Element]

	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		textRef = kitex.UseRef[dom.Element](nil)

		// Nested layout:
		// Scroll Container (Flex column, overflow-y: auto, width: 40)
		//   -> Message Row (Flex row, width: 100%)
		//        -> Message Bubble (Flex column/block, flex-grow: 1, OverflowWrapBreakWord)
		//             -> Text Element (long string)
		return ui.Box(ui.BoxProps{
			Style: style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				OverflowY(style.OverflowAuto).
				Width(style.Cells(40)).
				Height(style.Cells(20)),
		},
			ui.Box(ui.BoxProps{
				Style: style.S().
					Display(style.DisplayFlex).
					FlexDirection(style.FlexRow).
					Width(style.Pct(100)),
			},
				ui.Box(ui.BoxProps{
					Style: style.S().
						Display(style.DisplayFlex).
						FlexDirection(style.FlexColumn).
						Flex(1).
						OverflowWrap(style.OverflowWrapAnywhere),
				},
					ui.Box(ui.BoxProps{
						Ref: textRef,
						Style: style.S().
							OverflowWrap(style.OverflowWrapAnywhere),
					},
						kitex.Text("abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz"),
					),
				),
			),
		)
	})

	container := e.Document().CreateElement("div", nil)
	e.Document().Body().AppendChild(container)

	root := ui.CreateRoot(container)
	defer root.Unmount()

	root.Render(App())
	e.RenderFrame()

	ro := e.RenderObject(textRef.Current)
	if ro == nil {
		t.Fatal("text element has no render object")
	}

	// Find the root render object to print the whole tree.
	var rootObj = ro
	for rootObj.Parent() != nil {
		rootObj = rootObj.Parent()
	}

	var printTree func(obj render.Object, indent string)
	printTree = func(obj render.Object, indent string) {
		styleStr := ""
		if s := obj.LayoutStyle(); s != nil {
			styleStr = fmt.Sprintf("Display=%v WidthKind=%v HeightKind=%v FlexDirection=%v Flex=%+v OverflowY=%v OverflowWrap=%v",
				s.Display, s.Width.Kind(), s.Height.Kind(), s.FlexDirection, s.Flex, s.OverflowY, s.OverflowWrap)
		}
		fragSize := "nil"
		if f := obj.Fragment(); f != nil {
			fragSize = fmt.Sprintf("Size=%dx%d Children=%d TextLen=%d", f.Size.Width, f.Size.Height, len(f.Children), len(f.Text))
		}
		t.Logf("%s%T: %s | %s", indent, obj, styleStr, fragSize)
		for child := range obj.Children() {
			printTree(child, indent+"  ")
		}
	}
	printTree(rootObj, "")

	height := ro.Fragment().Size.Height
	width := ro.Fragment().Size.Width
	t.Logf("Shaped text size: Width=%d, Height=%d", width, height)

	// Since width is 40 and text is 52 chars, with OverflowWrapBreakWord it should wrap
	// and have Height >= 2. If constraint propagation is broken, it will measure text
	// as infinite width, resulting in Width=52 (overflowing 40) and Height=1.
	if height < 2 {
		t.Errorf("Expected text to wrap and have height >= 2, got height %d, width %d", height, width)
	}
}
