package platform

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
)

type capsBaseWindow struct{ Window }

type capsIMEWindow struct{ capsBaseWindow }

func (capsIMEWindow) SetIMECaretRect(geom.Rect, bool) {}

type capsBackdropWindow struct{ capsIMEWindow }

func (capsBackdropWindow) BackdropActive() bool            { return false }
func (capsBackdropWindow) SetBackdrop(theme.Backdrop) bool { return false }

type capsMenuWindow struct{ capsBaseWindow }

func (capsMenuWindow) SetAppMenu(menu.Menu) {}
func (capsMenuWindow) HasAppMenuHost() bool { return false }
func (capsMenuWindow) ShowWindowMenu(x, y float32) bool {
	return false
}

type capsReportedWindow struct{ capsMenuWindow }

func (capsReportedWindow) Capabilities() Caps { return 0 }

func TestCapsOf(t *testing.T) {
	tests := []struct {
		name string
		win  Window
		want Caps
		str  string
	}{
		{"nil", nil, 0, "none"},
		{"bare", capsBaseWindow{}, 0, "none"},
		{"ime", capsIMEWindow{}, CapIME, "IME"},
		{"ime+backdrop", capsBackdropWindow{}, CapIME | CapBackdrop, "IME|Backdrop"},
		{"menus", capsMenuWindow{}, CapAppMenu | CapWindowMenu, "AppMenu|WindowMenu"},
		{"reporter overrides", capsReportedWindow{}, 0, "none"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CapsOf(tc.win)
			if got != tc.want {
				t.Fatalf("CapsOf = %v, want %v", got, tc.want)
			}
			if got.String() != tc.str {
				t.Fatalf("String = %q, want %q", got.String(), tc.str)
			}
		})
	}
}

func TestCapsHas(t *testing.T) {
	c := CapIME | CapPanel
	tests := []struct {
		name string
		arg  Caps
		want bool
	}{
		{"single present", CapIME, true},
		{"both present", CapIME | CapPanel, true},
		{"absent", CapTheme, false},
		{"partially present", CapIME | CapTheme, false},
		{"empty", 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := c.Has(tc.arg); got != tc.want {
				t.Fatalf("Has(%v) = %v, want %v", tc.arg, got, tc.want)
			}
		})
	}
}

func TestCapsStringAllNamed(t *testing.T) {
	if len(capNames) != 17 {
		t.Fatalf("capNames has %d entries, want 17", len(capNames))
	}
	if got := CapHitTestRegions.String(); got != "HitTestRegions" {
		t.Fatalf("last cap = %q", got)
	}
	if got := CapOverlayControls.String(); got != "OverlayControls" {
		t.Fatalf("cap = %q", got)
	}
	if got := CapChildPopupWindow.String(); got != "ChildPopupWindow" {
		t.Fatalf("cap = %q", got)
	}
}
