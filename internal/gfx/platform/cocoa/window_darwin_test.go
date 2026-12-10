//go:build darwin

package cocoa

import (
	"math"
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/darwin/appkit"
	"github.com/masterkeysrd/kite/internal/darwin/foundation"
	internalevent "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestWindowOpacityTarget(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(platform.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		winIfc, err := app.OpenWindow(platform.WindowOptions{
			Title:         "OpacityTest",
			Width:         320,
			Height:        240,
			Resizable:     true,
			Hidden:        true,
			TitleBarStyle: platform.TitleBarCustom,
		}, platform.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer winIfc.Close()

		w := winIfc.(*Window)
		target, ok := any(w).(platform.OpacityTarget)
		if !ok {
			t.Fatal("cocoa Window must implement platform.OpacityTarget")
		}
		if got := target.Opacity(); got != 1.0 {
			t.Fatalf("initial Opacity() = %v, want 1", got)
		}
		if got := w.native.AlphaValue(); got != 1.0 {
			t.Fatalf("initial native AlphaValue() = %v, want 1", got)
		}

		if !target.SetOpacity(0.4) {
			t.Fatal("SetOpacity(0.4) = false, want true on macOS")
		}
		if got := target.Opacity(); got != 0.4 {
			t.Fatalf("Opacity() after SetOpacity(0.4) = %v, want 0.4", got)
		}
		if got := w.native.AlphaValue(); got < 0.39 || got > 0.41 {
			t.Fatalf("native AlphaValue() = %v, want ~0.4", got)
		}

		// Out-of-range values clamp; NaN maps to fully opaque.
		target.SetOpacity(-1)
		if got := target.Opacity(); got != 0 {
			t.Fatalf("Opacity() after SetOpacity(-1) = %v, want 0", got)
		}
		target.SetOpacity(2)
		if got := target.Opacity(); got != 1 {
			t.Fatalf("Opacity() after SetOpacity(2) = %v, want 1", got)
		}
	})
}

func TestWindowInitialOpacity(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(platform.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		winIfc, err := app.OpenWindow(platform.WindowOptions{
			Title:     "InitialOpacityTest",
			Width:     320,
			Height:    240,
			Resizable: true,
			Hidden:    true,
			Opacity:   0.5,
		}, platform.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer winIfc.Close()

		w := winIfc.(*Window)
		if got := w.Opacity(); got != 0.5 {
			t.Fatalf("Opacity() = %v, want 0.5 from WindowOptions.Opacity", got)
		}
		if got := w.native.AlphaValue(); got < 0.49 || got > 0.51 {
			t.Fatalf("native AlphaValue() = %v, want ~0.5", got)
		}
	})
}

func TestWindowTransparentSurfaceOptIn(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(platform.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		customWin, err := app.OpenWindow(platform.WindowOptions{
			Title:         "TransparentCustom",
			Width:         320,
			Height:        240,
			Resizable:     true,
			Hidden:        true,
			TitleBarStyle: platform.TitleBarCustom,
			Transparent:   true,
		}, platform.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow custom: %v", err)
		}
		defer customWin.Close()

		cw := customWin.(*Window)
		if !cw.transparent {
			t.Fatal("expected transparent == true for TitleBarCustom + Transparent")
		}
		if !cw.TransparentSurface() {
			t.Fatal("expected TransparentSurface() == true for transparent custom-titlebar window")
		}

		titledWin, err := app.OpenWindow(platform.WindowOptions{
			Title:       "TransparentTitled",
			Width:       320,
			Height:      240,
			Resizable:   true,
			Hidden:      true,
			Transparent: true,
		}, platform.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow titled: %v", err)
		}
		defer titledWin.Close()

		tw := titledWin.(*Window)
		if !tw.transparent {
			t.Fatal("expected transparent == true for transparent titled window")
		}
		if !tw.TransparentSurface() {
			t.Fatal("expected TransparentSurface() == true for transparent titled window")
		}
		if tw.native.IsOpaque() {
			t.Fatal("expected NSWindow.IsOpaque() == false for transparent titled window without backdrop")
		}
		if tw.layer.IsOpaque() {
			t.Fatal("expected CAMetalLayer.IsOpaque() == false for transparent titled window")
		}
	})
}

func TestWindowTransparentSurvivesBackdropNone(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(platform.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		winIfc, err := app.OpenWindow(platform.WindowOptions{
			Title:         "TransparentBackdropNone",
			Width:         320,
			Height:        240,
			Resizable:     true,
			Hidden:        true,
			TitleBarStyle: platform.TitleBarCustom,
			Transparent:   true,
			Backdrop:      theme.BackdropWindow,
		}, platform.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer winIfc.Close()

		w := winIfc.(*Window)
		if w.SetBackdrop(theme.BackdropNone) {
			t.Fatal("SetBackdrop(BackdropNone) = true, want false")
		}
		if !w.TransparentSurface() {
			t.Fatal("expected TransparentSurface() == true after clearing backdrop on a transparent window")
		}
		if w.native.IsOpaque() {
			t.Fatal("expected native window to stay non-opaque after SetBackdrop(BackdropNone)")
		}
		if !w.layer.IsNil() && w.layer.IsOpaque() {
			t.Fatal("expected layer to stay non-opaque after SetBackdrop(BackdropNone)")
		}
	})
}

func TestWindowBackdropMaterialOverride(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(platform.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		winIfc, err := app.OpenWindow(platform.WindowOptions{
			Title:     "MaterialOverride",
			Width:     320,
			Height:    240,
			Resizable: true,
			Hidden:    true,
			Backdrop:  theme.BackdropWindow,
			MacOS: platform.MacOSWindowConfig{
				BackdropMaterial: platform.MacOSBackdropSidebar,
			},
		}, platform.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer winIfc.Close()

		w := winIfc.(*Window)
		if w.macosCfg.BackdropMaterial != platform.MacOSBackdropSidebar {
			t.Fatalf("macosCfg.BackdropMaterial = %v, want Sidebar", w.macosCfg.BackdropMaterial)
		}
		if !w.backdropActive {
			t.Fatal("expected BackdropActive() == true")
		}
		if w.effectView.IsNil() {
			t.Fatal("expected a vibrancy effect view after fallback resolution")
		}
		if got := w.effectView.Material(); got != nsVisualEffectMaterialSidebar {
			t.Fatalf("effectView material = %d, want Sidebar (%d)", got, nsVisualEffectMaterialSidebar)
		}
	})
}

func TestClampOpacity(t *testing.T) {
	tests := []struct {
		name string
		in   float32
		want float32
	}{
		{"zero stays zero", 0, 0},
		{"half", 0.5, 0.5},
		{"one stays one", 1, 1},
		{"negative clamps to zero", -2, 0},
		{"above one clamps to one", 3.5, 1},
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

func TestCustomTitleBarSafeInsetAndControls(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(platform.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		nativeWin, err := app.OpenWindow(platform.WindowOptions{
			Title:         "NativeChrome",
			Width:         400,
			Height:        300,
			Resizable:     true,
			Hidden:        true,
			TitleBarStyle: platform.TitleBarNative,
		}, platform.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow native: %v", err)
		}
		defer nativeWin.Close()

		nativeCtrl, ok := nativeWin.(platform.WindowControlsTarget)
		if !ok {
			t.Fatal("cocoa Window must implement WindowControlsTarget")
		}
		if !nativeCtrl.ControlsOnLeft() {
			t.Error("ControlsOnLeft() = false, want true on macOS")
		}
		if got := nativeCtrl.SafeInset(); got != (geom.Edges{}) {
			t.Errorf("native SafeInset() = %+v, want zero", got)
		}

		customWin, err := app.OpenWindow(platform.WindowOptions{
			Title:         "CustomChrome",
			Width:         400,
			Height:        300,
			Resizable:     true,
			Hidden:        true,
			TitleBarStyle: platform.TitleBarCustom,
		}, platform.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow custom: %v", err)
		}
		defer customWin.Close()

		customCtrl := customWin.(platform.WindowControlsTarget)
		inset := customCtrl.SafeInset()
		if inset.Top < 32 || inset.Top > 56 {
			t.Errorf("custom SafeInset().Top = %v, want in [32, 56]", inset.Top)
		}
		if inset.Left < 50 || inset.Left > 120 {
			t.Errorf("custom SafeInset().Left = %v, want in [50, 120]", inset.Left)
		}
		// The unified compact toolbar centers the 14pt traffic-light buttons in
		// the 38pt titlebar strip (vertical center at ~19pt).
		if zoomBtn := customWin.(*Window).native.StandardWindowButton(nsWindowButtonZoom); !zoomBtn.IsNil() {
			bf := zoomBtn.Frame()
			if center := float32(bf.Origin.Y + bf.Size.Height/2); center < 15 || center > 23 {
				t.Errorf("traffic light vertical center = %v, want in [15, 23] (unified compact centering)", center)
			}
		}
		if inset.Right != 0 || inset.Bottom != 0 {
			t.Errorf("custom SafeInset() right/bottom = (%v, %v), want (0, 0)", inset.Right, inset.Bottom)
		}
		if customCtrl.Maximized() {
			t.Error("newly created hidden custom window reported Maximized() = true")
		}

		framelessWin, err := app.OpenWindow(platform.WindowOptions{
			Title:         "FramelessCustom",
			Width:         300,
			Height:        200,
			Frameless:     true,
			Hidden:        true,
			TitleBarStyle: platform.TitleBarCustom,
		}, platform.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow frameless: %v", err)
		}
		defer framelessWin.Close()

		if got := framelessWin.(platform.WindowControlsTarget).SafeInset(); got != (geom.Edges{}) {
			t.Errorf("frameless SafeInset() = %+v, want zero", got)
		}
	})
}

func TestSetTitleBarStyleTogglesChromeAtRuntime(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(platform.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		win, err := app.OpenWindow(platform.WindowOptions{
			Title:         "RuntimeChrome",
			Width:         400,
			Height:        300,
			Resizable:     true,
			Hidden:        true,
			TitleBarStyle: platform.TitleBarNative,
		}, platform.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer win.Close()

		tb, ok := win.(platform.TitleBarTarget)
		if !ok {
			t.Fatal("cocoa Window must implement TitleBarTarget")
		}
		ctrl := win.(platform.WindowControlsTarget)
		native := win.(*Window)

		if got := ctrl.SafeInset(); got != (geom.Edges{}) {
			t.Errorf("initial SafeInset() = %+v, want zero", got)
		}
		if native.native.StyleMask()&appkit.WindowStyleFullSizeContentView != 0 {
			t.Error("initial StyleMask() has FullSizeContentView set, want clear")
		}

		if !tb.SetTitleBarStyle(platform.TitleBarCustom) {
			t.Fatal("SetTitleBarStyle(TitleBarCustom) = false, want true")
		}
		if native.native.StyleMask()&appkit.WindowStyleFullSizeContentView == 0 {
			t.Error("StyleMask() missing FullSizeContentView after switching to custom")
		}
		if inset := ctrl.SafeInset(); inset.Top < 20 || inset.Left < 50 {
			t.Errorf("custom SafeInset() = %+v, want Top >= 20 and Left >= 50", inset)
		}
		if native.titleBarStyle != platform.TitleBarCustom {
			t.Errorf("titleBarStyle = %v, want TitleBarCustom", native.titleBarStyle)
		}

		if !tb.SetTitleBarStyle(platform.TitleBarNative) {
			t.Fatal("SetTitleBarStyle(TitleBarNative) = false, want true")
		}
		if native.native.StyleMask()&appkit.WindowStyleFullSizeContentView != 0 {
			t.Error("StyleMask() still has FullSizeContentView after switching back to native")
		}
		if got := ctrl.SafeInset(); got != (geom.Edges{}) {
			t.Errorf("native SafeInset() = %+v, want zero", got)
		}
		if native.titleBarStyle != platform.TitleBarNative {
			t.Errorf("titleBarStyle = %v, want TitleBarNative", native.titleBarStyle)
		}
	})
}

func TestStartDragDefersPerformWindowDrag(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(platform.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		win, err := app.OpenWindow(platform.WindowOptions{
			Title:         "DragProbe",
			Width:         400,
			Height:        300,
			Resizable:     true,
			Hidden:        true,
			TitleBarStyle: platform.TitleBarCustom,
		}, platform.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer win.Close()
		w := win.(*Window)

		// Outside any event dispatch the current NSEvent is nil: StartDrag
		// must return safely without arming or performing a drag.
		w.pendingDrag = false
		w.StartDrag()
		if w.pendingDrag {
			t.Error("pendingDrag armed with a nil current event, want false")
		}

		// A closed window must never arm a pending drag.
		w.closed.Store(true)
		w.pendingDrag = false
		w.StartDrag()
		if w.pendingDrag {
			t.Error("pendingDrag armed on a closed window, want false")
		}
	})
}

func TestSetTitleBarStyleRestoresOpaqueBackground(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(platform.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		win, err := app.OpenWindow(platform.WindowOptions{
			Title:         "OpaqueRestore",
			Width:         400,
			Height:        300,
			Resizable:     true,
			Hidden:        true,
			Transparent:   true,
			Backdrop:      theme.BackdropWindow,
			TitleBarStyle: platform.TitleBarNative,
		}, platform.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer win.Close()

		native := win.(*Window)
		tb, ok := win.(platform.TitleBarTarget)
		if !ok {
			t.Fatal("cocoa Window must implement TitleBarTarget")
		}

		if !tb.SetTitleBarStyle(platform.TitleBarCustom) {
			t.Fatal("SetTitleBarStyle(TitleBarCustom) = false, want true")
		}
		if native.native.IsOpaque() {
			t.Error("NSWindow IsOpaque() = true in TitleBarCustom, want false")
		}

		if !tb.SetTitleBarStyle(platform.TitleBarNative) {
			t.Fatal("SetTitleBarStyle(TitleBarNative) = false, want true")
		}
		if !native.native.IsOpaque() {
			t.Error("NSWindow IsOpaque() = false after switching back to TitleBarNative, want true")
		}
	})
}

func TestWindowThemeBackdropAndTransparency(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(platform.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		var themeEvents []theme.Theme
		winIfc, err := app.OpenWindow(platform.WindowOptions{
			Title:                 "ThemeBackdropTest",
			Width:                 320,
			Height:                240,
			Resizable:             true,
			Hidden:                true,
			Backdrop:              theme.BackdropWindow,
			ColorSchemePreference: theme.PreferenceDark,
		}, platform.Handler{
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
		panelIfc, err := app.OpenWindow(platform.WindowOptions{
			Title:  "PanelTransparentTest",
			Width:  200,
			Height: 160,
			Role:   platform.WindowRolePanel,
			Hidden: true,
		}, platform.Handler{})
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

// TestWindowFrameTargets runs its checks one after another on the main thread:
// AppKit must not be touched from the goroutines t.Run starts.
func TestWindowFrameTargets(t *testing.T) {
	onMainThread(t, func() {
		defer foundation.NewAutoreleasePool().Drain()

		app, err := OpenApp(platform.AppOptions{Accessory: true})
		if err != nil {
			t.Fatalf("OpenApp: %v", err)
		}
		defer app.Quit()

		winIfc, err := app.OpenWindow(platform.WindowOptions{
			Title:     "FrameTest",
			Width:     320,
			Height:    240,
			Resizable: true,
			Hidden:    true,
		}, platform.Handler{})
		if err != nil {
			t.Fatalf("OpenWindow: %v", err)
		}
		defer winIfc.Close()
		w := winIfc.(*Window)

		w.SetPosition(120, 160)
		if got, ok := w.Position(); !ok || got.X != 120 || got.Y != 160 {
			t.Errorf("Position = %v, %v, want 120,160", got, ok)
		}

		d, ok := w.Display()
		if !ok || d.Bounds.Size.Width <= 0 || d.WorkArea.Size.Height <= 0 || d.Scale < 1 {
			t.Errorf("Display = %+v, %v", d, ok)
		}

		w.Center()
		p, ok := w.Position()
		if !ok || p.X < d.WorkArea.Origin.X || p.Y < d.WorkArea.Origin.Y {
			t.Errorf("centered Position %v is outside the work area %+v", p, d.WorkArea)
		}

		w.SetResizable(false)
		if w.native.StyleMask()&appkit.WindowStyleResizable != 0 {
			t.Error("resizable bit still set after SetResizable(false)")
		}
		w.SetResizable(true)
		if w.native.StyleMask()&appkit.WindowStyleResizable == 0 {
			t.Error("resizable bit not restored by SetResizable(true)")
		}

		w.SetContentSize(400, 300)
		if width, height, _ := w.Size(); width != 400 || height != 300 {
			t.Errorf("Size = %vx%v, want 400x300", width, height)
		}

		w.SetSizeLimits(200, 150, 500, 400)
		w.SetSizeLimits(0, 0, 0, 0)

		if w.Minimized() || w.Fullscreen() || w.Maximized() {
			t.Errorf("minimized %v fullscreen %v maximized %v, want all false",
				w.Minimized(), w.Fullscreen(), w.Maximized())
		}
	})
}
