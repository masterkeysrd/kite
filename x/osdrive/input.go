package osdrive

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// KeyAction selects both transitions or one.
type KeyAction uint8

const (
	// Press sends down followed by up.
	Press KeyAction = iota
	// Down depresses a key.
	Down
	// Up releases a key.
	Up
)

// TypeMode selects how the OS receives text.
type TypeMode uint8

const (
	// Keys sends US physical positions through the active layout and IME.
	Keys TypeMode = iota
	// Unicode attaches the literal text to keyboard events.
	Unicode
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

// Kind identifies an input source family.
type Kind uint8

const (
	// Current leaves the active source unchanged.
	Current Kind = iota
	// Default requests an ABC or US layout.
	Default
	// Japanese requests Hiragana.
	Japanese
	// Pinyin requests simplified Chinese Pinyin.
	Pinyin
	// Korean requests two-set Hangul.
	Korean
)

// InputSource selects by exact system ID when set, otherwise by Kind.
type InputSource struct {
	Kind Kind
	ID   string
}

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

type event struct {
	code    uint16
	mod     Mod
	action  KeyAction
	literal string
	mouse   *MouseEvent
	scroll  *ScrollEvent
}

// Session owns the original input source until Close.
type Session struct {
	guard   Guard
	send    func(event) error
	restore func() error
	choose  func(InputSource) error
}

// Open captures the original source without posting any events.
func Open(cfg Config) (*Session, error) {
	if cfg.Guard == nil {
		return nil, errors.New("osdrive: guard required")
	}

	return open(cfg.Guard)
}

// Close restores the input source and disables further input. It is idempotent.
func (s *Session) Close() error {
	if s.restore == nil {
		return nil
	}
	restore := s.restore
	s.restore = nil
	s.send = nil

	return restore()
}

func (s *Session) emit(e event) error {
	if s.send == nil {
		return errors.New("osdrive: closed")
	}
	ok, err := s.guard.Frontmost()
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("osdrive: target not frontmost")
	}

	return s.send(e)
}

func (s *Session) keyboard(e event) error {
	if e.action == Press {
		e.action = Down
		if err := s.emit(e); err != nil {
			return err
		}
		e.action = Up
	}

	return s.emit(e)
}

// Key sends a physical key with its modifiers.
func (s *Session) Key(k Key, a KeyAction) error {
	code, mod, ok := physical(k.Code)
	if !ok || a > Up {
		return fmt.Errorf("osdrive: unsupported key/action %v/%d", k, a)
	}

	return s.keyboard(event{code: code, mod: mod | k.Mod, action: a})
}

// Type sends a sequence of keystrokes, stopping on the first error.
func (s *Session) Type(text string, m TypeMode) error {
	for _, r := range text {
		var err error
		switch m {
		case Keys:
			err = s.Key(Key{Code: Code(r)}, Press)
		case Unicode:
			err = s.keyboard(event{literal: string(r)})
		default:
			return errors.New("osdrive: unknown typing mode")
		}
		if err != nil {
			return err
		}
	}

	return nil
}

// InputSources lists enabled, selectable keyboard sources.
func (s *Session) InputSources() ([]InputSource, error) { return InputSources() }

// SelectInputSource selects an enabled keyboard source.
func (s *Session) SelectInputSource(src InputSource) error {
	if s.restore == nil {
		return errors.New("osdrive: closed")
	}
	if src == (InputSource{}) {
		return nil
	}
	if s.choose != nil {
		return s.choose(src)
	}
	_, err := sources(src)

	return err
}

func (s InputSource) matches(id string) bool {
	if s.ID != "" {
		return s.ID == id
	}

	return s.Kind != Current && source(id).Kind == s.Kind
}

// InputSources lists enabled, selectable keyboard sources without opening
// a session, posting input or changing the active source.
func InputSources() ([]InputSource, error) { return sources(InputSource{}) }

func source(id string) InputSource {
	s := InputSource{ID: id}
	switch id {
	case "com.apple.keylayout.ABC", "com.apple.keylayout.US":
		s.Kind = Default
	case "com.apple.inputmethod.Kotoeri.RomajiTyping.Japanese",
		"com.apple.inputmethod.Kotoeri.Japanese":
		s.Kind = Japanese
	case "com.apple.inputmethod.SCIM.ITABC", "com.apple.inputmethod.SCIM.Pinyin":
		s.Kind = Pinyin
	case "com.apple.inputmethod.Korean.2SetKorean":
		s.Kind = Korean
	}

	return s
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

func physical(r Code) (uint16, Mod, bool) {
	const plain = "asdfhgzxcv\x00bqweryt123465=97-80]ou[ip\rlj'k;\\,/nm.\t `"
	const shifted = "ASDFHGZXCV\x00BQWERYT!@#$^%+(&_*)}OU{IP\x00LJ\"K:|<?NM>\x00 ~"
	if r == ' ' {
		return 49, 0, true
	}
	if r == '\n' {
		r = Enter
	}
	if r > 0 {
		if i := strings.IndexRune(plain, rune(r)); i >= 0 {
			return uint16(i), 0, true
		}
		if i := strings.IndexRune(shifted, rune(r)); i >= 0 {
			return uint16(i), Shift, true
		}
	}
	code, ok := map[Code]uint16{
		Backspace: 51, Escape: 53, Home: 115, PageUp: 116, Delete: 117, End: 119, PageDown: 121,
		ArrowLeft: 123, ArrowRight: 124, ArrowDown: 125, ArrowUp: 126,
		LeftCommand: 55, LeftShift: 56, LeftOption: 58, LeftControl: 59,
		RightCommand: 54, RightShift: 60, RightOption: 61, RightControl: 62,
		F1: 122, F2: 120, F3: 99, F4: 118, F5: 96, F6: 97,
		F7: 98, F8: 100, F9: 101, F10: 109, F11: 103, F12: 111,
	}[r]

	return code, 0, ok
}
