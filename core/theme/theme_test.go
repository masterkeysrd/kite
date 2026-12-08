package theme

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/core/event"
)

func TestPreferenceResolveAndWithSystem(t *testing.T) {
	base := Theme{
		SystemScheme:  SchemeDark,
		Accent:        color.RGBA{R: 10, G: 132, B: 255, A: 255},
		ReducedMotion: true,
	}.Normalized()

	if base.Scheme != SchemeDark {
		t.Fatalf("Normalized Scheme = %v, want dark", base.Scheme)
	}
	if !base.HasAccent() {
		t.Fatal("expected HasAccent() == true")
	}

	forcedLight := base.WithPreference(PreferenceLight)
	if forcedLight.Scheme != SchemeLight || forcedLight.SystemScheme != SchemeDark {
		t.Fatalf("forcedLight = %+v, want Scheme=light SystemScheme=dark", forcedLight)
	}

	// OS switches to light while app prefers dark.
	forcedDark := base.WithPreference(PreferenceDark)
	updated := forcedDark.WithSystem(Theme{
		SystemScheme:  SchemeLight,
		Accent:        color.RGBA{R: 255, G: 69, B: 58, A: 255},
		HighContrast:  true,
		ReducedMotion: false,
	})
	if updated.Scheme != SchemeDark {
		t.Fatalf("Scheme = %v, want dark (PreferenceDark must hold)", updated.Scheme)
	}
	if updated.SystemScheme != SchemeLight || !updated.HighContrast || updated.ReducedMotion {
		t.Fatalf("WithSystem did not update OS fields: %+v", updated)
	}

	// Switching preference back to System restores live SystemScheme (now light).
	restored := updated.WithPreference(PreferenceSystem)
	if restored.Scheme != SchemeLight {
		t.Fatalf("restored Scheme = %v, want light", restored.Scheme)
	}
}

func TestStringsAndEvents(t *testing.T) {
	if PreferenceSystem.String() != "system" || PreferenceLight.String() != "light" || PreferenceDark.String() != "dark" {
		t.Fatal("unexpected Preference.String() output")
	}
	if BackdropNone.String() != "none" || BackdropPanel.String() != "panel" ||
		BackdropWindow.String() != "window" || BackdropSidebar.String() != "sidebar" {
		t.Fatal("unexpected Backdrop.String() output")
	}
	if (Theme{}).HasAccent() {
		t.Fatal("zero Theme must report HasAccent() == false")
	}

	ce := NewChangeEvent(Theme{SystemScheme: SchemeDark, Scheme: SchemeDark})
	if ce.Type() != event.EventThemeChange || ce.Theme.Scheme != SchemeDark {
		t.Fatalf("unexpected ChangeEvent: %+v", ce)
	}
	be := NewBackdropEvent(true, BackdropWindow)
	if be.Type() != event.EventBackdropChange || !be.Active || be.Backdrop != BackdropWindow {
		t.Fatalf("unexpected BackdropEvent: %+v", be)
	}
	beOff := NewBackdropEvent(false, BackdropWindow)
	if beOff.Active || beOff.Backdrop != BackdropNone {
		t.Fatalf("expected inactive BackdropEvent to report BackdropNone, got %+v", beOff)
	}
}
