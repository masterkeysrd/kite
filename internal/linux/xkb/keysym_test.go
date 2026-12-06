package xkb

import (
	"testing"

	"github.com/masterkeysrd/kite/core/key"
)

func TestTranslateKeysym(t *testing.T) {
	for _, tc := range []struct {
		name string
		sym  uint32
		text string
		mod  key.Mod
		want key.Key
	}{
		{"enter", KeySymReturn, "\r", 0, key.Key{Code: key.KeyEnter}},
		{"kp enter", KeySymKPEnter, "\r", 0, key.Key{Code: key.KeyEnter}},
		{"tab", KeySymTab, "\t", 0, key.Key{Code: key.KeyTab}},
		{"shift iso left tab", KeySymISOLeftTab, "", key.ModShift, key.Key{Code: key.KeyTab, Mod: key.ModShift}},
		{"backspace", KeySymBackSpace, "", 0, key.Key{Code: key.KeyBackspace}},
		{"delete", KeySymDelete, "", 0, key.Key{Code: key.KeyDelete}},
		{"escape", KeySymEscape, "", 0, key.Key{Code: key.KeyEscape}},
		{"left", KeySymLeft, "", 0, key.Key{Code: key.KeyLeft}},
		{"right", KeySymRight, "", 0, key.Key{Code: key.KeyRight}},
		{"up", KeySymUp, "", 0, key.Key{Code: key.KeyUp}},
		{"down", KeySymDown, "", 0, key.Key{Code: key.KeyDown}},
		{"home", KeySymHome, "", 0, key.Key{Code: key.KeyHome}},
		{"end", KeySymEnd, "", 0, key.Key{Code: key.KeyEnd}},
		{"pgup", KeySymPageUp, "", 0, key.Key{Code: key.KeyPgUp}},
		{"pgdown", KeySymPageDown, "", 0, key.Key{Code: key.KeyPgDown}},
		{"f1", KeySymF1, "", 0, key.Key{Code: key.KeyF1}},
		{"f12", KeySymF12, "", 0, key.Key{Code: key.KeyF12}},
		{"space", KeySymSpace, " ", 0, key.Key{Code: key.KeySpace, Text: " "}},
		{"space empty text", KeySymSpace, "", 0, key.Key{Code: key.KeySpace, Text: " "}},
		{"ctrl+space", KeySymSpace, "", key.ModCtrl, key.Key{Code: key.KeySpace, Mod: key.ModCtrl}},
		{"lowercase letter", 'a', "a", 0, key.Key{Code: 'a', Text: "a"}},
		{"shifted letter", 'A', "A", key.ModShift, key.Key{Code: 'a', Text: "A", Mod: key.ModShift}},
		{"utf8 text", 0x0100754c, "界", 0, key.Key{Code: '界', Text: "界"}},
		{"utf8 keysym without text", 0x0100754c, "", 0, key.Key{Code: '界', Text: "界"}},
		{"ctrl+c control byte", 'c', "\x03", key.ModCtrl, key.Key{Code: 'c', Mod: key.ModCtrl}},
		{"ctrl+shift+C", 'C', "\x03", key.ModCtrl | key.ModShift, key.Key{Code: 'c', Mod: key.ModCtrl | key.ModShift}},
		{"alt+x shortcut", 'x', "x", key.ModAlt, key.Key{Code: 'x', Mod: key.ModAlt}},
		{"super+v shortcut", 'v', "v", key.ModSuper, key.Key{Code: 'v', Mod: key.ModSuper}},
		{"multi-rune text", 0, "ab", 0, key.Key{Code: key.KeyExtended, Text: "ab"}},
		{"modifier only", 0xffe1, "", key.ModShift, key.Key{Mod: key.ModShift}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := TranslateKeysym(tc.sym, tc.text, tc.mod); got != tc.want {
				t.Errorf("TranslateKeysym(%#x, %q, %v) = %+v, want %+v", tc.sym, tc.text, tc.mod, got, tc.want)
			}
		})
	}
}

func TestModifiersFromX11State(t *testing.T) {
	got := ModifiersFromX11State(X11ShiftMask | X11ControlMask | X11Mod1Mask | X11Mod4Mask | X11LockMask)
	want := key.ModShift | key.ModCtrl | key.ModAlt | key.ModSuper
	if got != want {
		t.Errorf("ModifiersFromX11State = %v, want %v", got, want)
	}
}

func BenchmarkTranslateKeysym(b *testing.B) {
	b.Run("printable", func(b *testing.B) {
		b.ReportAllocs()
		var out key.Key
		for b.Loop() {
			out = TranslateKeysym('a', "a", 0)
		}
		_ = out
	})
	b.Run("special", func(b *testing.B) {
		b.ReportAllocs()
		var out key.Key
		for b.Loop() {
			out = TranslateKeysym(KeySymReturn, "\r", 0)
		}
		_ = out
	})
	b.Run("shortcut", func(b *testing.B) {
		b.ReportAllocs()
		var out key.Key
		for b.Loop() {
			out = TranslateKeysym('c', "\x03", key.ModCtrl)
		}
		_ = out
	})
	b.Run("utf8", func(b *testing.B) {
		b.ReportAllocs()
		var out key.Key
		for b.Loop() {
			out = TranslateKeysym(0x0100754c, "界", 0)
		}
		_ = out
	})
}
