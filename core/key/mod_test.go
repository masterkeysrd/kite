package key_test

import (
	"testing"

	"github.com/masterkeysrd/kite/core/key"
)

func TestModifierState(t *testing.T) {
	for name, bit := range map[string]key.Mod{
		"Control":    key.ModCtrl,
		"Shift":      key.ModShift,
		"Alt":        key.ModAlt,
		"Meta":       key.ModMeta,
		"Hyper":      key.ModHyper,
		"Super":      key.ModSuper,
		"CapsLock":   key.ModCapsLock,
		"NumLock":    key.ModNumLock,
		"ScrollLock": key.ModScrollLock,
	} {
		if !bit.ModifierState(name) || key.Mod(0).ModifierState(name) {
			t.Errorf("incorrect %s mapping", name)
		}
	}
	if key.ModAlt.ModifierState("AltGraph") || key.ModMeta.ModifierState("Super") {
		t.Error("untracked modifiers should be false")
	}
}
