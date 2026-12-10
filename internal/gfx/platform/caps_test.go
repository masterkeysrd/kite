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

type capsFrameWindow struct{ capsBaseWindow }

func (capsFrameWindow) SetContentSize(float32, float32)                  {}
func (capsFrameWindow) SetSizeLimits(float32, float32, float32, float32) {}
func (capsFrameWindow) SetResizable(bool)                                {}
func (capsFrameWindow) Position() (geom.Point, bool)                     { return geom.Point{}, false }
func (capsFrameWindow) SetPosition(float32, float32)                     {}
func (capsFrameWindow) Center()                                          {}
func (capsFrameWindow) Display() (DisplayInfo, bool)                     { return DisplayInfo{}, false }
func (capsFrameWindow) SetAlwaysOnTop(bool)                              {}
func (capsFrameWindow) SetFullscreen(bool)                               {}
func (capsFrameWindow) Fullscreen() bool                                 { return false }
func (capsFrameWindow) Maximize()                                        {}
func (capsFrameWindow) Minimize()                                        {}
func (capsFrameWindow) Restore()                                         {}
func (capsFrameWindow) Maximized() bool                                  { return false }
func (capsFrameWindow) Minimized() bool                                  { return false }
func (capsFrameWindow) Focus()                                           {}
func (capsFrameWindow) RequestAttention()                                {}

type capsSizeOnlyWindow struct{ capsBaseWindow }

func (capsSizeOnlyWindow) SetContentSize(float32, float32)                  {}
func (capsSizeOnlyWindow) SetSizeLimits(float32, float32, float32, float32) {}
func (capsSizeOnlyWindow) SetResizable(bool)                                {}

func TestCapsOfWindowFrame(t *testing.T) {
	all := CapWindowSize | CapWindowPosition | CapDisplay | CapAlwaysOnTop |
		CapFullscreen | CapWindowState | CapActivation
	tests := []struct {
		name string
		win  Window
		want Caps
		str  string
	}{
		{"size only", capsSizeOnlyWindow{}, CapWindowSize, "WindowSize"},
		{
			"full frame",
			capsFrameWindow{},
			all,
			"WindowSize|WindowPosition|Display|AlwaysOnTop|Fullscreen|WindowState|Activation",
		},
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

func TestCapsStringAllNamed(t *testing.T) {
	if len(capNames) != 24 {
		t.Fatalf("capNames has %d entries, want 24", len(capNames))
	}
	if got := CapActivation.String(); got != "Activation" {
		t.Fatalf("last cap = %q", got)
	}
	if got := CapHitTestRegions.String(); got != "HitTestRegions" {
		t.Fatalf("cap = %q", got)
	}
	if got := CapOverlayControls.String(); got != "OverlayControls" {
		t.Fatalf("cap = %q", got)
	}
	if got := CapChildPopupWindow.String(); got != "ChildPopupWindow" {
		t.Fatalf("cap = %q", got)
	}
}
