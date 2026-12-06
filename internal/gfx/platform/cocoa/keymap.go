package cocoa

import (
	"unicode"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/key"
	internalevent "github.com/masterkeysrd/kite/internal/event"
)

const (
	shiftFlag uint64 = 1 << (17 + iota)
	controlFlag
	optionFlag
	commandFlag
)

func modifiers(flags uint64) key.Mod {
	var mod key.Mod
	if flags&shiftFlag != 0 {
		mod |= key.ModShift
	}
	if flags&controlFlag != 0 {
		mod |= key.ModCtrl
	}
	if flags&optionFlag != 0 {
		mod |= key.ModAlt
	}
	if flags&commandFlag != 0 {
		mod |= key.ModSuper
	}
	return mod
}

var specialKeys = map[uint16]rune{
	0x24: key.KeyEnter,
	0x30: key.KeyTab,
	0x33: key.KeyBackspace,
	0x75: key.KeyDelete,
	0x35: key.KeyEscape,

	0x7b: key.KeyLeft,
	0x7c: key.KeyRight,
	0x7d: key.KeyDown,
	0x7e: key.KeyUp,
	0x73: key.KeyHome,
	0x77: key.KeyEnd,
	0x74: key.KeyPgUp,
	0x79: key.KeyPgDown,

	0x7a: key.KeyF1,
	0x78: key.KeyF2,
	0x63: key.KeyF3,
	0x76: key.KeyF4,
	0x60: key.KeyF5,
	0x61: key.KeyF6,
	0x62: key.KeyF7,
	0x64: key.KeyF8,
	0x65: key.KeyF9,
	0x6d: key.KeyF10,
	0x67: key.KeyF11,
	0x6f: key.KeyF12,
}

func translateKey(code uint16, chars, ignoringModifiers string, flags uint64) key.Key {
	k := key.Key{Mod: modifiers(flags)}
	if special, ok := specialKeys[code]; ok {
		k.Code = special
		return k
	}
	if code == 0x31 && chars == "" {
		chars = " "
	}
	text := chars
	shortcut := k.Mod&(key.ModCtrl|key.ModSuper) != 0
	if shortcut && ignoringModifiers != "" {
		text = ignoringModifiers
	}
	if text == "" {
		return k
	}
	r, n := utf8.DecodeRuneInString(text)
	k.Code = unicode.ToLower(r)
	if n < len(text) {
		k.Code = key.KeyExtended
	}
	if !shortcut && unicode.IsPrint(r) {
		k.Text = chars
	}
	if k.Mod == key.ModSuper && k.Code == 'a' {
		k.Mod |= key.ModCtrl
	}
	return k
}

// shouldInterpretKeyEvent reports whether keyDown: should route through AppKit's
// interpretKeyEvents: so macOS IME, dead-key accents, and CJK candidate windows
// handle composition while shortcuts and non-composing navigation keys dispatch
// directly to Kite.
func shouldInterpretKeyEvent(code uint16, flags uint64, hasMarkedText bool) bool {
	if flags&(controlFlag|commandFlag) != 0 {
		return false
	}
	if !hasMarkedText {
		if _, isSpecial := specialKeys[code]; isSpecial {
			return false
		}
	}
	return true
}

// classifyInsertedText converts text delivered by NSTextInputClient's
// insertText:replacementRange: into either a RawKey (plain single-rune typing)
// or RawPaste (IME commit, dead-key composition, multi-rune, or out-of-band
// insertion such as the emoji picker).
func classifyInsertedText(text string, wasMarked, inKeyDown bool, mod key.Mod, repeat bool) internalevent.RawInput {
	if text == "" {
		return nil
	}
	if !wasMarked && inKeyDown {
		r, size := utf8.DecodeRuneInString(text)
		if size == len(text) && unicode.IsPrint(r) {
			return &internalevent.RawKey{
				Key: key.Key{
					Code:     unicode.ToLower(r),
					Text:     text,
					Mod:      mod &^ key.ModAlt,
					IsRepeat: repeat,
				},
			}
		}
	}
	return &internalevent.RawPaste{Text: text}
}
