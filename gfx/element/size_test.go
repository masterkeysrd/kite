package element_test

import (
	"testing"
	"unsafe"

	"github.com/masterkeysrd/kite/gfx/element"
)

// TestHotStructSizeBudgets guards per-node memory: default and intrinsic
// styles are shared pointers, so a ViewElement must not grow back to hold
// inline styles.
func TestHotStructSizeBudgets(t *testing.T) {
	tests := []struct {
		name string
		got  uintptr
		max  uintptr
	}{
		{"ViewElement", unsafe.Sizeof(element.ViewElement{}), 352},
	}
	for _, tc := range tests {
		t.Logf("sizeof(%s) = %d bytes", tc.name, tc.got)
		if tc.got > tc.max {
			t.Errorf("sizeof(%s) = %d bytes, exceeds budget %d bytes", tc.name, tc.got, tc.max)
		}
	}
}
