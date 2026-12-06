package xkb

import (
	"unicode"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/key"
)

// Standard X11 / XKB keysym constants from <xkbcommon/xkbcommon-keysyms.h>.
const (
	KeySymSpace      uint32 = 0x0020
	KeySymBackSpace  uint32 = 0xff08
	KeySymTab        uint32 = 0xff09
	KeySymLinefeed   uint32 = 0xff0a
	KeySymReturn     uint32 = 0xff0d
	KeySymPause      uint32 = 0xff13
	KeySymScrollLock uint32 = 0xff14
	KeySymEscape     uint32 = 0xff1b
	KeySymDelete     uint32 = 0xffff

	KeySymHome     uint32 = 0xff50
	KeySymLeft     uint32 = 0xff51
	KeySymUp       uint32 = 0xff52
	KeySymRight    uint32 = 0xff53
	KeySymDown     uint32 = 0xff54
	KeySymPageUp   uint32 = 0xff55
	KeySymPageDown uint32 = 0xff56
	KeySymEnd      uint32 = 0xff57
	KeySymBegin    uint32 = 0xff58

	KeySymSelect uint32 = 0xff60
	KeySymPrint  uint32 = 0xff61
	KeySymInsert uint32 = 0xff63
	KeySymMenu   uint32 = 0xff67
	KeySymFind   uint32 = 0xff68

	KeySymISOLeftTab uint32 = 0xfe20

	KeySymKPSpace    uint32 = 0xff80
	KeySymKPTab      uint32 = 0xff89
	KeySymKPEnter    uint32 = 0xff8d
	KeySymKPHome     uint32 = 0xff95
	KeySymKPLeft     uint32 = 0xff96
	KeySymKPUp       uint32 = 0xff97
	KeySymKPRight    uint32 = 0xff98
	KeySymKPDown     uint32 = 0xff99
	KeySymKPPageUp   uint32 = 0xff9a
	KeySymKPPageDown uint32 = 0xff9b
	KeySymKPEnd      uint32 = 0xff9c
	KeySymKPBegin    uint32 = 0xff9d
	KeySymKPInsert   uint32 = 0xff9e
	KeySymKPDelete   uint32 = 0xff9f

	KeySymF1  uint32 = 0xffbe
	KeySymF2  uint32 = 0xffbf
	KeySymF3  uint32 = 0xffc0
	KeySymF4  uint32 = 0xffc1
	KeySymF5  uint32 = 0xffc2
	KeySymF6  uint32 = 0xffc3
	KeySymF7  uint32 = 0xffc4
	KeySymF8  uint32 = 0xffc5
	KeySymF9  uint32 = 0xffc6
	KeySymF10 uint32 = 0xffc7
	KeySymF11 uint32 = 0xffc8
	KeySymF12 uint32 = 0xffc9
)

// X11 core state bitmasks used by XKeyEvent / XButtonEvent / XMotionEvent.
const (
	X11ShiftMask   uint32 = 1 << 0
	X11LockMask    uint32 = 1 << 1
	X11ControlMask uint32 = 1 << 2
	X11Mod1Mask    uint32 = 1 << 3 // Alt
	X11Mod4Mask    uint32 = 1 << 6 // Super
)

// ModifiersFromMask converts boolean modifier states to Kite's key.Mod bitmask.
func ModifiersFromMask(shift, ctrl, alt, super bool) key.Mod {
	var mod key.Mod
	if shift {
		mod |= key.ModShift
	}
	if ctrl {
		mod |= key.ModCtrl
	}
	if alt {
		mod |= key.ModAlt
	}
	if super {
		mod |= key.ModSuper
	}
	return mod
}

// ModifiersFromX11State converts an X11 event state mask to Kite's key.Mod bitmask.
func ModifiersFromX11State(state uint32) key.Mod {
	return ModifiersFromMask(
		state&X11ShiftMask != 0,
		state&X11ControlMask != 0,
		state&X11Mod1Mask != 0,
		state&X11Mod4Mask != 0,
	)
}

var specialKeysyms = map[uint32]rune{
	KeySymReturn:     key.KeyEnter,
	KeySymLinefeed:   key.KeyEnter,
	KeySymKPEnter:    key.KeyEnter,
	KeySymTab:        key.KeyTab,
	KeySymISOLeftTab: key.KeyTab,
	KeySymKPTab:      key.KeyTab,
	KeySymBackSpace:  key.KeyBackspace,
	KeySymDelete:     key.KeyDelete,
	KeySymKPDelete:   key.KeyDelete,
	KeySymEscape:     key.KeyEscape,

	KeySymLeft:       key.KeyLeft,
	KeySymKPLeft:     key.KeyLeft,
	KeySymRight:      key.KeyRight,
	KeySymKPRight:    key.KeyRight,
	KeySymUp:         key.KeyUp,
	KeySymKPUp:       key.KeyUp,
	KeySymDown:       key.KeyDown,
	KeySymKPDown:     key.KeyDown,
	KeySymHome:       key.KeyHome,
	KeySymKPHome:     key.KeyHome,
	KeySymEnd:        key.KeyEnd,
	KeySymKPEnd:      key.KeyEnd,
	KeySymPageUp:     key.KeyPgUp,
	KeySymKPPageUp:   key.KeyPgUp,
	KeySymPageDown:   key.KeyPgDown,
	KeySymKPPageDown: key.KeyPgDown,
	KeySymBegin:      key.KeyBegin,
	KeySymKPBegin:    key.KeyBegin,
	KeySymInsert:     key.KeyInsert,
	KeySymKPInsert:   key.KeyInsert,
	KeySymSelect:     key.KeySelect,
	KeySymPrint:      key.KeyPrintScreen,
	KeySymPause:      key.KeyPause,
	KeySymMenu:       key.KeyMenu,
	KeySymFind:       key.KeyFind,
	KeySymScrollLock: key.KeyScrollLock,

	KeySymF1:  key.KeyF1,
	KeySymF2:  key.KeyF2,
	KeySymF3:  key.KeyF3,
	KeySymF4:  key.KeyF4,
	KeySymF5:  key.KeyF5,
	KeySymF6:  key.KeyF6,
	KeySymF7:  key.KeyF7,
	KeySymF8:  key.KeyF8,
	KeySymF9:  key.KeyF9,
	KeySymF10: key.KeyF10,
	KeySymF11: key.KeyF11,
	KeySymF12: key.KeyF12,
}

// TranslateKeysym maps an XKB keysym, UTF-8 text string, and modifier bitmask
// to a normalized Kite key.Key, matching Cocoa keymap semantics.
func TranslateKeysym(sym uint32, text string, mod key.Mod) key.Key {
	k := key.Key{Mod: mod}
	if special, ok := specialKeysyms[sym]; ok {
		k.Code = special
		return k
	}

	shortcut := mod&(key.ModCtrl|key.ModSuper|key.ModAlt) != 0
	if sym == KeySymSpace || sym == KeySymKPSpace {
		k.Code = key.KeySpace
		if !shortcut {
			k.Text = " "
		}
		return k
	}

	if text != "" {
		r, n := utf8.DecodeRuneInString(text)
		if r != utf8.RuneError && unicode.IsPrint(r) {
			k.Code = unicode.ToLower(r)
			if n < len(text) {
				k.Code = key.KeyExtended
			}
			if !shortcut {
				k.Text = text
			}
			return k
		}
	}

	if r := keysymToRune(sym); r != 0 {
		k.Code = unicode.ToLower(r)
		if !shortcut && unicode.IsPrint(r) {
			k.Text = string(r)
		}
	}
	return k
}

func keysymToRune(sym uint32) rune {
	switch {
	case sym >= 0x0020 && sym <= 0x007e:
		return rune(sym)
	case sym >= 0x00a0 && sym <= 0x00ff:
		return rune(sym)
	case sym >= 0x01000100 && sym <= 0x0110ffff:
		return rune(sym & 0x00ffffff)
	default:
		return 0
	}
}
