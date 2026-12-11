package paint

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/style"
)

func TestColorConvertsStyleToBackend(t *testing.T) {
	tests := []struct {
		name string
		in   style.Color
		want backend.Color
	}{
		{"opaque white", style.RGBA(255, 255, 255, 255), backend.RGBA8(255, 255, 255, 255)},
		{"transparent", style.RGBA(10, 20, 30, 0), backend.RGBA8(10, 20, 30, 0)},
		{"channel", style.RGBA(255, 0, 0, 128), backend.RGBA8(255, 0, 0, 128)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := color(tc.in); got != tc.want {
				t.Errorf("color(%v) = %+v, want %+v", tc.in, got, tc.want)
			}
		})
	}
}
