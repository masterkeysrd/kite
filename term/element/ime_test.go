package element_test

import (
	"testing"

	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestTerminalIMEAnchor(t *testing.T) {
	for _, tc := range []struct {
		name  string
		field interface {
			element.Element
			SetSelectionRange(int, int)
		}
		offset, x, y int
	}{
		{"input", element.Input("a界b"), 4, 3, 0},
		{"textarea", element.TextArea("a\n界b"), 5, 2, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := termtest.New(t, termtest.Config{Width: 40, Height: 8})
			defer env.Close()
			env.Mount(tc.field)
			tc.field.Focus()
			tc.field.SetSelectionRange(tc.offset, tc.offset)
			env.Flush()
			got := env.Backend.CursorState()
			if !got.Visible || got.X != tc.x || got.Y != tc.y {
				t.Errorf("hardware cursor %+v, want (%d,%d)", got, tc.x, tc.y)
			}
		})
	}
}
