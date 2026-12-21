// Regression tests for TextAreaElement — covers the caret after a full terminal row.
package regressions

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
	"github.com/masterkeysrd/kite/term/ui"
	"github.com/masterkeysrd/kite/term/ui/uitest"
)

func TestTextAreaControlledWrap(t *testing.T) {
	const width = 6
	for _, tc := range []struct {
		name  string
		inset int
	}{
		{"bare", 0},
		{"prompt", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := style.S().Display(style.DisplayFlex).FlexDirection(style.FlexRow).
				Width(style.Pct(100))
			prompt := style.S().Width(style.Cells(1)).MarginRight(1)
			field := style.S().Flex(1).Width(style.Pct(100)).Height(style.Content).
				MinHeight(style.Cells(1)).Scrollbar(style.Scrollbar{Y: style.Some(false)})
			var value string
			var selection [2]int
			app := kitex.FC("Editor", func(kitex.NoProps) kitex.Node {
				get, set := kitex.UseState("")
				span, selectRange := kitex.UseState([2]int{})
				value, selection = get(), span()
				onSelection := func(e *event.SelectionChangeEvent) {
					selectRange([2]int{e.Start, e.End})
				}
				area := ui.TextArea(ui.TextAreaProps{
					ID:                "editor",
					Style:             field,
					Value:             value,
					OnValueChange:     set,
					OnSelectionChange: onSelection,
				})
				if tc.inset == 0 {
					return area
				}
				return ui.Box.Style(row,
					ui.Box.Style(prompt, kitex.Text(">")),
					area,
				)
			})
			h := uitest.Render(t, app(), termtest.Config{Width: width + 1 + tc.inset, Height: 5})
			area, ok := h.GetNodeByID("editor").(*element.TextAreaElement)
			if !ok {
				t.Fatal("missing textarea")
			}
			const input = "abcdxyefghxyz"
			for i, ch := range input {
				h.Type(string(ch))
				n := i + 1
				box, ok := internaldom.GeometryFor(h.Document()).ContentRect(area)
				if !ok || box.Size.Width <= 0 || int(box.Origin.X) != tc.inset {
					t.Fatalf("after %d keys: unexpected content box %+v", n, box)
				}
				cols := int(box.Size.Width)
				if cols != width && i == 0 {
					t.Errorf("content width = %d, want %d", cols, width)
				}
				if value != input[:n] || selection != [2]int{n, n} {
					t.Fatalf("after %d keys: value %q, selection %v", n, value, selection)
				}
				got := h.Env.Backend.CursorState()
				x, y := tc.inset+i%cols+1, i/cols
				if !got.Visible || got.X != x || got.Y != y {
					t.Errorf("after %q: cursor %+v, want (%d,%d)", value, got, x, y)
				}
			}
		})
	}
}
