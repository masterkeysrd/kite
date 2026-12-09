package win32

import (
	"math"
	"testing"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

func TestCanUseWin32LayeredOpacity(t *testing.T) {
	tests := []struct {
		name    string
		exStyle uint32
		want    bool
	}{
		{"plain app window", wsExAppWindow, true},
		{"layered window", wsExAppWindow | wsExLayered, true},
		{"no redirection bitmap blocks layered opacity", wsExAppWindow | wsExNoRedirectionBitmap, false},
		{"no redirection bitmap + layered", wsExAppWindow | wsExNoRedirectionBitmap | wsExLayered, false},
		{"zero ex style", 0, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := canUseWin32LayeredOpacity(tc.exStyle); got != tc.want {
				t.Errorf("canUseWin32LayeredOpacity(0x%08X) = %v, want %v", tc.exStyle, got, tc.want)
			}
		})
	}
}

func TestWin32FrameMarginKind(t *testing.T) {
	tests := []struct {
		name           string
		backdropActive bool
		transparent    bool
		customTitleBar bool
		want           win32FrameMargin
	}{
		{"nothing active", false, false, false, win32FrameMarginNone},
		{"custom titlebar only", false, false, true, win32FrameMarginCustomTitleBar},
		{"transparent only", false, true, false, win32FrameMarginTransparent},
		{"transparent wins over custom titlebar", false, true, true, win32FrameMarginTransparent},
		{"backdrop wins over transparent", true, true, false, win32FrameMarginNone},
		{"backdrop wins over custom titlebar", true, false, true, win32FrameMarginNone},
		{"backdrop wins over everything", true, true, true, win32FrameMarginNone},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := win32FrameMarginKind(tc.backdropActive, tc.transparent, tc.customTitleBar); got != tc.want {
				t.Errorf("win32FrameMarginKind(%v, %v, %v) = %v, want %v",
					tc.backdropActive, tc.transparent, tc.customTitleBar, got, tc.want)
			}
		})
	}
}

func TestOpacityToAlphaByte(t *testing.T) {
	tests := []struct {
		name    string
		opacity float32
		want    byte
	}{
		{"zero is fully transparent", 0, 0},
		{"negative clamps to zero", -1, 0},
		{"half rounds to 128", 0.5, 128},
		{"quarter", 0.25, 64},
		{"one is fully opaque", 1, 255},
		{"above one clamps to 255", 2, 255},
		{"NaN maps to fully opaque (after clampOpacity)", clampOpacity(float32(math.NaN())), 255},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := opacityToAlphaByte(tc.opacity); got != tc.want {
				t.Errorf("opacityToAlphaByte(%v) = %d, want %d", tc.opacity, got, tc.want)
			}
		})
	}
}

func TestClampWin32Opacity(t *testing.T) {
	tests := []struct {
		name string
		in   float32
		want float32
	}{
		{"zero stays zero", 0, 0},
		{"half", 0.5, 0.5},
		{"one stays one", 1, 1},
		{"negative clamps", -3, 0},
		{"above one clamps", 5, 1},
		{"NaN maps to fully opaque", float32(math.NaN()), 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := clampOpacity(tc.in); got != tc.want {
				t.Errorf("clampOpacity(%v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestResolveCornerPreference(t *testing.T) {
	tests := []struct {
		name      string
		pref      contract.WindowsCornerPreference
		role      contract.WindowRole
		frameless bool
		wantVal   uint32
		wantOK    bool
	}{
		{"auto keeps OS default", contract.WindowsCornerAuto, contract.WindowRoleNormal, false, 0, false},
		{"auto for panel keeps OS default", contract.WindowsCornerAuto, contract.WindowRolePanel, false, 0, false},
		{"round", contract.WindowsCornerRound, contract.WindowRoleNormal, false, 2, true},
		{"round small", contract.WindowsCornerRoundSmall, contract.WindowRoleNormal, false, 3, true},
		{"do not round", contract.WindowsCornerDoNotRound, contract.WindowRoleNormal, false, 1, true},
		{"do not round frameless", contract.WindowsCornerDoNotRound, contract.WindowRoleNormal, true, 1, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			val, ok := resolveCornerPreference(tc.pref)
			if ok != tc.wantOK || val != tc.wantVal {
				t.Errorf("resolveCornerPreference(%v, %v, %v) = (%d, %v), want (%d, %v)",
					tc.pref, tc.role, tc.frameless, val, ok, tc.wantVal, tc.wantOK)
			}
		})
	}
}

func TestWindowStylesForOptionsTransparent(t *testing.T) {
	tests := []struct {
		name      string
		opts      contract.WindowOptions
		wantStyle uint32
		wantEx    uint32
	}{
		{
			name:      "transparent normal window adds WS_EX_NOREDIRECTIONBITMAP",
			opts:      contract.WindowOptions{Resizable: true, Transparent: true},
			wantStyle: wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox | wsThickFrame | wsMaximizeBox | wsClipSiblings | wsClipChildren,
			wantEx:    wsExAppWindow | wsExNoRedirectionBitmap,
		},
		{
			name:      "transparent frameless window adds WS_EX_NOREDIRECTIONBITMAP",
			opts:      contract.WindowOptions{Frameless: true, Transparent: true},
			wantStyle: wsPopup | wsClipSiblings | wsClipChildren,
			wantEx:    wsExAppWindow | wsExNoRedirectionBitmap,
		},
		{
			name:      "transparent tray panel adds WS_EX_NOREDIRECTIONBITMAP",
			opts:      contract.WindowOptions{Role: contract.WindowRolePanel, Transparent: true},
			wantStyle: wsPopup | wsCaption | wsClipSiblings | wsClipChildren,
			wantEx:    wsExToolWindow | wsExTopMost | wsExNoRedirectionBitmap,
		},
		{
			name:      "transparent non-activating popup uses DirectComposition without WS_CAPTION",
			opts:      contract.WindowOptions{Role: contract.WindowRolePanel, NonActivating: true, Transparent: true},
			wantStyle: wsPopup | wsClipSiblings | wsClipChildren,
			wantEx:    wsExToolWindow | wsExTopMost | wsExNoActivate | wsExNoRedirectionBitmap,
		},
		{
			name:      "transparent + backdrop sets the flag once",
			opts:      contract.WindowOptions{Resizable: true, Transparent: true, Backdrop: theme.BackdropWindow},
			wantStyle: wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox | wsThickFrame | wsMaximizeBox | wsClipSiblings | wsClipChildren,
			wantEx:    wsExAppWindow | wsExNoRedirectionBitmap,
		},
		{
			name:      "opaque window unchanged",
			opts:      contract.WindowOptions{Resizable: true},
			wantStyle: wsOverlapped | wsCaption | wsSysMenu | wsMinimizeBox | wsThickFrame | wsMaximizeBox | wsClipSiblings | wsClipChildren,
			wantEx:    wsExAppWindow,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st, ex := windowStylesForOptions(tc.opts)
			if st != tc.wantStyle || ex != tc.wantEx {
				t.Errorf("windowStylesForOptions(%+v) = (0x%08X, 0x%08X), want (0x%08X, 0x%08X)",
					tc.opts, st, ex, tc.wantStyle, tc.wantEx)
			}
		})
	}
}
