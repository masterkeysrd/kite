package layout

import (
	"testing"
	"unsafe"
)

// TestHotStructSizeBudgets guards hot-path layout structs against accidental
// padding that bumps them into a larger Go allocator size class.
func TestHotStructSizeBudgets(t *testing.T) {
	tests := []struct {
		name string
		got  uintptr
		max  uintptr
	}{
		{"Style", unsafe.Sizeof(Style{}), 288},
		{"Fragment", unsafe.Sizeof(Fragment{}), 160},
		{"ConstraintSpace", unsafe.Sizeof(ConstraintSpace{}), 48},
	}
	for _, tc := range tests {
		if tc.got > tc.max {
			t.Errorf("sizeof(%s) = %d bytes, exceeds budget %d bytes (check field alignment/padding)", tc.name, tc.got, tc.max)
		}
	}
}
