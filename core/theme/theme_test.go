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

func TestReducedTransparency(t *testing.T) {
	base := Theme{
		SystemScheme:        SchemeDark,
		ReducedTransparency: true,
	}.Normalized()
	if !base.ReducedTransparency {
		t.Fatal("expected ReducedTransparency to survive Normalized")
	}

	// WithSystem copies ReducedTransparency from the OS-reported snapshot.
	merged := base.WithSystem(Theme{SystemScheme: SchemeDark, ReducedTransparency: false})
	if merged.ReducedTransparency {
		t.Fatal("WithSystem did not clear ReducedTransparency from sys")
	}
	merged = base.WithSystem(Theme{SystemScheme: SchemeDark, ReducedTransparency: true})
	if !merged.ReducedTransparency {
		t.Fatal("WithSystem did not preserve ReducedTransparency from sys")
	}

	// WithPreference leaves ReducedTransparency intact.
	forced := base.WithPreference(PreferenceLight)
	if !forced.ReducedTransparency || forced.Scheme != SchemeLight {
		t.Fatalf("WithPreference changed ReducedTransparency: %+v", forced)
	}

	// Normalized preserves ReducedTransparency.
	norm := Theme{Scheme: SchemeDark, ReducedTransparency: true}.Normalized()
	if !norm.ReducedTransparency || norm.Scheme != SchemeDark {
		t.Fatalf("Normalized changed ReducedTransparency: %+v", norm)
	}

	// Equal compares ReducedTransparency.
	a := Theme{SystemScheme: SchemeDark, Scheme: SchemeDark, ReducedTransparency: true}
	b := a
	if !a.Equal(b) {
		t.Fatal("identical themes with ReducedTransparency must be Equal")
	}
	b.ReducedTransparency = false
	if a.Equal(b) {
		t.Fatal("themes differing only in ReducedTransparency must not be Equal")
	}
}

func TestStringsAndEvents(t *testing.T) {
	if PreferenceSystem.String() != "system" || PreferenceLight.String() != "light" || PreferenceDark.String() != "dark" {
		t.Fatal("unexpected Preference.String() output")
	}
	if BackdropOpaque != 0 || BackdropOpaque.String() != "opaque" ||
		BackdropPanel.String() != "panel" ||
		BackdropWindow.String() != "window" || BackdropSidebar.String() != "sidebar" ||
		BackdropTransparent.String() != "transparent" ||
		(Backdrop(0)) != BackdropOpaque {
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
	if beOff.Active || beOff.Backdrop != BackdropOpaque {
		t.Fatalf("expected inactive BackdropEvent to report BackdropOpaque, got %+v", beOff)
	}
}
