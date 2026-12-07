//go:build ignore

package xkb

//gencabi:lib libxkbcommon.so.0 libxkbcommon.so
//gencabi:flags RTLD_LAZY|RTLD_LOCAL
//gencabi:struct xkbLib
type xkbABI interface {
	//gencabi:sym xkb_context_new
	contextNew(flags uint32) uintptr
	//gencabi:sym xkb_context_unref
	contextUnref(ctx uintptr)
	//gencabi:sym xkb_keymap_new_from_string
	keymapNewFromString(ctx uintptr, str *byte, format, flags uint32) uintptr
	//gencabi:sym xkb_keymap_new_from_names
	keymapNewFromNames(ctx, names uintptr, flags uint32) uintptr
	//gencabi:sym xkb_keymap_unref
	keymapUnref(keymap uintptr)
	//gencabi:sym xkb_state_new
	stateNew(keymap uintptr) uintptr
	//gencabi:sym xkb_state_unref
	stateUnref(state uintptr)
	//gencabi:sym xkb_state_update_mask
	stateUpdateMask(state uintptr, depressed, latched, locked, depressedGroup, latchedGroup, lockedGroup uint32) uint32
	//gencabi:sym xkb_state_key_get_one_sym
	stateKeyGetOneSym(state uintptr, keycode uint32) uint32
	//gencabi:sym xkb_state_key_get_utf8
	stateKeyGetUTF8(state uintptr, keycode uint32, buf *byte, size uintptr) int32
	//gencabi:sym xkb_state_mod_name_is_active
	stateModNameIsActive(state uintptr, name *byte, component uint32) int32
}
