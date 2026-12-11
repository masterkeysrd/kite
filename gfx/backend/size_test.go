package backend

import (
	"testing"
	"unsafe"
)

// TestHotStructSizeBudgets guards per-draw-command GPU structs against
// accidental padding growth in the list command buffers.
func TestHotStructSizeBudgets(t *testing.T) {
	tests := []struct {
		name string
		got  uintptr
		max  uintptr
	}{
		{"Rect", unsafe.Sizeof(Rect{}), 80},
		{"Glyph", unsafe.Sizeof(Glyph{}), 64},
		{"Shadow", unsafe.Sizeof(Shadow{}), 64},
	}
	for _, tc := range tests {
		if tc.got > tc.max {
			t.Errorf("sizeof(%s) = %d bytes, exceeds budget %d bytes (check field alignment/padding)", tc.name, tc.got, tc.max)
		}
	}
}
