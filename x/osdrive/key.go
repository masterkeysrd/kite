package osdrive

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Key identifies one physical key and any modifiers held with it.
type Key struct {
	Code Code
	Mod  Mod
}

// Mod is a combination of keyboard modifiers. Zero means none.
type Mod uint8

const (
	// Shift selects the shifted key position.
	Shift Mod = 1 << iota
	// Control is the Ctrl modifier.
	Control
	// Option is the macOS Option modifier.
	Option
	// Command is the macOS Command modifier.
	Command
	// Alt is another name for Option.
	Alt = Option
	// Super is another name for Command.
	Super = Command
)

// Code is a printable rune or a named key. Zero denotes no key.
type Code rune

// These keys also have character equivalents.
const (
	Enter     Code = '\r'
	Space     Code = ' '
	Tab       Code = '\t'
	Escape    Code = '\x1b'
	Backspace Code = '\b'
)

// Negative codes keep named keys distinct from every printable rune.
const (
	Delete Code = -1 - iota
	Home
	End
	PageUp
	PageDown
	ArrowLeft
	ArrowRight
	ArrowUp
	ArrowDown
	LeftShift
	RightShift
	LeftControl
	RightControl
	LeftOption
	RightOption
	LeftCommand
	RightCommand
	F1
	F2
	F3
	F4
	F5
	F6
	F7
	F8
	F9
	F10
	F11
	F12
)

var modifiers = map[string]Mod{
	"shift": Shift, "control": Control, "ctrl": Control,
	"option": Option, "alt": Alt, "command": Command, "cmd": Command, "super": Super,
}

var namedKeys = map[string]Code{
	"enter": Enter, "return": Enter, "space": Space, "tab": Tab, "escape": Escape, "esc": Escape,
	"backspace": Backspace, "delete": Delete, "home": Home, "end": End,
	"pageup": PageUp, "pagedown": PageDown,
	"left": ArrowLeft, "right": ArrowRight, "up": ArrowUp, "down": ArrowDown,
	"arrowleft": ArrowLeft, "arrowright": ArrowRight, "arrowup": ArrowUp, "arrowdown": ArrowDown,
	"shift": LeftShift, "leftshift": LeftShift, "rightshift": RightShift,
	"ctrl": LeftControl, "control": LeftControl,
	"leftcontrol": LeftControl, "rightcontrol": RightControl,
	"alt": LeftOption, "option": LeftOption, "leftoption": LeftOption, "rightoption": RightOption,
	"cmd": LeftCommand, "command": LeftCommand, "super": LeftCommand,
	"leftcommand": LeftCommand, "rightcommand": RightCommand,
	"f1": F1, "f2": F2, "f3": F3, "f4": F4, "f5": F5, "f6": F6,
	"f7": F7, "f8": F8, "f9": F9, "f10": F10, "f11": F11, "f12": F12,
}

// ParseKey parses a printable rune or named key with optional modifiers,
// such as "cmd+a", "ctrl+shift+left" or "alt++". Names are case-insensitive;
// a single rune retains its case. Session.Key checks physical availability.
func ParseKey(text string) (Key, error) {
	var mod Mod
	name := text
	for name != "+" {
		prefix, rest, ok := strings.Cut(name, "+")
		if !ok {
			break
		}
		m := modifiers[strings.ToLower(prefix)]
		if m == 0 || mod&m != 0 {
			return Key{}, fmt.Errorf("osdrive: invalid modifier %q in %q", prefix, text)
		}
		mod |= m
		name = rest
	}
	if code, ok := namedKeys[strings.ToLower(name)]; ok {
		return Key{Code: code, Mod: mod}, nil
	}
	r, n := utf8.DecodeRuneInString(name)
	if n == 0 || n != len(name) || !utf8.ValidString(name) || !unicode.IsPrint(r) {
		return Key{}, fmt.Errorf("osdrive: invalid key %q", text)
	}

	return Key{Code: Code(r), Mod: mod}, nil
}
