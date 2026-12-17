// Regression tests for trail.Static — covers retained scrollback items after flush.
package regressions

import (
	"runtime"
	"testing"
	"weak"

	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/backend/headless"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/ui"
	"github.com/masterkeysrd/kite/trail"
)

func TestStaticReleasesScrollback(t *testing.T) {
	for _, text := range []string{"done", "completed task"} {
		t.Run(text, func(t *testing.T) {
			var item weak.Pointer[element.BoxElement]
			row := kitex.FC("Row", func(value string) kitex.Node {
				ref := kitex.UseRef[*element.BoxElement](nil)
				kitex.UseLayoutEffect(func() {
					item = weak.Make(ref.Current)
				})
				return ui.Box(ui.BoxProps{Ref: ref}, kitex.Text(value))
			})
			app := kitex.Fragment(
				trail.Static([]string{text}, func(value string, _ int) kitex.Node {
					return row.Props(value)
				}),
				ui.Box(ui.BoxProps{}, kitex.Text("live")),
			)
			b := headless.New(80, 24)
			inst, err := trail.New(app, trail.WithBackend(b))
			if err != nil {
				t.Fatal(err)
			}
			inst.Frame()
			if item == (weak.Pointer[element.BoxElement]{}) || len(b.InsertedAbove) != 1 {
				t.Fatal("item did not mount and flush")
			}
			for range 5 {
				runtime.GC()
			}
			if item.Value() != nil {
				t.Error("flushed row retained")
			}
			inst.Frame()
			frame := b.LastFrame().Surface
			if len(b.InsertedAbove) != 1 || frame == nil || frame.CellAt(0, 0).Content != "l" {
				t.Error("expected one scrollback item and live output")
			}
		})
	}
}
