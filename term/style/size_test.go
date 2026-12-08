package style

import (
	"testing"
	"unsafe"
)

// TestHotStructSizeBudgets guards hot-path terminal style structs against
// accidental padding that bumps them into a larger Go allocator size class.
func TestHotStructSizeBudgets(t *testing.T) {
	tests := []struct {
		name string
		got  uintptr
		max  uintptr
	}{
		// Keep Computed <= 888 B so heap allocations (+8 B malloc header) stay in the 896 B size class.
		{"Computed", unsafe.Sizeof(Computed{}), 888},
	}
	for _, tc := range tests {
		if tc.got > tc.max {
			t.Errorf("sizeof(%s) = %d bytes, exceeds budget %d bytes (check field alignment/padding)", tc.name, tc.got, tc.max)
		}
	}
}
