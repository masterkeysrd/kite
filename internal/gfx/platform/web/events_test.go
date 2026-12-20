package web

import (
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestNamedKeys(t *testing.T) {
	for name, wantCode := range namedKeys {
		raw := translateKey(name, "", 0, true, true)
		if raw == nil || raw.Code != wantCode || !raw.IsRepeat || !raw.Up {
			t.Fatalf("%s release: %+v", name, raw)
		}
	}
}

func TestKeyboardShortcuts(t *testing.T) {
	for _, letter := range "cxva" {
		physicalCode := "Key" + strings.ToUpper(string(letter))
		for _, modifier := range []key.Mod{key.ModCtrl, key.ModMeta} {
			raw := translateKey(string(letter), physicalCode, modifier, false, false)
			if raw == nil || raw.Mod != modifier || raw.Text != "" || raw.BaseCode != letter {
				t.Fatalf("shortcut %v + %c: %+v", modifier, letter, raw)
			}
		}
	}
}

func TestPrintableKey(t *testing.T) {
	printable := translateKey("雪", "", 0, false, false)
	if printable == nil || printable.Text != "雪" {
		t.Fatalf("Unicode key: %+v", printable)
	}

	deadKey := translateKey("Dead", "", 0, false, false)
	if deadKey != nil {
		t.Fatalf("unexpected dead key: %+v", deadKey)
	}
}

func TestModifiers(t *testing.T) {
	want := key.ModShift | key.ModCtrl | key.ModAlt | key.ModMeta
	if got := modifiers(true, true, true, true); got != want {
		t.Fatalf("modifiers: %v, want %v", got, want)
	}
}

func TestMouseActions(t *testing.T) {
	want := map[string]mouse.Action{
		"mousedown": mouse.ActionDown, "mouseup": mouse.ActionUp,
		"mousemove": mouse.ActionMove, "wheel": mouse.ActionWheel,
	}
	for _, binding := range mouseBindings {
		if action, ok := want[binding.name]; !ok || binding.action != action {
			t.Errorf("unexpected binding: %+v", binding)
		}
		delete(want, binding.name)
	}
	if len(want) != 0 {
		t.Errorf("missing bindings: %v", want)
	}
}

func TestDropBindings(t *testing.T) {
	want := map[string]backend.DropPhase{
		"dragenter": backend.DropEnter,
		"dragover":  backend.DropOver,
		"dragleave": backend.DropLeave,
		"drop":      backend.DropPerform,
	}
	for _, binding := range dropBindings {
		if phase, ok := want[binding.name]; !ok || binding.phase != phase {
			t.Errorf("unexpected binding: %+v", binding)
		}

		delete(want, binding.name)
	}

	if len(want) != 0 {
		t.Errorf("missing bindings: %v", want)
	}
}

func TestMouseButtons(t *testing.T) {
	wantButtons := []mouse.Button{
		mouse.ButtonLeft,
		mouse.ButtonMiddle,
		mouse.ButtonRight,
		mouse.ButtonNone,
	}

	for browserButton, want := range wantButtons {
		if got := mouseButton(browserButton); got != want {
			t.Errorf("button %d: %v, want %v", browserButton, got, want)
		}
	}
}

func TestFormatWebOpacity(t *testing.T) {
	for _, tc := range []struct {
		opacity float32
		want    string
	}{
		{0, "0"},
		{0.25, "0.25"},
		{0.5, "0.5"},
		{0.75, "0.75"},
		{1, ""},
		{1.5, ""},
		{-1, "0"},
	} {
		if got := formatWebOpacity(tc.opacity); got != tc.want {
			t.Errorf("formatWebOpacity(%v) = %q, want %q", tc.opacity, got, tc.want)
		}
	}
}
