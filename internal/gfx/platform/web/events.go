package web

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/masterkeysrd/kite/core/key"
	"github.com/masterkeysrd/kite/core/mouse"
	"github.com/masterkeysrd/kite/gfx/backend"
)

// ErrUnsupportedPlatform is returned for operations unsupported on the current target.
var ErrUnsupportedPlatform = errors.New("gfx/platform/web: unsupported platform")

func composition(phase backend.CompositionPhase, text string) *backend.RawCompositionEvent {
	raw := &backend.RawCompositionEvent{Phase: phase}
	switch phase {
	case backend.CompositionUpdate:
		raw.Preedit, raw.Cursor = text, len(text)
	case backend.CompositionEnd:
		raw.Commit = text
	}

	return raw
}

var namedKeys = map[string]rune{
	"Enter":       key.KeyEnter,
	"Tab":         key.KeyTab,
	"Backspace":   key.KeyBackspace,
	"Delete":      key.KeyDelete,
	"Escape":      key.KeyEscape,
	"ArrowUp":     key.KeyUp,
	"ArrowDown":   key.KeyDown,
	"ArrowLeft":   key.KeyLeft,
	"ArrowRight":  key.KeyRight,
	"Home":        key.KeyHome,
	"End":         key.KeyEnd,
	"PageUp":      key.KeyPgUp,
	"PageDown":    key.KeyPgDown,
	"ContextMenu": key.KeyMenu,
	"F1":          key.KeyF1,
	"F2":          key.KeyF2,
	"F3":          key.KeyF3,
	"F4":          key.KeyF4,
	"F5":          key.KeyF5,
	"F6":          key.KeyF6,
	"F7":          key.KeyF7,
	"F8":          key.KeyF8,
	"F9":          key.KeyF9,
	"F10":         key.KeyF10,
	"F11":         key.KeyF11,
	"F12":         key.KeyF12,
}

func translateKey(name, code string, mod key.Mod, repeat, up bool) *backend.RawKeyEvent {
	k := key.Key{Mod: mod, IsRepeat: repeat}
	if value, ok := namedKeys[name]; ok {
		k.Code = value
	} else {
		r, n := utf8.DecodeRuneInString(name)
		if n == 0 || n != len(name) || !unicode.IsPrint(r) {
			return nil
		}
		k.Code = unicode.ToLower(r)
		if mod&(key.ModCtrl|key.ModMeta|key.ModAlt) == 0 && !up {
			k.Text = name
		}
		if letter, ok := strings.CutPrefix(code,
			"Key"); ok && len(letter) == 1 {
			k.BaseCode = unicode.ToLower(rune(letter[0]))
		}
	}
	return &backend.RawKeyEvent{Key: k, Up: up}
}

func modifiers(shift, ctrl, alt, meta bool) key.Mod {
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
	if meta {
		mod |= key.ModMeta
	}
	return mod
}

var mouseBindings = [...]struct {
	name   string
	action mouse.Action
}{
	{"mousedown", mouse.ActionDown},
	{"mouseup", mouse.ActionUp},
	{"mousemove", mouse.ActionMove},
	{"wheel", mouse.ActionWheel},
}

// dropBindings maps the browser drag events of an external drag to phases.
var dropBindings = [...]struct {
	name  string
	phase backend.DropPhase
}{
	{"dragenter", backend.DropEnter},
	{"dragover", backend.DropOver},
	{"dragleave", backend.DropLeave},
	{"drop", backend.DropPerform},
}

func mouseButton(button int) mouse.Button {
	switch button {
	case 0:
		return mouse.ButtonLeft
	case 1:
		return mouse.ButtonMiddle
	case 2:
		return mouse.ButtonRight
	default:
		return mouse.ButtonNone
	}
}

// formatWebOpacity converts a whole-window opacity in [0, 1] to the CSS
// opacity value applied to the canvas element. Fully opaque windows clear the
// inline style so the browser default applies.
func formatWebOpacity(opacity float32) string {
	if opacity >= 1 {
		return ""
	}
	if opacity < 0 {
		opacity = 0
	}
	return fmt.Sprintf("%g", float64(opacity))
}
