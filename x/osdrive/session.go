package osdrive

import (
	"errors"
	"fmt"
	"strings"
)

// Point is a position in global screen points.
type Point struct{ X, Y float64 }

// Size is an extent in screen points.
type Size struct{ Width, Height float64 }

// Rect describes a screen region in points, not backing pixels.
type Rect struct {
	Origin Point
	Size   Size
}

// ErrUnsupported indicates that this platform lacks a desktop driver.
var ErrUnsupported = errors.New("osdrive: unsupported platform")

// Permissions reports the desktop's readiness for automation.
type Permissions struct{ Accessibility, ScreenRecording, Unlocked bool }

// ProcessGuard permits input only to the specified foreground process.
type ProcessGuard int

var _ Guard = ProcessGuard(0)

// Guard identifies the intended foreground application.
type Guard interface {
	// Frontmost runs on the caller's goroutine before each event and must fail closed.
	Frontmost() (bool, error)
}

// Config requires a foreground check even for single keystrokes.
type Config struct{ Guard Guard }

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

// MouseAction identifies a pointer transition.
type MouseAction uint8

const (
	// Click sends both button transitions.
	Click MouseAction = iota
	// Move repositions the pointer.
	Move
	// MouseDown depresses the button.
	MouseDown
	// MouseUp releases the button.
	MouseUp
	// Drag moves with the button down.
	Drag
)

// Button identifies a mouse button.
type Button uint8

const (
	// Left is the primary button.
	Left Button = iota
	// Right is the secondary button.
	Right
	// Middle is the center button.
	Middle
)

// MouseEvent uses global screen points, not backing pixels.
type MouseEvent struct {
	Position Point
	Button   Button
	Action   MouseAction
	Mod      Mod
	// Count is the click count for Click, MouseDown or MouseUp. Zero means one.
	Count int
}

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

func (s InputSource) matches(id string) bool {
	if s.ID != "" {
		return s.ID == id
	}

	return s.Kind != Current && source(id).Kind == s.Kind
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

// Mouse sends one pointer action.
func (s *Session) Mouse(e MouseEvent) error {
	if e.Action > Drag || e.Button > Middle || e.Count < 0 {
		return errors.New("osdrive: invalid mouse event")
	}
	if e.Count == 0 && e.Action != Move && e.Action != Drag {
		e.Count = 1
	}
	if e.Action != Click {
		return s.emit(event{mouse: &e, mod: e.Mod})
	}

	for i := range e.Count {
		for _, action := range [...]MouseAction{MouseDown, MouseUp} {
			part := e
			part.Count, part.Action = i+1, action
			if err := s.emit(event{mouse: &part, mod: e.Mod}); err != nil {
				return err
			}
		}
	}

	return nil
}

// InputSources lists enabled, selectable keyboard sources without opening
// a session, posting input or changing the active source.
func InputSources() ([]InputSource, error) { return sources(InputSource{}) }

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
	_, err := sources(src)

	return err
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
