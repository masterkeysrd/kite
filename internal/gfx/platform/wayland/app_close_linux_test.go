//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package wayland

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/linux/sni"
)

// Regression: closing the last window left Run polling forever, so the app
// hung and the compositor reported it as not responding.
func TestActiveWindowsReportsLastClose(t *testing.T) {
	tests := []struct {
		name     string
		closed   []bool
		trays    int
		wantLast bool
		wantOpen int
	}{
		{"no windows yet", nil, 0, false, 0},
		{"one open window", []bool{false}, 0, false, 1},
		{"last window closed", []bool{true}, 0, true, 0},
		{"one of two closed", []bool{true, false}, 0, false, 1},
		{"last window closed with a tray", []bool{true}, 1, false, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := &App{}
			for _, c := range tc.closed {
				w := &Window{}
				w.closed.Store(c)
				a.windows = append(a.windows, w)
			}
			for range tc.trays {
				a.trays = append(a.trays, &sni.Item{})
			}
			open, last := a.activeWindows()
			if last != tc.wantLast || len(open) != tc.wantOpen {
				t.Fatalf("activeWindows() = %d open, last %v; want %d open, last %v",
					len(open), last, tc.wantOpen, tc.wantLast)
			}
			if _, again := a.activeWindows(); again {
				t.Fatal("lastClosed reported twice for the same close")
			}
		})
	}
}
