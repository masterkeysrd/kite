package key_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/key"
)

func TestKeyLocation(t *testing.T) {
	for code, want := range map[rune]key.KeyLocation{
		key.KeyLeft:       key.LocationStandard,
		key.KeyLeftCtrl:   key.LocationLeft,
		key.KeyLeftMeta:   key.LocationLeft,
		key.KeyRightAlt:   key.LocationRight,
		key.KeyRightSuper: key.LocationRight,
		key.KeyKpEnter:    key.LocationNumpad,
		key.KeyKpBegin:    key.LocationNumpad,
	} {
		if got := (key.Key{Code: code}).Location(); got != want {
			t.Errorf("code %d: location %d, want %d", code, got, want)
		}
	}
}

func TestKeyValues(t *testing.T) {
	for _, tc := range []struct {
		input key.Key
		value string
		code  string
	}{
		{input: key.Key{Code: 'a'}, value: "a", code: "KeyA"},
		{input: key.Key{Code: 'z', Mod: key.ModShift}, value: "Z", code: "KeyZ"},
		{input: key.Key{Code: 'a', Mod: key.ModCapsLock}, value: "A", code: "KeyA"},
		{
			input: key.Key{Code: 'a', Mod: key.ModShift | key.ModCapsLock},
			value: "a",
			code:  "KeyA",
		},
		{input: key.Key{Code: 'ф', BaseCode: 'a'}, value: "ф", code: "KeyA"},
		{input: key.Key{Code: '2'}, value: "2", code: "Digit2"},
		{input: key.Key{Code: '2', Text: "@", Mod: key.ModShift}, value: "@", code: "Digit2"},
		{input: key.Key{Text: "!"}, value: "!", code: "Digit1"},
		{input: key.Key{Code: key.KeySpace}, value: " ", code: "Space"},
		{input: key.Key{Code: key.KeyEnter}, value: "Enter", code: "Enter"},
		{input: key.Key{Code: key.KeyKpEnter}, value: "Enter", code: "NumpadEnter"},
		{input: key.Key{Code: key.KeyKpPlus}, value: "+", code: "NumpadAdd"},
		{input: key.Key{Code: key.KeyKp7}, value: "7", code: "Numpad7"},
		{input: key.Key{Code: key.KeyKpHome}, value: "Home", code: "Numpad7"},
		{input: key.Key{Code: key.KeyF1}, value: "F1", code: "F1"},
		{input: key.Key{Code: key.KeyF12}, value: "F12", code: "F12"},
		{input: key.Key{Code: key.KeyLeftCtrl}, value: "Control", code: "ControlLeft"},
		{input: key.Key{Code: key.KeyRightShift}, value: "Shift", code: "ShiftRight"},
		{input: key.Key{Code: key.KeyLeftSuper}, value: "Meta", code: "MetaLeft"},
		{input: key.Key{Code: key.KeyRightAlt}, value: "Alt", code: "AltRight"},
		{input: key.Key{Code: key.KeyDown}, value: "ArrowDown", code: "ArrowDown"},
		{input: key.Key{Code: key.KeyPgUp}, value: "PageUp", code: "PageUp"},
		{input: key.Key{Code: key.KeyEnd}, value: "End", code: "End"},
		{input: key.Key{}, value: "Unidentified", code: "Unidentified"},
	} {
		if got := tc.input.KeyValue(); got != tc.value {
			t.Errorf("%+v.KeyValue() = %q, want %q", tc.input, got, tc.value)
		}
		if got := tc.input.CodeValue(); got != tc.code {
			t.Errorf("%+v.CodeValue() = %q, want %q", tc.input, got, tc.code)
		}
	}
}
