package event_test

import (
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
