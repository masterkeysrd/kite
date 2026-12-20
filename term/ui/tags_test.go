package ui

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/mouse"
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

func TestDraggableProp(t *testing.T) {
	env := termtest.New(t, termtest.Config{})
	root := CreateRoot(env.Document().Body())
	t.Cleanup(root.Unmount)

	for _, draggable := range []bool{true, false, true} {
		root.Render(Box(BoxProps{ID: "src", Draggable: draggable}, kitex.Text("Source")))
		env.Flush()

		src := env.GetNodeByID("src")
		if src.Draggable() != draggable {
			t.Fatalf("Draggable() = %v, want %v", src.Draggable(), draggable)
		}
	}
}

func TestPointerCaptureProps(t *testing.T) {
	var got []event.EventType

	record := func(ev *event.PointerEvent) { got = append(got, ev.Type()) }

	env := termtest.New(t, termtest.Config{})
	root := CreateRoot(env.Document().Body())
	t.Cleanup(root.Unmount)

	var src dom.Element

	root.Render(Box(BoxProps{
		ID: "src",
		OnPointerDown: func(ev *event.PointerEvent) {
			record(ev)

			if err := src.SetPointerCapture(ev.PointerID); err != nil {
				t.Errorf("SetPointerCapture = %v", err)
			}
		},
		OnGotPointerCapture:  record,
		OnPointerMove:        record,
		OnPointerUp:          record,
		OnLostPointerCapture: record,
	}, kitex.Text("Source")))
	env.Flush()

	src = env.GetNodeByID("src")

	env.MouseDown(1, 0, mouse.ButtonLeft)
	env.MouseMove(5, 5)
	env.MouseUp(5, 5, mouse.ButtonLeft)
	env.Flush()

	want := []event.EventType{
		event.EventPointerDown,
		event.EventGotPointerCapture,
		event.EventPointerMove,
		event.EventPointerUp,
		event.EventLostPointerCapture,
	}
	if !slices.Equal(got, want) {
		t.Errorf("events = %v, want %v", got, want)
	}
}

func TestDragAndDropProps(t *testing.T) {
	var got []event.EventType

	record := func(ev *event.DragEvent) { got = append(got, ev.Type()) }

	env := termtest.New(t, termtest.Config{})
	root := CreateRoot(env.Document().Body())
	t.Cleanup(root.Unmount)

	root.Render(Box(BoxProps{},
		Box(BoxProps{
			ID:          "src",
			Draggable:   true,
			OnDragStart: record,
			OnDragEnd:   record,
		}, kitex.Text("Source")),
		Box(BoxProps{
			ID:     "dst",
			OnDrop: record,
			OnDragOver: func(ev *event.DragEvent) {
				ev.PreventDefault()
				record(ev)
			},
		}, kitex.Text("Target")),
	))
	env.Flush()

	src := env.GetNodeByID("src")
	dst := env.GetNodeByID("dst")
	from, _ := src.GetBoundingClientRect()
	to, _ := dst.GetBoundingClientRect()

	env.MouseDown(int(from.Origin.X), int(from.Origin.Y), mouse.ButtonLeft)
	env.MouseMove(int(to.Origin.X), int(to.Origin.Y))
	env.MouseMove(int(to.Origin.X)+1, int(to.Origin.Y))
	env.MouseUp(int(to.Origin.X)+1, int(to.Origin.Y), mouse.ButtonLeft)
	env.Flush()

	for _, typ := range []event.EventType{
		event.EventDragStart,
		event.EventDragOver,
		event.EventDrop,
		event.EventDragEnd,
	} {
		if !slices.Contains(got, typ) {
			t.Errorf("%s did not fire; events = %v", typ, got)
		}
	}
}
