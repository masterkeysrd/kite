package render

import (
	"testing"
	"unsafe"
)

// TestHotStructSizeBudgets guards per-node memory: rarely used layout caches
// live behind a lazily allocated pointer, so BaseRender must stay small.
func TestHotStructSizeBudgets(t *testing.T) {
	tests := []struct {
		name string
		got  uintptr
		max  uintptr
	}{
		{"BaseRender", unsafe.Sizeof(BaseRender{}), 496},
	}
	for _, tc := range tests {
		t.Logf("sizeof(%s) = %d bytes", tc.name, tc.got)
		if tc.got > tc.max {
			t.Errorf("sizeof(%s) = %d bytes, exceeds budget %d bytes", tc.name, tc.got, tc.max)
		}
	}
}
