package cocoa

import (
	"testing"

	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestKeyTranslation(t *testing.T) {
	for _, tc := range []struct {
		name        string
		code        uint16
		chars, base string
		flags       uint64
		want        key.Key
	}{
		{"left", 0x7b, "", "", 0, key.Key{Code: key.KeyLeft}},
		{"right", 0x7c, "", "", 0, key.Key{Code: key.KeyRight}},
		{"down", 0x7d, "", "", 0, key.Key{Code: key.KeyDown}},
		{"up", 0x7e, "", "", 0, key.Key{Code: key.KeyUp}},
		{"return", 0x24, "\r", "", 0, key.Key{Code: key.KeyEnter}},
		{"tab", 0x30, "\t", "", 0, key.Key{Code: key.KeyTab}},
		{"backspace", 0x33, "", "", 0, key.Key{Code: key.KeyBackspace}},
		{"forward delete", 0x75, "", "", 0, key.Key{Code: key.KeyDelete}},
		{"space", 0x31, " ", " ", 0, key.Key{Code: key.KeySpace, Text: " "}},
		{"F12", 0x6f, "", "", 0, key.Key{Code: key.KeyF12}},
		{"shifted letter", 0, "A", "A", shiftFlag, key.Key{Code: 'a', Text: "A", Mod: key.ModShift}},
		{"UTF-8", 0, "界", "", 0, key.Key{Code: '界', Text: "界"}},
		{"copy", 8, "c", "c", commandFlag, key.Key{Code: 'c', Mod: key.ModSuper}},
		{"cut", 7, "x", "x", commandFlag, key.Key{Code: 'x', Mod: key.ModSuper}},
		{"paste", 9, "v", "v", commandFlag, key.Key{Code: 'v', Mod: key.ModSuper}},
		{
			name:  "select all",
			chars: "a",
			base:  "a",
			flags: commandFlag,
			want:  key.Key{Code: 'a', Mod: key.ModCtrl | key.ModSuper},
		},
		{
			name:  "control and option",
			code:  8,
			chars: "\x03",
			base:  "c",
			flags: controlFlag | optionFlag,
			want:  key.Key{Code: 'c', Mod: key.ModCtrl | key.ModAlt},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := translateKey(tc.code, tc.chars, tc.base, tc.flags); got != tc.want {
				t.Errorf("translated key = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestShouldInterpretKeyEvent(t *testing.T) {
	for _, tc := range []struct {
		name      string
		code      uint16
		flags     uint64
		hasMarked bool
		want      bool
	}{
		{"plain letter", 0x00, 0, false, true},
		{"option dead key", 0x0e, optionFlag, false, true},
		{"cmd+c bypasses IME", 0x08, commandFlag, false, false},
		{"cmd+v bypasses IME while composing", 0x09, commandFlag, true, false},
		{"ctrl+a bypasses IME", 0x00, controlFlag, false, false},
		{"arrow left without marked text bypasses IME", 0x7b, 0, false, false},
		{"enter without marked text bypasses IME", 0x24, 0, false, false},
		{"backspace without marked text bypasses IME", 0x33, 0, false, false},
		{"escape without marked text bypasses IME", 0x35, 0, false, false},
		{"tab without marked text bypasses IME", 0x30, 0, false, false},
		{"arrow down during composition goes to IME", 0x7d, 0, true, true},
		{"enter during composition goes to IME", 0x24, 0, true, true},
		{"escape during composition goes to IME", 0x35, 0, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldInterpretKeyEvent(tc.code, tc.flags, tc.hasMarked); got != tc.want {
				t.Errorf("shouldInterpretKeyEvent(0x%x, 0x%x, %v) = %v, want %v",
					tc.code, tc.flags, tc.hasMarked, got, tc.want)
			}
		})
	}
}

func TestClassifyInsertedText(t *testing.T) {
	if got := classifyInsertedText("", insertion{keyDown: true}); got != nil {
		t.Fatalf("empty text = %#v, want nil", got)
	}
	if got := classifyInsertedText("a", insertion{keyDown: true}); got == nil {
		t.Fatal("expected RawKey for single char")
	} else if rk, ok := got.(*backend.RawKeyEvent); !ok || rk.Code != 'a' || rk.Text != "a" {
		t.Fatalf("single char = %#v, want RawKey{Code:'a', Text:\"a\"}", got)
	}
	for _, tc := range []struct {
		text string
		ctx  insertion
	}{
		{"é", insertion{marked: true, keyDown: true}},
		{"", insertion{marked: true}},
		{"é", insertion{keyDown: true}},
		{"日本", insertion{keyDown: true}},
		{"😀", insertion{}},
	} {
		got := classifyInsertedText(tc.text, tc.ctx)
		if tc.ctx.marked {
			end, ok := got.(*backend.RawCompositionEvent)
			if !ok || end.Phase != backend.CompositionEnd || end.Commit != tc.text {
				t.Errorf("marked %q: got %#v, want composition end", tc.text, got)
			}
		} else if k, ok := got.(*backend.RawKeyEvent); !ok || k.Text != tc.text || k.Up {
			t.Errorf("unmarked %q: got %#v, want text key", tc.text, got)
		}
	}
}
