// Regression tests for flex layout — covers negative shrink.
package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
)

func TestFragmentLayout_NegativeShrink(t *testing.T) {
	e := termtest.New(t, termtest.Config{Width: 160, Height: 80})
	defer e.Close()

	var child4Ref kitex.Ref[dom.Element]
	var child5Ref kitex.Ref[dom.Element]

	App := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		child4Ref = kitex.UseRef[dom.Element](nil)
		child5Ref = kitex.UseRef[dom.Element](nil)

		return ui.Box(ui.BoxProps{
			Style: style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				Overflow(style.OverflowAuto).
				Padding(1).
				Width(style.Cells(131)).
				Height(style.Cells(59)).
				Gap(1),
		},
			ui.Box(ui.BoxProps{Style: style.S().Height(style.Cells(5)).Width(style.Cells(100))}),
			ui.Box(ui.BoxProps{Style: style.S().Height(style.Cells(68)).Width(style.Cells(100))}),
			ui.Box(ui.BoxProps{Style: style.S().Height(style.Cells(20)).Width(style.Cells(100))}),
			ui.Box(ui.BoxProps{Style: style.S().Height(style.Cells(3)).Width(style.Cells(100))}),
			ui.Box(ui.BoxProps{
				Ref:   child4Ref,
				Style: style.S().Width(style.Cells(100)), // height is auto (0)
			}),
			ui.Box(ui.BoxProps{
				Ref:   child5Ref,
				Style: style.S().Height(style.Cells(4)).Width(style.Cells(100)),
			}),
		)
	})

	container := e.Document().CreateElement("div", nil)
	e.Document().Body().AppendChild(container)

	root := ui.CreateRoot(container)
	defer root.Unmount()

	root.Render(App())
	e.RenderFrame()

	ro4 := e.RenderObject(child4Ref.Current)
	ro5 := e.RenderObject(child5Ref.Current)

	height4 := ro4.Fragment().Size.Height
	height5 := ro5.Fragment().Size.Height
	offset5 := ro5.Offset()

	t.Logf("Child 4 height: %d", height4)
	t.Logf("Child 5 height: %d", height5)
	t.Logf("Child 5 offset Y: %d", offset5.Y)

	if height4 < 0 {
		t.Errorf("Child 4 has negative height: %d", height4)
	}
}
