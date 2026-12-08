package backend

import (
	"testing"
	"unsafe"
)

// TestHotStructSizeBudgets guards per-cell terminal buffer structs against
// accidental padding growth across full-screen cell grids.
func TestHotStructSizeBudgets(t *testing.T) {
	if got := unsafe.Sizeof(Cell{}); got > 64 {
		t.Errorf("sizeof(Cell) = %d bytes, exceeds budget 64 bytes (check field alignment/padding)", got)
	}
}
