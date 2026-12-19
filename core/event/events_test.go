package event_test

import (
	"slices"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/key"
)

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
