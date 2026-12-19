package event

import (
	"testing"

	"github.com/masterkeysrd/kite/core/theme"
)

func TestThemeEvents(t *testing.T) {
	ce := NewThemeEvent(theme.Theme{SystemScheme: theme.SchemeDark, Scheme: theme.SchemeDark})
	if ce.Type() != EventThemeChange || ce.Theme.Scheme != theme.SchemeDark {
		t.Fatalf("unexpected ThemeEvent: %+v", ce)
	}

	be := NewBackdropEvent(true, theme.BackdropWindow)
	if be.Type() != EventBackdropChange || !be.Active || be.Backdrop != theme.BackdropWindow {
		t.Fatalf("unexpected BackdropEvent: %+v", be)
	}

	beOff := NewBackdropEvent(false, theme.BackdropWindow)
	if beOff.Active || beOff.Backdrop != theme.BackdropOpaque {
		t.Fatalf("expected inactive BackdropEvent to report BackdropOpaque, got %+v", beOff)
	}
}
