package gpu

import (
	"testing"
	"unsafe"
)

// TestHotStructSizeBudgets guards per-draw-command GPU structs against
// accidental padding growth in the scene command buffers.
func TestHotStructSizeBudgets(t *testing.T) {
	tests := []struct {
		name string
		got  uintptr
		max  uintptr
	}{
		{"Quad", unsafe.Sizeof(Quad{}), 80},
		{"GlyphInstance", unsafe.Sizeof(GlyphInstance{}), 64},
		{"Shadow", unsafe.Sizeof(Shadow{}), 64},
	}
	for _, tc := range tests {
		if tc.got > tc.max {
			t.Errorf("sizeof(%s) = %d bytes, exceeds budget %d bytes (check field alignment/padding)", tc.name, tc.got, tc.max)
		}
	}
}
