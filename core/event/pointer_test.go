package event_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

func TestNewPointerEventZeroValueDefaults(t *testing.T) {
	ev := event.NewPointerEvent(event.EventPointerDown, event.PointerEventInit{})

	if ev.Type() != event.EventPointerDown {
		t.Errorf("type = %q, want %q", ev.Type(), event.EventPointerDown)
	}
	if ev.Bubbles() || ev.Cancelable() || ev.Composed() {
		t.Errorf(
			"flags = %v/%v/%v, want all false",
			ev.Bubbles(), ev.Cancelable(), ev.Composed(),
		)
	}
	if ev.Width != 1 || ev.Height != 1 {
		t.Errorf("size = %vx%v, want 1x1", ev.Width, ev.Height)
	}
	if ev.IsTrusted() {
		t.Error("author-constructed event is trusted")
	}
	if ev.PointerID != 0 || ev.IsPrimary || ev.PointerType != "" {
		t.Errorf(
			"identity = %d/%v/%q, want zero",
			ev.PointerID, ev.IsPrimary, ev.PointerType,
		)
	}
}

func TestNewPointerEventExplicitExtent(t *testing.T) {
	ev := event.NewPointerEvent(event.EventPointerMove, event.PointerEventInit{
		Width:  12.5,
		Height: 3,
	})

	if ev.Width != 12.5 || ev.Height != 3 {
		t.Errorf("size = %vx%v, want 12.5x3", ev.Width, ev.Height)
	}
}

func TestNewPointerEventCopiesInit(t *testing.T) {
	related := new(internaldom.Target)
	point := geom.Point{X: 4, Y: 7}
	client := geom.Point{X: 1, Y: 2}
	ev := event.NewPointerEvent(event.EventPointerOver, event.PointerEventInit{
		Bubbles:            true,
		Cancelable:         true,
		Composed:           true,
		Screen:             point,
		Client:             client,
		Button:             mouse.ButtonRight,
		Buttons:            2,
		Mod:                key.ModShift,
		RelatedTarget:      related,
		PointerID:          9,
		Width:              2,
		Height:             3,
		Pressure:           0.5,
		TangentialPressure: -0.25,
		TiltX:              10,
		TiltY:              -20,
		Twist:              90,
		PointerType:        event.PointerPen,
		IsPrimary:          true,
	})

	if !ev.Bubbles() || !ev.Cancelable() || !ev.Composed() {
		t.Error("init flags were not applied")
	}
	if ev.Screen != point || ev.Client != client {
		t.Errorf("coordinates = %v/%v, want %v/%v", ev.Screen, ev.Client, point, client)
	}
	if ev.Button != mouse.ButtonRight || ev.Buttons != 2 || !ev.ShiftKey() {
		t.Errorf("mouse state = %v/%d/%v", ev.Button, ev.Buttons, ev.ShiftKey())
	}
	if ev.RelatedTarget != related {
		t.Error("related target was not copied")
	}
	if ev.PointerID != 9 || ev.Width != 2 || ev.Height != 3 {
		t.Errorf("identity = %d %vx%v", ev.PointerID, ev.Width, ev.Height)
	}
	if ev.Pressure != 0.5 || ev.TangentialPressure != -0.25 {
		t.Errorf("pressure = %v/%v", ev.Pressure, ev.TangentialPressure)
	}
	if ev.TiltX != 10 || ev.TiltY != -20 || ev.Twist != 90 {
		t.Errorf("orientation = %d/%d/%d", ev.TiltX, ev.TiltY, ev.Twist)
	}
	if ev.PointerType != event.PointerPen || !ev.IsPrimary {
		t.Errorf("type = %q primary=%v", ev.PointerType, ev.IsPrimary)
	}
}

func TestPointerEventConstants(t *testing.T) {
	for typ, want := range map[event.EventType]string{
		event.EventPointerOver:        "pointerover",
		event.EventPointerEnter:       "pointerenter",
		event.EventPointerDown:        "pointerdown",
		event.EventPointerMove:        "pointermove",
		event.EventPointerUp:          "pointerup",
		event.EventPointerCancel:      "pointercancel",
		event.EventPointerOut:         "pointerout",
		event.EventPointerLeave:       "pointerleave",
		event.EventGotPointerCapture:  "gotpointercapture",
		event.EventLostPointerCapture: "lostpointercapture",
	} {
		if string(typ) != want {
			t.Errorf("event type %q, want %q", typ, want)
		}
	}
	for typ, want := range map[event.PointerType]string{
		event.PointerMouse: "mouse",
		event.PointerPen:   "pen",
		event.PointerTouch: "touch",
	} {
		if string(typ) != want {
			t.Errorf("pointer type %q, want %q", typ, want)
		}
	}
}
