//go:build linux

package xkb

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/masterkeysrd/kite/core/key"
)

const (
	xkbContextNoFlags       = 0
	xkbKeymapFormatTextV1   = 1
	xkbKeymapCompileNoFlags = 0
	xkbStateModsEffective   = 1 << 3
)

// ErrUnavailable reports that libxkbcommon.so.0 could not be loaded.
var ErrUnavailable = errors.New("xkb: libxkbcommon.so.0 unavailable")

var lib struct {
	once sync.Once
	err  error

	contextNew           func(flags uint32) uintptr
	contextUnref         func(ctx uintptr)
	keymapNewFromString  func(ctx uintptr, str *byte, format, flags uint32) uintptr
	keymapNewFromNames   func(ctx, names uintptr, flags uint32) uintptr
	keymapUnref          func(keymap uintptr)
	stateNew             func(keymap uintptr) uintptr
	stateUnref           func(state uintptr)
	stateUpdateMask      func(state uintptr, depressed, latched, locked, depressedGroup, latchedGroup, lockedGroup uint32) uint32
	stateKeyGetOneSym    func(state uintptr, keycode uint32) uint32
	stateKeyGetUTF8      func(state uintptr, keycode uint32, buf *byte, size uintptr) int32
	stateModNameIsActive func(state uintptr, name *byte, component uint32) int32
}

var (
	modShift = cString("Shift")
	modCtrl  = cString("Control")
	modAlt   = cString("Mod1")
	modSuper = cString("Mod4")
)

func initLib() error {
	lib.once.Do(func() {
		var handle uintptr
		var err error
		for _, name := range []string{"libxkbcommon.so.0", "libxkbcommon.so"} {
			handle, err = purego.Dlopen(name, purego.RTLD_LAZY|purego.RTLD_LOCAL)
			if err == nil {
				break
			}
		}
		if err != nil {
			lib.err = fmt.Errorf("%w: %v", ErrUnavailable, err)
			return
		}
		bind := func(target any, sym string) {
			if lib.err != nil {
				return
			}
			addr, derr := purego.Dlsym(handle, sym)
			if derr != nil || addr == 0 {
				lib.err = fmt.Errorf("xkb: symbol %s unavailable: %w", sym, derr)
				return
			}
			purego.RegisterFunc(target, addr)
		}
		bind(&lib.contextNew, "xkb_context_new")
		bind(&lib.contextUnref, "xkb_context_unref")
		bind(&lib.keymapNewFromString, "xkb_keymap_new_from_string")
		bind(&lib.keymapNewFromNames, "xkb_keymap_new_from_names")
		bind(&lib.keymapUnref, "xkb_keymap_unref")
		bind(&lib.stateNew, "xkb_state_new")
		bind(&lib.stateUnref, "xkb_state_unref")
		bind(&lib.stateUpdateMask, "xkb_state_update_mask")
		bind(&lib.stateKeyGetOneSym, "xkb_state_key_get_one_sym")
		bind(&lib.stateKeyGetUTF8, "xkb_state_key_get_utf8")
		bind(&lib.stateModNameIsActive, "xkb_state_mod_name_is_active")
	})
	return lib.err
}

// Available reports whether libxkbcommon.so.0 was loaded successfully.
func Available() bool {
	return initLib() == nil
}

// State wraps an xkb_context, xkb_keymap, and xkb_state for translating keycodes.
type State struct {
	ctx    uintptr
	keymap uintptr
	state  uintptr
}

// NewContext creates an xkb State with an initialized context and no keymap yet.
func NewContext() (*State, error) {
	if err := initLib(); err != nil {
		return nil, err
	}
	ctx := lib.contextNew(xkbContextNoFlags)
	if ctx == 0 {
		return nil, errors.New("xkb: xkb_context_new failed")
	}
	return &State{ctx: ctx}, nil
}

// NewDefaultState creates an xkb State initialized with the system's default keymap.
func NewDefaultState() (*State, error) {
	s, err := NewContext()
	if err != nil {
		return nil, err
	}
	keymap := lib.keymapNewFromNames(s.ctx, 0, xkbKeymapCompileNoFlags)
	if keymap == 0 {
		s.Close()
		return nil, errors.New("xkb: xkb_keymap_new_from_names failed")
	}
	state := lib.stateNew(keymap)
	if state == 0 {
		lib.keymapUnref(keymap)
		s.Close()
		return nil, errors.New("xkb: xkb_state_new failed")
	}
	s.keymap = keymap
	s.state = state
	return s, nil
}

// LoadKeymapFromString compiles a text keymap (for example from a Wayland keymap fd)
// and replaces the active keymap and state.
func (s *State) LoadKeymapFromString(keymapData []byte) error {
	if s == nil {
		return errors.New("xkb: nil state")
	}
	if s.ctx == 0 {
		if err := initLib(); err != nil {
			return err
		}
		s.ctx = lib.contextNew(xkbContextNoFlags)
		if s.ctx == 0 {
			return errors.New("xkb: xkb_context_new failed")
		}
	}
	buf := make([]byte, len(keymapData)+1)
	copy(buf, keymapData)
	// Ensure NUL termination even if keymapData already contained trailing NULs.
	keymap := lib.keymapNewFromString(s.ctx, &buf[0], xkbKeymapFormatTextV1, xkbKeymapCompileNoFlags)
	runtime.KeepAlive(buf)
	if keymap == 0 {
		return errors.New("xkb: xkb_keymap_new_from_string failed")
	}
	state := lib.stateNew(keymap)
	if state == 0 {
		lib.keymapUnref(keymap)
		return errors.New("xkb: xkb_state_new failed")
	}
	if s.state != 0 {
		lib.stateUnref(s.state)
	}
	if s.keymap != 0 {
		lib.keymapUnref(s.keymap)
	}
	s.keymap = keymap
	s.state = state
	return nil
}

// UpdateMask updates depressed, latched, and locked modifiers and group indices.
func (s *State) UpdateMask(depressed, latched, locked, depressedGroup, latchedGroup, lockedGroup uint32) {
	if s == nil || s.state == 0 {
		return
	}
	lib.stateUpdateMask(s.state, depressed, latched, locked, depressedGroup, latchedGroup, lockedGroup)
}

// Modifiers returns the currently active Kite modifier flags from the XKB state.
func (s *State) Modifiers() key.Mod {
	if s == nil || s.state == 0 {
		return 0
	}
	active := func(name []byte) bool {
		v := lib.stateModNameIsActive(s.state, &name[0], xkbStateModsEffective)
		runtime.KeepAlive(name)
		return v > 0
	}
	return ModifiersFromMask(
		active(modShift),
		active(modCtrl),
		active(modAlt),
		active(modSuper),
	)
}

// TranslateKey translates an XKB keycode (evdev + 8 on Wayland, detail on X11) into key.Key.
func (s *State) TranslateKey(keycode uint32) key.Key {
	if s == nil || s.state == 0 {
		return key.Key{}
	}
	sym := lib.stateKeyGetOneSym(s.state, keycode)
	var buf [64]byte
	n := lib.stateKeyGetUTF8(s.state, keycode, &buf[0], unsafe.Sizeof(buf))
	var text string
	if n > 0 {
		if int(n) >= len(buf) {
			n = int32(len(buf) - 1)
		}
		text = string(buf[:n])
	}
	return TranslateKeysym(sym, text, s.Modifiers())
}

// Close releases the XKB state, keymap, and context.
func (s *State) Close() {
	if s == nil {
		return
	}
	if s.state != 0 {
		lib.stateUnref(s.state)
		s.state = 0
	}
	if s.keymap != 0 {
		lib.keymapUnref(s.keymap)
		s.keymap = 0
	}
	if s.ctx != 0 {
		lib.contextUnref(s.ctx)
		s.ctx = 0
	}
}

func cString(s string) []byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return b
}
