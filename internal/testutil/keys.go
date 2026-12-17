package testutil

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/key"
)

var names = map[string]rune{
	"menu":      key.KeyMenu,
	"f10":       key.KeyF10,
	"tab":       key.KeyTab,
	"enter":     key.KeyEnter,
	"backspace": key.KeyBackspace,
	"left":      key.KeyLeft,
	"right":     key.KeyRight,
	"up":        key.KeyUp,
	"down":      key.KeyDown,
	"home":      key.KeyHome,
	"end":       key.KeyEnd,
	"delete":    key.KeyDelete,
	"esc":       key.KeyEscape,
	"space":     key.KeySpace,
}

var modifiers = map[string]key.Mod{
	"ctrl":  key.ModCtrl,
	"alt":   key.ModAlt,
	"shift": key.ModShift,
	"meta":  key.ModMeta,
	"cmd":   key.ModSuper,
}

func TypeText(text string, send func(key.Key)) {
	for _, r := range text {
		send(key.Key{Code: r, Text: string(r)})
	}
}

func chordParts(action string) []string {
	if !strings.HasPrefix(action, "<") || !strings.HasSuffix(action, ">") {
		return nil
	}
	return strings.Split(action[1:len(action)-1], "+")
}

func PlayGfx(action string, send func(key.Key)) error {
	parts := chordParts(action)
	if parts == nil {
		TypeText(action, send)
		return nil
	}
	var k key.Key
	for _, part := range parts[:len(parts)-1] {
		part = strings.ToLower(part)
		mod, ok := modifiers[part]
		if !ok {
			return fmt.Errorf("unknown modifier %q", part)
		}
		k.Mod |= mod
	}
	name := strings.ToLower(parts[len(parts)-1])
	code, ok := names[name]
	if !ok {
		if utf8.RuneCountInString(name) != 1 {
			return fmt.Errorf("unknown key %q", name)
		}
		code, _ = utf8.DecodeRuneInString(name)
	}
	k.Code = code
	send(k)
	return nil
}

func TerminalKey(name string, mods ...key.Mod) key.Key {
	var k key.Key
	if code, ok := names[strings.ToLower(name)]; ok {
		k.Code = code
	} else if strings.ToLower(name) == "escape" {
		k.Code = key.KeyEscape
	} else if name != "" {
		k.Code, k.Text = rune(name[0]), name
	}
	for _, mod := range mods {
		k.Mod |= mod
	}
	return k
}

func PlayTerminal(action string, send func(key.Key)) {
	parts := chordParts(action)
	if parts == nil {
		TypeText(action, send)
		return
	}
	var mods key.Mod
	for _, part := range parts[:len(parts)-1] {
		name := strings.ToLower(strings.TrimSpace(part))
		switch name {
		case "control":
			name = "ctrl"
		case "option":
			name = "alt"
		case "cmd", "command", "super":
			name = "meta"
		}
		mods |= modifiers[name]
	}
	send(TerminalKey(parts[len(parts)-1], mods))
}
