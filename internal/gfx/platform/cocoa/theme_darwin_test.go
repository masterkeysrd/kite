//go:build darwin

package cocoa

import (
	"testing"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

func TestBackdropMaterialConstantsMatchAppKit(t *testing.T) {
	if nsVisualEffectMaterialPopover != appkit.VisualEffectMaterialPopover {
		t.Fatalf("popover = %d, want %d", nsVisualEffectMaterialPopover, appkit.VisualEffectMaterialPopover)
	}
	if nsVisualEffectMaterialSidebar != appkit.VisualEffectMaterialSidebar {
		t.Fatalf("sidebar = %d, want %d", nsVisualEffectMaterialSidebar, appkit.VisualEffectMaterialSidebar)
	}
	if nsVisualEffectMaterialUnderWindowBackground != appkit.VisualEffectMaterialUnderWindowBackground {
		t.Fatalf("underWindowBackground = %d, want %d", nsVisualEffectMaterialUnderWindowBackground, appkit.VisualEffectMaterialUnderWindowBackground)
	}
	// NSVisualEffectMaterialHUDWindow = 13 per <AppKit/NSVisualEffectView.h>.
	if nsVisualEffectMaterialHUDWindow != 13 {
		t.Fatalf("hudWindow = %d, want 13", nsVisualEffectMaterialHUDWindow)
	}
	if nsGlassEffectStyleRegular != appkit.GlassEffectStyleRegular {
		t.Fatalf("glass regular = %d, want %d", nsGlassEffectStyleRegular, appkit.GlassEffectStyleRegular)
	}
	if nsGlassEffectStyleClear != appkit.GlassEffectStyleClear {
		t.Fatalf("glass clear = %d, want %d", nsGlassEffectStyleClear, appkit.GlassEffectStyleClear)
	}
}

func TestWindowThemeBackdropAndTransparency(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(contract.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		var themeEvents []theme.Theme
		winIfc, err := app.OpenWindow(contract.WindowOptions{
			Title:                 "ThemeBackdropTest",
			Width:                 320,
			Height:                240,
			Resizable:             true,
			Hidden:                true,
			Backdrop:              theme.BackdropWindow,
			ColorSchemePreference: theme.PreferenceDark,
		}, contract.Handler{
			OnInput: func(raw internalevent.RawInput) {
				if rt, ok := raw.(*internalevent.RawTheme); ok {
					themeEvents = append(themeEvents, rt.Theme)
				}
			},
		})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer winIfc.Close()

		w := winIfc.(*Window)
		if !w.BackdropActive() {
			t.Fatal("expected BackdropActive() == true for BackdropWindow")
		}
		if !w.TransparentSurface() {
			t.Fatal("expected TransparentSurface() == true when backdrop is active")
		}
		if w.layer.IsOpaque() {
			t.Fatal("expected CAMetalLayer to be non-opaque when backdrop is active")
		}
		if w.effectView.IsNil() || w.effectView.Material() != appkit.VisualEffectMaterialUnderWindowBackground {
			t.Fatalf("effectView material = %d, want %d", w.effectView.Material(), appkit.VisualEffectMaterialUnderWindowBackground)
		}

		// Resizing window must resize metal view inside NSVisualEffectView.
		w.SetSize(420, 310)
		gotW, gotH, _ := w.Size()
		if gotW != 420 || gotH != 310 {
			t.Fatalf("Size after SetSize with backdrop = (%v, %v), want (420, 310)", gotW, gotH)
		}

		// Verify Theme() reports forced Dark preference while preserving OS SystemScheme.
		initial := w.Theme()
		if initial.SystemScheme == theme.SchemeUnknown {
			t.Fatalf("expected known OS SystemScheme, got %+v", initial)
		}
		if initial.Preference != theme.PreferenceDark || initial.Scheme != theme.SchemeDark {
			t.Fatalf("Theme with PreferenceDark = %+v", initial)
		}
		if !initial.HasAccent() {
			t.Fatalf("expected non-zero accent color, got %+v", initial.Accent)
		}
		if w.ColorScheme() != theme.SchemeDark {
			t.Fatalf("ColorScheme() = %v, want dark", w.ColorScheme())
		}

		// Override to Light and confirm SystemScheme stays intact.
		w.SetColorSchemePreference(theme.PreferenceLight)
		light := w.Theme()
		if light.Preference != theme.PreferenceLight || light.Scheme != theme.SchemeLight {
			t.Fatalf("Theme with PreferenceLight = %+v", light)
		}
		if light.SystemScheme != initial.SystemScheme {
			t.Fatalf("SystemScheme drifted from %v to %v after override", initial.SystemScheme, light.SystemScheme)
		}

		// Restore PreferenceSystem and confirm Scheme tracks SystemScheme.
		w.SetColorSchemePreference(theme.PreferenceSystem)
		sys := w.Theme()
		if sys.Preference != theme.PreferenceSystem || sys.Scheme != initial.SystemScheme {
			t.Fatalf("Theme with PreferenceSystem = %+v, want Scheme %v", sys, initial.SystemScheme)
		}

		// Update backdrop material in place, disable, and re-enable.
		if !w.SetBackdrop(theme.BackdropSidebar) {
			t.Fatal("SetBackdrop(BackdropSidebar) returned false")
		}
		if w.effectView.Material() != appkit.VisualEffectMaterialSidebar {
			t.Fatalf("effectView material = %d, want %d", w.effectView.Material(), appkit.VisualEffectMaterialSidebar)
		}
		if w.SetBackdrop(theme.BackdropNone) {
			t.Fatal("SetBackdrop(BackdropNone) returned true")
		}
		if w.BackdropActive() || w.TransparentSurface() {
			t.Fatalf("expected opaque normal window after BackdropNone, got backdrop=%v transparent=%v", w.BackdropActive(), w.TransparentSurface())
		}
		if !w.SetBackdrop(theme.BackdropPanel) {
			t.Fatal("SetBackdrop(BackdropPanel) returned false")
		}
		if !w.BackdropActive() || !w.TransparentSurface() {
			t.Fatal("expected backdrop and transparent surface after re-enabling")
		}
		if w.effectView.Material() != appkit.VisualEffectMaterialPopover {
			t.Fatalf("effectView material = %d, want %d", w.effectView.Material(), appkit.VisualEffectMaterialPopover)
		}

		// Appearance change callback emits RawTheme.
		before := len(themeEvents)
		foundation.Send0(w.view.ID(), selViewDidChangeEffectiveAppearance)
		if len(themeEvents) != before+1 {
			t.Fatalf("RawTheme events = %d, want %d", len(themeEvents), before+1)
		}
		gotEvt := themeEvents[len(themeEvents)-1]
		if gotEvt.SystemScheme != initial.SystemScheme {
			t.Fatalf("RawTheme SystemScheme = %v, want %v", gotEvt.SystemScheme, initial.SystemScheme)
		}

		// Panel without backdrop still reports TransparentSurface() == true.
		panelIfc, err := app.OpenWindow(contract.WindowOptions{
			Title:  "PanelTransparentTest",
			Width:  200,
			Height: 160,
			Role:   contract.WindowRolePanel,
			Hidden: true,
		}, contract.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow panel: %v", err)
		}
		defer panelIfc.Close()

		panel := panelIfc.(*Window)
		if panel.BackdropActive() {
			t.Fatal("expected BackdropActive() == false for BackdropNone panel")
		}
		if !panel.TransparentSurface() {
			t.Fatal("expected TransparentSurface() == true for WindowRolePanel")
		}

		// Enabling, switching, and disabling backdrop on a panel works cleanly
		// (via NSGlassEffectView on macOS 26+ or NSVisualEffectView on earlier macOS).
		if !panel.SetBackdrop(theme.BackdropPanel) || !panel.BackdropActive() {
			t.Fatal("expected panel SetBackdrop(BackdropPanel) to activate")
		}
		if !panel.SetBackdrop(theme.BackdropWindow) || !panel.BackdropActive() {
			t.Fatal("expected panel SetBackdrop(BackdropWindow) to stay active")
		}
		if panel.SetBackdrop(theme.BackdropNone) || panel.BackdropActive() {
			t.Fatal("expected panel SetBackdrop(BackdropNone) to deactivate")
		}
		if !panel.SetBackdrop(theme.BackdropPanel) || !panel.BackdropActive() {
			t.Fatal("expected panel SetBackdrop(BackdropPanel) to re-activate")
		}
	})
}
