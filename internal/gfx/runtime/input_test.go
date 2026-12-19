package runtime

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/style"
)

func TestCursorOf(t *testing.T) {
	tests := []struct {
		name  string
		shape style.CursorShape
		want  backend.Cursor
	}{
		{"default", style.CursorDefault, backend.CursorDefault},
		{"pointer", style.CursorPointer, backend.CursorPointer},
		{"text", style.CursorText, backend.CursorText},
		{"not allowed", style.CursorNotAllowed, backend.CursorNotAllowed},
		{"grab", style.CursorGrab, backend.CursorGrab},
		{"resize ew", style.CursorResizeEW, backend.CursorResizeEW},
		{"resize ns", style.CursorResizeNS, backend.CursorResizeNS},
		{"unknown", style.CursorShape(200), backend.CursorDefault},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := cursorOf(tc.shape); got != tc.want {
				t.Errorf("cursorOf(%d) = %d, want %d", tc.shape, got, tc.want)
			}
			if tc.name != "unknown" && uint8(tc.shape) != uint8(tc.want) {
				t.Errorf("values diverge: style %d, backend %d", tc.shape, tc.want)
			}
		})
	}
}
