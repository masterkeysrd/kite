package backend

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
)

// capsReader is the part of [Window] these tests exercise: every window
// reports its caps explicitly through Capabilities.
type capsReader interface{ Capabilities() Caps }

type capsBaseWindow struct{}

func (capsBaseWindow) Capabilities() Caps { return 0 }

type capsIMEWindow struct{}

func (capsIMEWindow) Capabilities() Caps      { return CapIME }
func (capsSizeOnlyWindow) Capabilities() Caps { return CapWindowSize }
func (capsDragWindow) Capabilities() Caps     { return CapWindowControls }
func (capsFrameWindow) Capabilities() Caps {
	return CapTheme | CapOverlayControls | CapWindowSize | CapWindowPosition |
		CapDisplay | CapAlwaysOnTop | CapFullscreen | CapWindowState | CapActivation
}

func (capsIMEWindow) SetIMECaretRect(IMECaret) {}

type capsBackdropWindow struct{ capsIMEWindow }

func (capsBackdropWindow) Capabilities() Caps { return CapIME | CapBackdrop }

type capsMenuWindow struct{}

func (capsMenuWindow) SetAppMenu(menu.Menu) {}
func (capsMenuWindow) HasAppMenuHost() bool { return false }
func (capsMenuWindow) Capabilities() Caps   { return CapAppMenu | CapWindowMenu }

type capsReportedWindow struct{ capsMenuWindow }

func (capsReportedWindow) Capabilities() Caps { return 0 }

func TestCapabilities(t *testing.T) {
	tests := []struct {
		name string
		win  capsReader
		want Caps
		str  string
	}{
		{"empty set", nil, 0, "none"},
		{"bare", capsBaseWindow{}, 0, "none"},
		{"ime", capsIMEWindow{}, CapIME, "IME"},
		{"ime+backdrop", capsBackdropWindow{}, CapIME | CapBackdrop, "IME|Backdrop"},
		{"menus", capsMenuWindow{}, CapAppMenu | CapWindowMenu, "AppMenu|WindowMenu"},
		{"reporter overrides", capsReportedWindow{}, 0, "none"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var got Caps
			if tc.win != nil {
				got = tc.win.Capabilities()
			}
			if got != tc.want {
				t.Fatalf("Capabilities = %v, want %v", got, tc.want)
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

type capsFrameWindow struct{}

func (capsFrameWindow) SetContentSize(float32, float32)                  {}
func (capsFrameWindow) SetSizeLimits(float32, float32, float32, float32) {}
func (capsFrameWindow) SetResizable(bool)                                {}
func (capsFrameWindow) Position() (geom.Point, bool)                     { return geom.Point{}, false }
func (capsFrameWindow) SetPosition(float32, float32)                     {}
func (capsFrameWindow) Center()                                          {}
func (capsFrameWindow) Display() (DisplayInfo, bool)                     { return DisplayInfo{}, false }
func (capsFrameWindow) Theme() theme.Theme                               { return theme.Theme{} }
func (capsFrameWindow) HasOverlayControls() bool                         { return false }
func (capsFrameWindow) ControlsOnLeft() bool                             { return false }
func (capsFrameWindow) SafeInset() geom.Edges                            { return geom.Edges{} }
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

type capsSizeOnlyWindow struct{}

func (capsSizeOnlyWindow) SetContentSize(float32, float32)                  {}
func (capsSizeOnlyWindow) SetSizeLimits(float32, float32, float32, float32) {}
func (capsSizeOnlyWindow) SetResizable(bool)                                {}

func TestCapabilitiesWindowFrame(t *testing.T) {
	all := CapTheme | CapOverlayControls | CapWindowSize | CapWindowPosition |
		CapDisplay | CapAlwaysOnTop | CapFullscreen | CapWindowState | CapActivation
	tests := []struct {
		name string
		win  capsReader
		want Caps
		str  string
	}{
		{"size only", capsSizeOnlyWindow{}, CapWindowSize, "WindowSize"},
		{
			"full frame",
			capsFrameWindow{},
			all,
			"Theme|OverlayControls|WindowSize|WindowPosition|Display|" +
				"AlwaysOnTop|Fullscreen|WindowState|Activation",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.win.Capabilities()
			if got != tc.want {
				t.Fatalf("Capabilities = %v, want %v", got, tc.want)
			}
			if got.String() != tc.str {
				t.Fatalf("String = %q, want %q", got.String(), tc.str)
			}
		})
	}
}

type capsDragWindow struct{}

func (capsDragWindow) StartDrag()             {}
func (capsDragWindow) StartResize(ResizeEdge) {}

func TestCapabilitiesDragger(t *testing.T) {
	if got := (capsDragWindow{}).Capabilities(); got != CapWindowControls {
		t.Fatalf("Capabilities = %v, want WindowControls", got)
	}
}

func TestNewWindowIDIsUniqueAndNeverZero(t *testing.T) {
	seen := map[WindowID]bool{}
	for range 100 {
		id := NewWindowID()
		if id == 0 || seen[id] {
			t.Fatalf("window id %d is zero or was handed out twice", id)
		}
		seen[id] = true
	}
}

func TestCapsStringAllNamed(t *testing.T) {
	if len(capNames) != 24 {
		t.Fatalf("capNames has %d entries, want 24", len(capNames))
	}
	if got := CapCapture.String(); got != "Capture" {
		t.Fatalf("capture cap = %q", got)
	}
	if got := CapOutboundDrag.String(); got != "OutboundDrag" {
		t.Fatalf("outbound drag cap = %q", got)
	}
	if got := CapAccessibility.String(); got != "Accessibility" {
		t.Fatalf("last cap = %q", got)
	}
	if got := CapActivation.String(); got != "Activation" {
		t.Fatalf("activation cap = %q", got)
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
