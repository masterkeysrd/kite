package gfx_test

import (
	"math"
	"strconv"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

func TestLiveBackdropFallsBackWithWarning(t *testing.T) {
	app, win, panel := liveFixture(t)
	tests := []struct {
		name   string
		set    func(gfx.Backdrop)
		state  func() gfx.WindowState
		config func() gfx.SurfaceConfig
	}{
		{"window", win.SetBackdrop, win.State, win.Config},
		{"panel", panel.SetBackdrop, panel.State, panel.Config},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.set(gfx.BackdropWindow)
			eventually(t, func() bool {
				return tc.config().Backdrop == gfx.BackdropWindow
			}, "the requested backdrop")
			if got := tc.state().Backdrop; got != gfx.BackdropNone {
				t.Errorf("State.Backdrop = %v, want none after the fallback", got)
			}
		})
	}
	eventually(t, func() bool {
		return len(warningsFor(app, "Backdrop")) == 1
	}, "one deduplicated backdrop warning")
}

func TestLiveOpacity(t *testing.T) {
	nan := float32(math.NaN())
	tests := []struct {
		name         string
		sets         []float32
		want         float32
		wantInvalid  bool
		wantFallback bool
	}{
		{"valid applies with client fallback warning", []float32{0.5}, 0.5, false, true},
		{"above one is clamped", []float32{2}, 1, false, false},
		{"below zero is clamped", []float32{-3}, 0, false, false},
		{"nan is ignored", []float32{0.25, nan}, 0.25, true, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			app, win, panel := liveFixture(t)
			surfaces := []struct {
				name   string
				set    func(float32)
				state  func() gfx.WindowState
				config func() gfx.SurfaceConfig
			}{
				{"window", win.SetOpacity, win.State, win.Config},
				{"panel", panel.SetOpacity, panel.State, panel.Config},
			}
			for _, s := range surfaces {
				for _, v := range tc.sets {
					s.set(v)
				}
				eventually(t, func() bool { return s.state().Opacity == tc.want },
					s.name+" State.Opacity")
				if got := s.config().Opacity; got != tc.want {
					t.Errorf("%s Config.Opacity = %v, want %v", s.name, got, tc.want)
				}
			}
			invalid := false
			for _, m := range warningsFor(app, "Opacity") {
				invalid = invalid || strings.Contains(m, "invalid value ignored")
			}
			if invalid != tc.wantInvalid {
				t.Errorf("invalid-value warning = %v, want %v", invalid, tc.wantInvalid)
			}
			warned := len(warningsFor(app, "Opacity")) > 0
			if want := tc.wantFallback || tc.wantInvalid; warned != want {
				t.Errorf("opacity warnings = %q", warningsFor(app, "Opacity"))
			}
		})
	}
}

func TestLiveColorSchemePreference(t *testing.T) {
	app, win, panel := liveFixture(t)

	win.SetColorSchemePreference(gfx.PreferenceDark)
	panel.SetColorSchemePreference(gfx.PreferenceLight)
	eventually(t, func() bool {
		return win.Theme().Preference == gfx.PreferenceDark &&
			panel.Theme().Preference == gfx.PreferenceLight
	}, "the window and panel preferences")

	win.SetColorSchemePreference(gfx.Preference(99))
	panel.SetColorSchemePreference(gfx.Preference(99))
	app.SetColorSchemePreference(gfx.Preference(99))
	if got := win.Config().ColorSchemePreference; got != gfx.PreferenceDark {
		t.Errorf("invalid window preference changed Config to %v", got)
	}
	if got := panel.Config().ColorSchemePreference; got != gfx.PreferenceLight {
		t.Errorf("invalid panel preference changed Config to %v", got)
	}
	if got := warningsFor(app, "ColorSchemePreference"); len(got) != 1 ||
		!strings.Contains(got[0], "invalid value ignored") {
		t.Errorf("warnings = %q, want one invalid-value warning", got)
	}

	app.SetColorSchemePreference(gfx.PreferenceLight)
	eventually(t, func() bool {
		return win.Theme().Preference == gfx.PreferenceLight
	}, "the app-wide preference to reach the window")
}

func TestLiveTitleBar(t *testing.T) {
	app, win, _ := liveFixture(t)

	win.SetTitleBar(gfx.TitleBarConfig{Area: gfx.TitleBarArea(99)})
	if got := warningsFor(app, "TitleBar"); len(got) != 1 {
		t.Fatalf("titlebar warnings after an invalid area = %q, want one", got)
	}
	if got := win.Config().TitleBar.Area; got != gfx.TitleBarAreaNative {
		t.Errorf("invalid area changed Config.TitleBar.Area to %v", got)
	}

	win.SetTitleBar(gfx.TitleBarConfig{Area: gfx.TitleBarAreaOverlay})
	eventually(t, func() bool {
		return win.Config().TitleBar.Area == gfx.TitleBarAreaOverlay
	}, "the requested titlebar area")
	eventually(t, func() bool {
		return len(warningsFor(app, "TitleBar")) > 1
	}, "the warning that the fake window cannot switch chrome")
	if got := win.State().TitleBar.Area; got != gfx.TitleBarAreaNative {
		t.Errorf("State.TitleBar.Area = %v, want native: the fake window cannot switch chrome", got)
	}
}

func TestLiveTitleBarIgnoresFrameChangeOnOpenWindow(t *testing.T) {
	app, win, _ := liveFixture(t)

	win.SetTitleBar(gfx.TitleBarConfig{Area: gfx.TitleBarAreaNone})
	if got := warningsFor(app, "TitleBar"); len(got) != 1 {
		t.Fatalf("titlebar warnings after gaining no frame = %q, want one", got)
	}
	if got := win.Config().TitleBar.Area; got != gfx.TitleBarAreaNative {
		t.Errorf("Config.TitleBar.Area = %v, want the frame kept", got)
	}
}

func TestLiveBackdropBeforeOpenIsApplied(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	win := app.AddWindow(gfx.WindowConfig{})
	win.SetBackdrop(gfx.BackdropWindow)
	if got := win.Config().Backdrop; got != gfx.BackdropWindow {
		t.Errorf("Config.Backdrop = %v, want the requested value", got)
	}
	if got := warningsFor(app, "Backdrop"); len(got) != 0 {
		t.Errorf("unexpected warnings %q", got)
	}
}

func opacityLabel(v float32) string {
	return "Opacity: " + strconv.FormatFloat(float64(v), 'g', -1, 32)
}

func TestUseWindowOpacityInitialAndReactiveUpdates(t *testing.T) {
	env := gfxtest.New(t, 400, 300)

	App := kitex.FC("OpacityApp", func(kitex.NoProps) kitex.Node {
		opacity := gfx.UseWindowState(func(s gfx.WindowState) float32 {
			return s.Opacity
		})
		return gfx.View(gfx.ViewProps{ID: "op-root", Style: style.S().Padding(10)},
			gfx.View(gfx.ViewProps{ID: "op-label", Style: style.S()}, kitex.Text(opacityLabel(opacity))),
		)
	})
	env.Render(App())

	gfxtest.Expect(t, env.GetNodeByID("op-label")).ToHaveTextContent("Opacity: 1")
	if got := env.Opacity(); got != 1 {
		t.Fatalf("initial Opacity = %v, want 1", got)
	}

	env.SetOpacity(0.5)
	gfxtest.Expect(t, env.GetNodeByID("op-label")).ToHaveTextContent("Opacity: 0.5")
	if got := env.Opacity(); got != 0.5 {
		t.Fatalf("Opacity after SetOpacity(0.5) = %v, want 0.5", got)
	}

	// Runtime clamping and zero preservation: below 0 clamps to 0 (fully
	// transparent), 0 stays fully transparent, and above 1 clamps to 1. The
	// zero-value-safe model only applies to the *initial* config; a runtime
	// SetOpacity(0) is an explicit request and must be preserved.
	env.SetOpacity(-1)
	if got := env.Opacity(); got != 0 {
		t.Fatalf("Opacity after SetOpacity(-1) = %v, want 0 (clamped, fully transparent)", got)
	}
	gfxtest.Expect(t, env.GetNodeByID("op-label")).ToHaveTextContent("Opacity: 0")

	env.SetOpacity(0)
	if got := env.Opacity(); got != 0 {
		t.Fatalf("Opacity after SetOpacity(0) = %v, want 0", got)
	}
	gfxtest.Expect(t, env.GetNodeByID("op-label")).ToHaveTextContent("Opacity: 0")

	env.SetOpacity(2)
	if got := env.Opacity(); got != 1 {
		t.Fatalf("Opacity after SetOpacity(2) = %v, want 1", got)
	}
	gfxtest.Expect(t, env.GetNodeByID("op-label")).ToHaveTextContent("Opacity: 1")
}

func TestWindowOpacityNativeAndClientFallback(t *testing.T) {
	env := gfxtest.New(t, 400, 300)

	// Native path: simulated OS accepts opacity, so no client-side fallback.
	env.SetNativeOpacitySupported(true)
	env.SetOpacity(0.4)
	if env.ClientOpacityActive() {
		t.Fatal("expected no client-side opacity when native opacity is supported")
	}
	if got := env.NativeOpacity(); got != 0.4 {
		t.Fatalf("NativeOpacity = %v, want 0.4", got)
	}

	// Client-side fallback: native target declines, engine scales scene alpha.
	env.SetNativeOpacitySupported(false)
	env.SetOpacity(0.5)
	if !env.ClientOpacityActive() {
		t.Fatal("expected client-side opacity fallback when native opacity is unsupported")
	}

	App := kitex.FC("FadeApp", func(kitex.NoProps) kitex.Node {
		return gfx.View(gfx.ViewProps{Style: style.S().Width(style.Px(400)).Height(style.Px(300))},
			gfx.View(gfx.ViewProps{ID: "pane", Style: style.S().
				Width(style.Px(200)).Height(style.Px(100)).
				Background(style.RGB(255, 0, 0))}),
		)
	})
	env.Render(App())

	scene := env.LastScene()
	if len(scene.Rects) == 0 {
		t.Fatal("expected at least one painted quad")
	}
	var found bool
	for _, q := range scene.Rects {
		if q.Background.R > 0.9 && q.Background.G < 0.1 && q.Background.B < 0.1 {
			found = true
			if math.Abs(float64(q.Background.A-0.5)) > 0.01 {
				t.Fatalf("painted quad alpha = %v, want ~0.5 under client-side opacity", q.Background.A)
			}
		}
	}
	if !found {
		t.Fatal("expected a red pane quad in the recorded scene")
	}
	// Clear color alpha scales with the client-side opacity as well.
	if scene.ClearColor.A > 0 {
		if math.Abs(float64(scene.ClearColor.A-0.5)) > 0.01 {
			t.Fatalf("ClearColor.A = %v, want ~0.5 under client-side opacity", scene.ClearColor.A)
		}
	}

	// Restoring full opacity disables the fallback and restores alpha 1.
	env.SetOpacity(1)
	if env.ClientOpacityActive() {
		t.Fatal("expected client-side opacity disabled at full opacity")
	}
	env.Render(App())
	scene = env.LastScene()
	for _, q := range scene.Rects {
		if q.Background.R > 0.9 && q.Background.G < 0.1 && q.Background.B < 0.1 {
			if math.Abs(float64(q.Background.A-1)) > 0.01 {
				t.Fatalf("painted quad alpha = %v, want 1 at full opacity", q.Background.A)
			}
		}
	}
}

// Regression tests for whole-window opacity — covers the MIG-008i Wave 1 audit
// fixes: runtime SetOpacity(0) must stay fully transparent end to end, and
// repeated SetOpacity calls must not compound the clear-color alpha.
func TestWindowOpacityZeroFullyTransparent(t *testing.T) {
	env := gfxtest.New(t, 400, 300)
	env.SetNativeOpacitySupported(false)

	App := kitex.FC("ZeroOpacityApp", func(kitex.NoProps) kitex.Node {
		opacity := gfx.UseWindowState(func(s gfx.WindowState) float32 {
			return s.Opacity
		})
		return gfx.View(gfx.ViewProps{Style: style.S().Width(style.Px(400)).Height(style.Px(300))},
			gfx.View(gfx.ViewProps{ID: "op-label", Style: style.S()}, kitex.Text(opacityLabel(opacity))),
			gfx.View(gfx.ViewProps{ID: "pane", Style: style.S().
				Width(style.Px(200)).Height(style.Px(100)).
				Background(style.RGB(255, 0, 0))}),
		)
	})
	env.Render(App())

	for _, v := range []float32{0, -0.5} {
		env.SetOpacity(v)
		if got := env.Opacity(); got != 0 {
			t.Fatalf("Opacity after SetOpacity(%v) = %v, want 0", v, got)
		}
		gfxtest.Expect(t, env.GetNodeByID("op-label")).ToHaveTextContent("Opacity: 0")
		if !env.ClientOpacityActive() {
			t.Fatalf("expected client-side opacity fallback after SetOpacity(%v)", v)
		}
		scene := env.LastScene()
		var found bool
		for _, q := range scene.Rects {
			if q.Background.R > 0.9 && q.Background.G < 0.1 && q.Background.B < 0.1 {
				found = true
				if q.Background.A != 0 {
					t.Fatalf("painted quad alpha = %v, want 0 under SetOpacity(%v)", q.Background.A, v)
				}
			}
		}
		if !found {
			t.Fatalf("expected a red pane quad in the recorded scene after SetOpacity(%v)", v)
		}
		if scene.ClearColor.A != 0 {
			t.Fatalf("ClearColor.A = %v, want 0 under SetOpacity(%v)", scene.ClearColor.A, v)
		}
	}

	env.SetOpacity(1)
	if got := env.Opacity(); got != 1 {
		t.Fatalf("Opacity after SetOpacity(1) = %v, want 1", got)
	}
	if env.ClientOpacityActive() {
		t.Fatal("expected client-side opacity disabled at full opacity")
	}
	env.Render(App())
	scene := env.LastScene()
	for _, q := range scene.Rects {
		if q.Background.R > 0.9 && q.Background.G < 0.1 && q.Background.B < 0.1 {
			if math.Abs(float64(q.Background.A-1)) > 0.01 {
				t.Fatalf("painted quad alpha = %v, want 1 at full opacity", q.Background.A)
			}
		}
	}
}

func TestWindowOpacityClearColorDoesNotCompound(t *testing.T) {
	base := style.Hex("#112233")
	// A transparent surface keeps the auto clear color transparent, so use an
	// explicit opaque base to observe alpha scaling.
	env := gfxtest.New(t, 400, 300, gfxtest.WithConfig(func(c *offscreen.Config) {
		c.ClearColor = base
	}))
	env.SetNativeOpacitySupported(false)

	env.SetOpacity(0.5)
	env.SetOpacity(0.5)
	scene := env.LastScene()
	if math.Abs(float64(scene.ClearColor.A-0.5)) > 0.01 {
		t.Fatalf("ClearColor.A after two SetOpacity(0.5) calls = %v, want ~0.5 (no compounding)", scene.ClearColor.A)
	}

	env.SetOpacity(1)
	env.Render(kitex.FC("noop", func(kitex.NoProps) kitex.Node { return gfx.View(gfx.ViewProps{}) })())
	scene = env.LastScene()
	if scene.ClearColor.A != 1 {
		t.Fatalf("ClearColor.A = %v after restoring opacity, want 1 (unscaled)", scene.ClearColor.A)
	}
	want := backend.RGBA8(base.R, base.G, base.B, base.A)
	if scene.ClearColor != want {
		t.Fatalf("ClearColor after restoring opacity = %+v, want unscaled %+v", scene.ClearColor, want)
	}
}

func TestReducedTransparencyLiveStyleSwitching(t *testing.T) {
	env := gfxtest.New(t, 400, 300)

	App := kitex.FC("TransparencyApp", func(kitex.NoProps) kitex.Node {
		return gfx.View(gfx.ViewProps{Style: style.S().Width(style.Px(400)).Height(style.Px(300))},
			gfx.View(gfx.ViewProps{ID: "pane", Style: style.S().
				Width(style.Px(200)).Height(style.Px(100)).
				Background(style.RGBA(255, 0, 0, 128)).
				Media(style.Q().ReducedTransparency(), style.S().Background(style.RGB(255, 0, 0)))}),
		)
	})
	env.Render(App())

	paneAlpha := func() float32 {
		t.Helper()
		for _, q := range env.LastScene().Rects {
			if q.Background.R > 0.9 && q.Background.G < 0.1 && q.Background.B < 0.1 {
				return q.Background.A
			}
		}
		t.Fatal("expected a red pane quad in the recorded scene")
		return 0
	}

	if env.ReducedTransparency() {
		t.Fatal("expected ReducedTransparency() == false initially")
	}
	if a := paneAlpha(); math.Abs(float64(a-0.5)) > 0.01 {
		t.Fatalf("pane alpha = %v, want ~0.5 (translucent) without reduce", a)
	}

	env.SetReducedTransparency(true)
	if !env.ReducedTransparency() {
		t.Fatal("expected ReducedTransparency() == true after SetReducedTransparency(true)")
	}
	if a := paneAlpha(); math.Abs(float64(a-1)) > 0.01 {
		t.Fatalf("pane alpha = %v, want 1 (solid) with reduce", a)
	}

	env.SetReducedTransparency(false)
	if a := paneAlpha(); math.Abs(float64(a-0.5)) > 0.01 {
		t.Fatalf("pane alpha = %v, want ~0.5 after clearing reduce", a)
	}
}

func TestTransparentZeroValueSafety(t *testing.T) {
	// Typed per-OS config zero values are Auto for every field.
	var mac gfx.MacOSWindowConfig
	var win gfx.WindowsWindowConfig
	var lin gfx.LinuxWindowConfig
	if mac.BackdropMaterial != gfx.MacOSBackdropAuto {
		t.Fatal("MacOSWindowConfig zero value must be Auto")
	}
	if win.BackdropMaterial != gfx.WindowsBackdropAuto || win.CornerPreference != gfx.WindowsCornerAuto {
		t.Fatal("WindowsWindowConfig zero value must be Auto")
	}
	if lin.DisplayBackend != gfx.LinuxBackendAuto || lin.WaylandDecoration != gfx.LinuxDecorAuto || lin.BackdropMode != gfx.LinuxBackdropAuto {
		t.Fatal("LinuxWindowConfig zero value must be Auto")
	}

	// WindowConfig / PanelConfig zero values are opaque and non-transparent.
	if (gfx.WindowConfig{}).Transparent || (gfx.PanelConfig{}).Transparent {
		t.Fatal("config zero values must be non-transparent")
	}
}
