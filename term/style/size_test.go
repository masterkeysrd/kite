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
		// Keep Style <= 368 B so heap allocations (+8 B malloc header) stay in the 384 B size class.
		{"Style", unsafe.Sizeof(Style{}), 368},
	}
	for _, tc := range tests {
		t.Logf("sizeof(%s) = %d bytes", tc.name, tc.got)
		if tc.got > tc.max {
			t.Errorf("sizeof(%s) = %d bytes, exceeds budget %d bytes (check field alignment/padding)", tc.name, tc.got, tc.max)
		}
	}
}
