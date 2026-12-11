package paint

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/style"
)

func TestColorConvertsStyleToBackend(t *testing.T) {
	tests := []struct {
		name  string
		in    style.Color
		alpha float32
		want  backend.Color
	}{
		{"opaque white", style.RGBA(255, 255, 255, 255), 1, backend.RGBA8(255, 255, 255, 255)},
		{"transparent", style.RGBA(10, 20, 30, 0), 1, backend.RGBA8(10, 20, 30, 0)},
		{"half alpha multiplier", style.RGBA(0, 0, 0, 255), 0.5, backend.Color{A: 0.5}},
		{"zero alpha multiplier", style.RGBA(255, 0, 0, 255), 0, backend.Color{R: 1}},
		{"channel", style.RGBA(255, 0, 0, 128), 1, backend.RGBA8(255, 0, 0, 128)},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := color(tc.in, tc.alpha); got != tc.want {
				t.Errorf("color(%v, %v) = %+v, want %+v", tc.in, tc.alpha, got, tc.want)
			}
		})
	}
}
