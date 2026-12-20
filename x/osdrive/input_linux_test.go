package osdrive

import (
	"testing"
	"unsafe"
)

func TestXNamesLayout(t *testing.T) {
	const (
		word       = unsafe.Sizeof(uintptr(0))
		groupsAt   = (5 + 16 + 32) * word // After components, vmods and indicators.
		keysAt     = groupsAt + xkbGroupCount*word
		stateBytes = 32
	)

	var names xNames
	if got := unsafe.Offsetof(names.groups); got != groupsAt {
		t.Errorf("groups offset %d, want %d", got, groupsAt)
	}
	if got := unsafe.Offsetof(names.keys); got != keysAt {
		t.Errorf("keys offset %d, want %d", got, keysAt)
	}
	if got := unsafe.Sizeof(xState{}); got != stateBytes {
		t.Errorf("xState size %d, want %d", got, stateBytes)
	}
}

func TestXkbMasks(t *testing.T) {
	if groupNamesMask != 1<<12 || keyNamesMask != 1<<9 || keySymbolsMask != 1<<1 {
		t.Errorf("masks %#x %#x %#x", groupNamesMask, keyNamesMask, keySymbolsMask)
	}
}
