package event_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/datatransfer"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
)

func TestDragEventTypes(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		typ  event.EventType
		want string
	}{
		{event.EventDragStart, "dragstart"},
		{event.EventDrag, "drag"},
		{event.EventDragEnter, "dragenter"},
		{event.EventDragOver, "dragover"},
		{event.EventDragLeave, "dragleave"},
		{event.EventDrop, "drop"},
		{event.EventDragEnd, "dragend"},
	} {
		if string(tc.typ) != tc.want {
			t.Errorf("event type = %q, want %q", tc.typ, tc.want)
		}
	}
}

func TestNewDragEvent(t *testing.T) {
	t.Parallel()

	supplied, _ := datatransfer.NewStore(datatransfer.ModeReadOnly)

	for _, tc := range []struct {
		name       string
		init       event.DragEventInit
		bubbles    bool
		cancelable bool
		composed   bool
		wantData   *datatransfer.DataTransfer
	}{
		{name: "zero init"},
		{
			name: "all flags",
			init: event.DragEventInit{
				Bubbles:    true,
				Cancelable: true,
				Composed:   true,
			},
			bubbles:    true,
			cancelable: true,
			composed:   true,
		},
		{
			name:     "supplied data",
			init:     event.DragEventInit{DataTransfer: supplied},
			wantData: supplied,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			ev := event.NewDragEvent(event.EventDragOver, tc.init)
			if ev.Type() != event.EventDragOver {
				t.Errorf("Type() = %q, want %q", ev.Type(), event.EventDragOver)
			}
			if ev.Bubbles() != tc.bubbles || ev.Cancelable() != tc.cancelable ||
				ev.Composed() != tc.composed {
				t.Errorf(
					"flags = %v/%v/%v, want %v/%v/%v",
					ev.Bubbles(), ev.Cancelable(), ev.Composed(),
					tc.bubbles, tc.cancelable, tc.composed,
				)
			}
			if ev.IsTrusted() {
				t.Error("author-constructed event is trusted")
			}
			if ev.DataTransfer() == nil {
				t.Fatal("DataTransfer() = nil")
			}
			if tc.wantData != nil && ev.DataTransfer() != tc.wantData {
				t.Error("DataTransfer() is not the supplied transfer")
			}
		})
	}
}

func TestNewDragEventDefaultDataIsReadWrite(t *testing.T) {
	t.Parallel()

	ev := event.NewDragEvent(event.EventDragStart, event.DragEventInit{})
	ev.DataTransfer().SetData("text/plain", "hello")

	if got := ev.DataTransfer().GetData("text/plain"); got != "hello" {
		t.Errorf("GetData = %q, want %q", got, "hello")
	}
}

func TestNewDragEventCopiesMouseFields(t *testing.T) {
	t.Parallel()

	ev := event.NewDragEvent(event.EventDragEnter, event.DragEventInit{
		Screen:  geom.Point{X: 5, Y: 6},
		Client:  geom.Point{X: 1, Y: 2},
		Button:  mouse.ButtonLeft,
		Buttons: 1,
		Mod:     key.ModShift,
	})

	if ev.Screen != (geom.Point{X: 5, Y: 6}) || ev.Client != (geom.Point{X: 1, Y: 2}) {
		t.Errorf("coordinates = %v/%v", ev.Screen, ev.Client)
	}
	if ev.Button != mouse.ButtonLeft || ev.Buttons != 1 || ev.Mods != key.ModShift {
		t.Errorf("buttons/mods = %v/%v/%v", ev.Button, ev.Buttons, ev.Mods)
	}
}
