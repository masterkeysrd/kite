package key

type Mod uint16

const (
	ModShift Mod = 1 << iota
	ModAlt
	ModCtrl
	ModMeta

	// Kitty Protocol modifiers (add 4 to the above)
	ModHyper
	ModSuper

	// Lock states
	ModCapsLock
	ModNumLock
	ModScrollLock
)

// ModifierState reports whether the case-sensitive UI Events modifier is
// active. Super also counts as Meta; untracked names return false.
func (m Mod) ModifierState(keyArg string) bool {
	switch keyArg {
	case "Control":
		return m&ModCtrl != 0
	case "Shift":
		return m&ModShift != 0
	case "Alt":
		return m&ModAlt != 0
	case "Meta":
		return m&(ModMeta|ModSuper) != 0
	case "Super":
		return m&ModSuper != 0
	case "Hyper":
		return m&ModHyper != 0
	case "CapsLock":
		return m&ModCapsLock != 0
	case "NumLock":
		return m&ModNumLock != 0
	case "ScrollLock":
		return m&ModScrollLock != 0
	default:
		return false
	}
}
