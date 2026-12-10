package shell_test

import (
	"math"
	"testing"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

// Regression: the shortcut column was sized from a character-width estimate.
// When the real font was wider (Linux and Windows) the widest row's slot grew
// past the column and its shortcut no longer lined up with the others.
func TestShortcutColumnUsesMeasuredWidth(t *testing.T) {
	m := menu.New(
		menu.Item{ID: "a", Label: "A", Shortcut: "primary+r"},
		menu.Item{ID: "b", Label: "B", Shortcut: "primary+shift+c"},
		menu.Item{ID: "sub", Label: "Sub", Submenu: menu.New(menu.Item{ID: "x", Label: "X"})},
	)
	estimate := shell.ColumnsOf(m, "linux", nil)
	widest := menu.FormatShortcut("primary+shift+c", "linux")

	tests := []struct {
		name    string
		measure func(string, float32) float32
		want    func(float32) bool
	}{
		{
			name:    "no measurer keeps the estimate",
			measure: nil,
			want:    func(w float32) bool { return w == estimate.ShortcutWidth },
		},
		{
			name: "wider text widens the column to whole pixels",
			measure: func(s string, size float32) float32 {
				if size != shell.ShortcutFontSize {
					return 0
				}
				if s == widest {
					return estimate.ShortcutWidth + 7.25
				}
				return 10
			},
			want: func(w float32) bool {
				return w == float32(math.Ceil(float64(estimate.ShortcutWidth+7.25)))
			},
		},
		{
			name:    "narrower text never shrinks the column",
			measure: func(string, float32) float32 { return 1 },
			want:    func(w float32) bool { return w == estimate.ShortcutWidth },
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cols := shell.ColumnsOf(m, "linux", tc.measure)
			if !tc.want(cols.ShortcutWidth) {
				t.Errorf("ShortcutWidth = %v (estimate %v)", cols.ShortcutWidth, estimate.ShortcutWidth)
			}
			if cols.RightWidth < cols.ShortcutWidth {
				t.Errorf("RightWidth %v narrower than ShortcutWidth %v",
					cols.RightWidth, cols.ShortcutWidth)
			}
			if cols.ShortcutWidth != float32(math.Ceil(float64(cols.ShortcutWidth))) {
				t.Errorf("ShortcutWidth %v is not whole pixels", cols.ShortcutWidth)
			}
		})
	}
}
