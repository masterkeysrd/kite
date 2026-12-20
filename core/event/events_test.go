package event_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/key"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
)

func TestEventModifierState(t *testing.T) {
	mods := key.ModCtrl | key.ModSuper | key.ModNumLock
	keyboard := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: key.KeyKp0, Mod: mods})
	wheel := event.NewWheelEvent(geom.Point{}, 0, 1, mods)
	if keyboard.Location() != event.LocationNumpad {
		t.Error("missing keypad location")
	}
	for name, want := range map[string]bool{
		"Control": true,
		"Meta":    true,
		"Super":   true,
		"NumLock": true,
		"Shift":   false,
		"control": false,
	} {
		if keyboard.GetModifierState(name) != want || wheel.GetModifierState(name) != want {
			t.Errorf("modifier %s: want %v", name, want)
		}
	}
}

func TestUIEventValues(t *testing.T) {
	mods := key.ModCtrl | key.ModAlt | key.ModShift | key.ModSuper
	ke := event.NewKeyEvent(event.EventKeyDown, key.Key{Mod: mods, IsRepeat: true})
	if !ke.Repeat || !ke.CtrlKey() || !ke.AltKey() || !ke.ShiftKey() || !ke.MetaKey() {
		t.Error("missing repeat or keyboard modifiers")
	}
	letter := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: 'a', Text: "A"})
	if letter.KeyValue() != "A" || letter.CodeValue() != "KeyA" {
		t.Error("key event lost logical or physical key value")
	}

	w := event.NewWheelEvent(geom.Point{X: 2, Y: 3}, 1, -1, mods)
	w.Local = geom.Point{X: 1, Y: 2}
	if !w.CtrlKey() || !w.AltKey() || !w.ShiftKey() || !w.MetaKey() {
		t.Error("missing wheel modifiers")
	}
	if w.ClientX() != 2 || w.ClientY() != 3 || w.ScreenX() != 2 || w.ScreenY() != 3 ||
		w.OffsetX() != 1 || w.OffsetY() != 2 || w.DeltaMode != event.DeltaPixel || w.DeltaZ != 0 {
		t.Error("incorrect wheel coordinates or units")
	}
}

func TestRelatedTargetIsVisible(t *testing.T) {
	doc := internaldom.NewDocument()
	host := doc.CreateElement("button")
	root := doc.CreateElement("private")
	child := doc.CreateTextNode("inside")
	root.AppendChild(child)
	internaldom.AttachUARoot(host, root)
	if event.NewFocusEvent(event.EventBlur, child).RelatedTarget != host {
		t.Error("focus constructor exposed a closed subtree node")
	}
	for _, target := range []event.EventTarget{nil, host, new(internaldom.Target)} {
		if event.NewFocusEvent(event.EventFocus, target).RelatedTarget != target {
			t.Errorf("focus constructor changed visible target %T", target)
		}
	}
}

func TestKeyEvent_MatchString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		pattern string
		code    rune
		mods    key.Mod
		want    bool
	}{
		{"ctrl+c", 'c', key.ModCtrl, true},
		{"ctrl+d", 'd', key.ModCtrl, true},
		{"tab", key.KeyTab, 0, true},
		{"ctrl+i", key.KeyTab, 0, false},
		{"ctrl+i", 'i', key.ModCtrl, true},
		{"ctrl+s", 's', key.ModCtrl, true},
		{"ctrl+s", 's', 0, false},
		{"ctrl+shift+p", 'p', key.ModCtrl | key.ModShift, true},
		{"ctrl+shift+p", 'p', key.ModCtrl, false},
		{"alt+enter", key.KeyEnter, key.ModAlt, true},
		{"alt+enter", key.KeyEnter, key.ModCtrl, false},
		{"escape", key.KeyEscape, 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.pattern, func(t *testing.T) {
			t.Parallel()
			ke := event.NewKeyEvent(event.EventKeyDown, key.Key{Code: tc.code, Mod: tc.mods})
			if got := ke.MatchString(tc.pattern); got != tc.want {
				t.Errorf("KeyEvent(code=%q mods=%d).MatchString(%q) = %v, want %v",
					tc.code, tc.mods, tc.pattern, got, tc.want)
			}
		})
	}
}

func TestNewCloseRequestEvent(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		reason event.CloseReason
		name   string
	}{
		{event.CloseReasonUser, "user"},
		{event.CloseReasonQuit, "quit"},
		{event.CloseReason(9), "unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			ev := event.NewCloseRequestEvent(tc.reason)
			if ev.Type() != event.EventCloseRequest {
				t.Errorf("Type() = %q, want %q", ev.Type(), event.EventCloseRequest)
			}
			if ev.Reason != tc.reason || ev.Reason.String() != tc.name {
				t.Errorf("Reason = %v (%q), want %v (%q)", ev.Reason, ev.Reason, tc.reason, tc.name)
			}
			if ev.Bubbles() || ev.DefaultPrevented() {
				t.Errorf("Bubbles() = %v, DefaultPrevented() = %v, want false, false",
					ev.Bubbles(), ev.DefaultPrevented())
			}
			ev.PreventDefault()
			if !ev.DefaultPrevented() {
				t.Error("PreventDefault did not refuse the close request")
			}
		})
	}
}

func TestNewVisibilityEvent(t *testing.T) {
	t.Parallel()

	for _, visible := range []bool{true, false} {
		ev := event.NewVisibilityEvent(visible)
		if ev.Type() != event.EventVisibilityChange {
			t.Errorf("Type() = %q, want %q", ev.Type(), event.EventVisibilityChange)
		}
		if ev.Visible != visible {
			t.Errorf("Visible = %v, want %v", ev.Visible, visible)
		}
		if ev.Bubbles() {
			t.Errorf("Bubbles() = true, want false")
		}
	}
}

func TestClipboardEventWithoutProvider(t *testing.T) {
	for _, tc := range []struct {
		typ  event.EventType
		clip event.ClipboardType
	}{
		{typ: event.EventPaste, clip: event.ClipboardPaste},
		{typ: event.EventCopy, clip: event.ClipboardCopy},
		{typ: event.EventCut, clip: event.ClipboardCut},
	} {
		t.Run(string(tc.typ), func(t *testing.T) {
			e := event.NewClipboardEvent(tc.typ, tc.clip)
			e.SetText("original")
			e.Item["image/png"] = []byte("PNG")
			if got := e.Formats(); !slices.Equal(got, []string{"image/png", "text/plain"}) {
				t.Fatalf("formats = %v", got)
			}

			var data []byte
			e.Read("image/png").Then(func(b []byte) { data = b }, nil)
			if string(data) != "PNG" {
				t.Fatalf("read = %q", data)
			}
			data[0] = 'X'
			if string(e.Item["image/png"]) != "PNG" {
				t.Error("read returned a shared slice")
			}

			var failure error
			e.Read("text/html").Catch(func(err error) { failure = err })
			if failure == nil {
				t.Error("missing format should reject")
			}
		})
	}
}
