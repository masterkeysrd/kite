package style

import (
	"testing"
	"unsafe"
)

// TestHotStructSizeBudgets guards hot-path style structs against accidental
// field-ordering padding that bumps them into a larger Go allocator size class.
func TestHotStructSizeBudgets(t *testing.T) {
	tests := []struct {
		name string
		got  uintptr
		max  uintptr
	}{
		{"Style", unsafe.Sizeof(Style{}), 280},
		{"Computed", unsafe.Sizeof(Computed{}), 384},
		{"ScrollbarStyle", unsafe.Sizeof(ScrollbarStyle{}), 40},
	}
	for _, tc := range tests {
		t.Logf("sizeof(%s) = %d bytes", tc.name, tc.got)
		if tc.got > tc.max {
			t.Errorf("sizeof(%s) = %d bytes, exceeds budget %d bytes (check field alignment/padding)", tc.name, tc.got, tc.max)
		}
	}
}
