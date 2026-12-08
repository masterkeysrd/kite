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
	if w.BackdropActive() || w.SetBackdrop(theme.BackdropWindow) || w.TransparentSurface() {
		t.Fatal("expected X11 backdrop and transparent surface to report false")
	}
}
