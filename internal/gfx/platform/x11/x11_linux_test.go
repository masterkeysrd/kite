//go:build linux && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package x11

import (
	"testing"
	"unsafe"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/theme"
)

func TestX11EventABILayouts(t *testing.T) {
	if got := unsafe.Sizeof(xEvent{}); got != 192 {
		t.Errorf("sizeof(XEvent) = %d, want 192", got)
	}
	if got := unsafe.Sizeof(xKeyEvent{}); got != 96 {
		t.Errorf("sizeof(XKeyEvent) = %d, want 96", got)
	}
	if got := unsafe.Sizeof(xButtonEvent{}); got != 96 {
		t.Errorf("sizeof(XButtonEvent) = %d, want 96", got)
	}
	if got := unsafe.Sizeof(xMotionEvent{}); got != 96 {
		t.Errorf("sizeof(XMotionEvent) = %d, want 96", got)
	}
	if got := unsafe.Sizeof(xConfigureEvent{}); got != 88 {
		t.Errorf("sizeof(XConfigureEvent) = %d, want 88", got)
	}
	if got := unsafe.Sizeof(xClientMessageEvent{}); got != 96 {
		t.Errorf("sizeof(XClientMessageEvent) = %d, want 96", got)
	}
	if got := unsafe.Sizeof(xFocusChangeEvent{}); got != 48 {
		t.Errorf("sizeof(XFocusChangeEvent) = %d, want 48", got)
	}
	if got := unsafe.Sizeof(xSizeHints{}); got != 80 {
		t.Errorf("sizeof(XSizeHints) = %d, want 80", got)
	}
	if got := unsafe.Sizeof(xWMHints{}); got != 56 {
		t.Errorf("sizeof(XWMHints) = %d, want 56", got)
	}
	if got := unsafe.Offsetof(xWMHints{}.Input); got != 8 {
		t.Errorf("offsetof(XWMHints.input) = %d, want 8", got)
	}
	if got := unsafe.Offsetof(xWMHints{}.WindowGroup); got != 48 {
		t.Errorf("offsetof(XWMHints.window_group) = %d, want 48", got)
	}
	if got := unsafe.Offsetof(xKeyEvent{}.Keycode); got != 84 {
		t.Errorf("offsetof(XKeyEvent.keycode) = %d, want 84", got)
	}
	if got := unsafe.Offsetof(xConfigureEvent{}.Width); got != 56 {
		t.Errorf("offsetof(XConfigureEvent.width) = %d, want 56", got)
	}
	if got := unsafe.Offsetof(xClientMessageEvent{}.Data); got != 56 {
		t.Errorf("offsetof(XClientMessageEvent.data) = %d, want 56", got)
	}
	if got := unsafe.Sizeof(xPropertyEvent{}); got != 64 {
		t.Errorf("sizeof(XPropertyEvent) = %d, want 64", got)
	}
	if got := unsafe.Offsetof(xPropertyEvent{}.Time); got != 48 {
		t.Errorf("offsetof(XPropertyEvent.time) = %d, want 48", got)
	}
	if got := unsafe.Offsetof(xPropertyEvent{}.State); got != 56 {
		t.Errorf("offsetof(XPropertyEvent.state) = %d, want 56", got)
	}
}

func TestX11VisualAndWindowAttributesABI(t *testing.T) {
	if got := unsafe.Sizeof(xVisualInfo{}); got != 64 {
		t.Errorf("sizeof(XVisualInfo) = %d, want 64", got)
	}
	if got := unsafe.Offsetof(xVisualInfo{}.VisualID); got != 8 {
		t.Errorf("offsetof(XVisualInfo.visualid) = %d, want 8", got)
	}
	if got := unsafe.Offsetof(xVisualInfo{}.Screen); got != 16 {
		t.Errorf("offsetof(XVisualInfo.screen) = %d, want 16", got)
	}
	if got := unsafe.Offsetof(xVisualInfo{}.Depth); got != 20 {
		t.Errorf("offsetof(XVisualInfo.depth) = %d, want 20", got)
	}
	if got := unsafe.Offsetof(xVisualInfo{}.Class); got != 24 {
		t.Errorf("offsetof(XVisualInfo.class) = %d, want 24", got)
	}
	if got := unsafe.Offsetof(xVisualInfo{}.RedMask); got != 32 {
		t.Errorf("offsetof(XVisualInfo.red_mask) = %d, want 32", got)
	}
	if got := unsafe.Offsetof(xVisualInfo{}.BlueMask); got != 48 {
		t.Errorf("offsetof(XVisualInfo.blue_mask) = %d, want 48", got)
	}
	if got := unsafe.Offsetof(xVisualInfo{}.ColormapSize); got != 56 {
		t.Errorf("offsetof(XVisualInfo.colormap_size) = %d, want 56", got)
	}
	if got := unsafe.Offsetof(xVisualInfo{}.BitsPerRGB); got != 60 {
		t.Errorf("offsetof(XVisualInfo.bits_per_rgb) = %d, want 60", got)
	}

	if got := unsafe.Sizeof(xSetWindowAttributes{}); got != 112 {
		t.Errorf("sizeof(XSetWindowAttributes) = %d, want 112", got)
	}
	if got := unsafe.Offsetof(xSetWindowAttributes{}.BackgroundPixel); got != 8 {
		t.Errorf("offsetof(XSetWindowAttributes.background_pixel) = %d, want 8", got)
	}
	if got := unsafe.Offsetof(xSetWindowAttributes{}.BorderPixel); got != 24 {
		t.Errorf("offsetof(XSetWindowAttributes.border_pixel) = %d, want 24", got)
	}
	if got := unsafe.Offsetof(xSetWindowAttributes{}.BitGravity); got != 32 {
		t.Errorf("offsetof(XSetWindowAttributes.bit_gravity) = %d, want 32", got)
	}
	if got := unsafe.Offsetof(xSetWindowAttributes{}.WinGravity); got != 36 {
		t.Errorf("offsetof(XSetWindowAttributes.win_gravity) = %d, want 36", got)
	}
	if got := unsafe.Offsetof(xSetWindowAttributes{}.BackingPlanes); got != 48 {
		t.Errorf("offsetof(XSetWindowAttributes.backing_planes) = %d, want 48", got)
	}
	if got := unsafe.Offsetof(xSetWindowAttributes{}.EventMask); got != 72 {
		t.Errorf("offsetof(XSetWindowAttributes.event_mask) = %d, want 72", got)
	}
	if got := unsafe.Offsetof(xSetWindowAttributes{}.OverrideRedirect); got != 88 {
		t.Errorf("offsetof(XSetWindowAttributes.override_redirect) = %d, want 88", got)
	}
	if got := unsafe.Offsetof(xSetWindowAttributes{}.Colormap); got != 96 {
		t.Errorf("offsetof(XSetWindowAttributes.colormap) = %d, want 96", got)
	}
	if got := unsafe.Offsetof(xSetWindowAttributes{}.Cursor); got != 104 {
		t.Errorf("offsetof(XSetWindowAttributes.cursor) = %d, want 104", got)
	}
}

func TestWindowThemeAndBackdropFallback(t *testing.T) {
	w := &Window{
		theme: theme.Theme{
			SystemScheme:  theme.SchemeDark,
			Scheme:        theme.SchemeDark,
			ReducedMotion: true,
		},
		colorScheme: event.ColorSchemeDark,
	}

	if got := w.Theme(); got.Scheme != theme.SchemeDark || !got.ReducedMotion {
		t.Fatalf("initial Theme() = %+v", got)
	}
	w.SetColorSchemePreference(theme.PreferenceLight)
	if got := w.Theme(); got.Preference != theme.PreferenceLight || got.Scheme != theme.SchemeLight || got.SystemScheme != theme.SchemeDark {
		t.Fatalf("after PreferenceLight: %+v", got)
	}
	if got := w.ColorScheme(); got != event.ColorSchemeLight {
		t.Fatalf("ColorScheme() = %v, want light", got)
	}
	if w.BackdropActive() || w.SetBackdrop(theme.BackdropWindow) {
		t.Fatal("expected X11 backdrop to report false")
	}
	if w.SetBackdrop(theme.BackdropTransparent) || w.BackdropActive() {
		t.Fatal("expected BackdropTransparent to fall back to opaque without an ARGB visual")
	}
	w.argbVisual = true
	if !w.SetBackdrop(theme.BackdropTransparent) || !w.BackdropActive() {
		t.Fatal("expected BackdropTransparent to be see-through with an ARGB visual")
	}
	if w.SetBackdrop(theme.BackdropOpaque) || w.BackdropActive() {
		t.Fatal("expected BackdropOpaque to end the see-through state")
	}
}
