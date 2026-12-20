package runtime

import (
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

func TestCanceledInputDefaults(t *testing.T) {
	e := New(Options{Width: 300, Height: 150, ScaleFactor: 1})
	e.Bind(new(gputest.Recorder))
	t.Cleanup(e.Close)
	button := element.Button(element.Span("press"))
	other := element.Button("other")
	root := element.Box(button, other)
	e.Mount(root)
	e.StepFrame()
	button.Focus()
	doc := button.OwnerDocument()
	if !doc.IsElementFocused(button) {
		t.Fatal("button not focused")
	}

	var downs, clicks, ups int
	root.AddEventListener(event.EventKeyDown, func(ev event.Event) {
		downs++
		ev.PreventDefault()
	})
	root.AddEventListener(event.EventClick, func(event.Event) { clicks++ })
	root.AddEventListener(event.EventMouseUp, func(event.Event) { ups++ })
	for _, typ := range []event.EventType{
		event.EventCopy, event.EventCut, event.EventPaste, event.EventContextMenu,
	} {
		root.AddEventListener(typ, func(ev event.Event) { t.Errorf("unexpected %s", ev.Type()) })
	}
	for _, code := range []rune{key.KeyEnter, key.KeySpace, key.KeyTab, key.KeyMenu} {
		e.SendKey(key.Key{Code: code})
	}
	for _, mod := range []key.Mod{key.ModCtrl, key.ModSuper} {
		for _, code := range "cxv" {
			e.SendKey(key.Key{Code: code, Mod: mod})
		}
	}
	if downs != 10 || clicks != 0 || !doc.IsElementFocused(button) {
		t.Fatalf("canceled keys: downs=%d clicks=%d focus=%T", downs, clicks, doc.ActiveElement())
	}

	other.Focus()
	cancel := root.AddEventListener(event.EventMouseDown, func(ev event.Event) {
		ev.PreventDefault()
	})
	e.SendMouse(10, 10, mouse.ButtonLeft, mouse.ActionDown)
	e.SendMouse(10, 10, mouse.ButtonLeft, mouse.ActionUp)
	if !doc.IsElementFocused(other) || clicks != 1 || ups != 1 {
		t.Fatalf("canceled press: clicks=%d ups=%d focus=%T", clicks, ups, doc.ActiveElement())
	}
	cancel.Cancel()
	e.SendMouse(10, 10, mouse.ButtonLeft, mouse.ActionDown)
	if !doc.IsElementFocused(button) {
		t.Fatal("press did not focus the enclosing button")
	}
}

func TestCursorOf(t *testing.T) {
	tests := []struct {
		name  string
		shape style.CursorShape
		want  backend.Cursor
	}{
		{"default", style.CursorDefault, backend.CursorDefault},
		{"pointer", style.CursorPointer, backend.CursorPointer},
		{"text", style.CursorText, backend.CursorText},
		{"not allowed", style.CursorNotAllowed, backend.CursorNotAllowed},
		{"grab", style.CursorGrab, backend.CursorGrab},
		{"resize ew", style.CursorResizeEW, backend.CursorResizeEW},
		{"resize ns", style.CursorResizeNS, backend.CursorResizeNS},
		{"unknown", style.CursorShape(200), backend.CursorDefault},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := cursorOf(tc.shape); got != tc.want {
				t.Errorf("cursorOf(%d) = %d, want %d", tc.shape, got, tc.want)
			}
			if tc.name != "unknown" && uint8(tc.shape) != uint8(tc.want) {
				t.Errorf("values diverge: style %d, backend %d", tc.shape, tc.want)
			}
		})
	}
}
