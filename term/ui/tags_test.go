package ui

import (
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

func TestTagStyle_NilTagGuards(t *testing.T) {
	s := style.S().Padding(1, 2).Bold(true)

	var nilContainer ContainerTag[BoxProps]
	if n := nilContainer.Style(s, kitex.Text("x")); n == nil || n.TagName() != "#empty" {
		t.Fatalf("nil ContainerTag.Style() = %v, want Empty()", n)
	}

	var nilLeaf LeafTag[InputProps]
	if n := nilLeaf.Style(s); n == nil || n.TagName() != "#empty" {
		t.Fatalf("nil LeafTag.Style() = %v, want Empty()", n)
	}
}

func TestInputOnBeforeInput(t *testing.T) {
	for _, cancel := range []bool{false, true} {
		name := "allows the edit"
		if cancel {
			name = "PreventDefault cancels the edit"
		}

		t.Run(name, func(t *testing.T) {
			var types []event.EventType
			var captured, bubbled *event.InputEvent
			var inputs int

			env := termtest.New(t, termtest.Config{})
			root := CreateRoot(env.Document().Body())
			t.Cleanup(root.Unmount)
			root.Render(Input(InputProps{
				OnBeforeInputCapture: func(ev *event.InputEvent) {
					types = append(types, ev.Type())
					captured = ev
				},
				OnBeforeInput: func(ev *event.InputEvent) {
					bubbled = ev
					if cancel {
						ev.PreventDefault()
					}
				},
				OnInput: func(*event.InputEvent) { inputs++ },
			}))
			env.Flush()

			field := env.Screen().GetByRole(dom.RoleTextbox, "")
			env.User().Type(field, "a")

			want, wantInputs := "a", 1
			if cancel {
				want, wantInputs = "", 0
			}
			domtest.Expect(t, field).ToHaveValue(want)
			if inputs != wantInputs {
				t.Errorf("input events = %d, want %d", inputs, wantInputs)
			}
			if captured == nil || captured != bubbled {
				t.Fatalf("capture %v and bubble %v must see the same event", captured, bubbled)
			}
			if captured.InputType != event.InputInsertText || captured.Data != "a" {
				t.Errorf("beforeinput = %q %q", captured.InputType, captured.Data)
			}
			if !captured.Cancelable() || len(types) != 1 {
				t.Errorf("beforeinput must be cancelable and fire once: %v", types)
			}
		})
	}
}
