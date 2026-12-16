package gfx_test

import (
	"context"
	"math"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	"github.com/masterkeysrd/kite/gfx/offscreen"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/gfx/ui/uitest"
	"github.com/masterkeysrd/kite/internal/gfx/host"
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
			if got := tc.state().Backdrop; got != gfx.BackdropOpaque {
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
	win := testWindow(app, gfx.WindowConfig{})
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
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 300},
	})

	App := kitex.FC("OpacityApp", func(kitex.NoProps) kitex.Node {
		opacity := ui.UseWindowState(func(s gfx.WindowState) float32 {
			return s.Opacity
		})
		return ui.Box(ui.BoxProps{ID: "op-root", Style: style.S().Padding(10)},
			ui.Box(ui.BoxProps{ID: "op-label", Style: style.S()}, kitex.Text(opacityLabel(opacity))),
		)
	})
	uitest.Mount(t, env, App())

	domtest.Expect(t, env.GetNodeByID("op-label")).ToHaveTextContent("Opacity: 1")
	if got := env.Opacity(); got != 1 {
		t.Fatalf("initial Opacity = %v, want 1", got)
	}

	env.SetOpacity(0.5)
	domtest.Expect(t, env.GetNodeByID("op-label")).ToHaveTextContent("Opacity: 0.5")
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
	domtest.Expect(t, env.GetNodeByID("op-label")).ToHaveTextContent("Opacity: 0")

	env.SetOpacity(0)
	if got := env.Opacity(); got != 0 {
		t.Fatalf("Opacity after SetOpacity(0) = %v, want 0", got)
	}
	domtest.Expect(t, env.GetNodeByID("op-label")).ToHaveTextContent("Opacity: 0")

	env.SetOpacity(2)
	if got := env.Opacity(); got != 1 {
		t.Fatalf("Opacity after SetOpacity(2) = %v, want 1", got)
	}
	domtest.Expect(t, env.GetNodeByID("op-label")).ToHaveTextContent("Opacity: 1")
}

func TestWindowOpacityNativeAndClientFallback(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 300},
	})

	// Native path: simulated OS accepts opacity, so no client-side fallback.
	env.SetNativeOpacitySupported(true)
	env.SetOpacity(0.25)
	if env.ClientOpacityActive() {
		t.Fatal("expected no client-side opacity when native opacity is supported")
	}
	if got := env.NativeTransparency(); got != 0.75 {
		t.Fatalf("NativeTransparency = %v, want 0.75 for opacity 0.25", got)
	}

	// Client-side fallback: native target declines, engine scales scene alpha.
	env.SetNativeOpacitySupported(false)
	env.SetOpacity(0.5)
	if !env.ClientOpacityActive() {
		t.Fatal("expected client-side opacity fallback when native opacity is unsupported")
	}

	App := kitex.FC("FadeApp", func(kitex.NoProps) kitex.Node {
		return ui.Box(ui.BoxProps{Style: style.S().Width(style.Px(400)).Height(style.Px(300))},
			ui.Box(ui.BoxProps{ID: "pane", Style: style.S().
				Width(style.Px(200)).Height(style.Px(100)).
				Background(style.RGB(255, 0, 0))}),
		)
	})
	mounted := uitest.Mount(t, env, App())

	scene := env.LastScene()
	if len(scene.Commands) == 0 {
		t.Fatal("expected at least one painted quad")
	}
	var found bool
	for _, c := range scene.Commands {
		if c.Kind != gfxtest.DrawRect {
			continue
		}
		q := scene.Rects[c.Index]
		if q.Background.A != 1 {
			t.Fatalf("painted quad alpha = %v: the fade is a layer, not a per-item alpha", q.Background.A)
		}
		chain := scene.LayerChain(c.Layer)
		if len(chain) != 1 || scene.Layers[chain[0]].Options.Transparency != 0.5 {
			t.Fatalf("quad %+v is in layers %v of %+v, want one root layer of transparency 0.5",
				q, chain, scene.Layers)
		}
		if q.Background.R > 0.9 && q.Background.G < 0.1 && q.Background.B < 0.1 {
			found = true
		}
	}
	if !found {
		t.Fatal("expected a red pane quad in the recorded scene")
	}

	// Restoring full opacity disables the fallback and drops the root layer.
	env.SetOpacity(1)
	if env.ClientOpacityActive() {
		t.Fatal("expected client-side opacity disabled at full opacity")
	}
	mounted.Rerender(App())
	scene = env.LastScene()
	if scene.HasLayerEffect() {
		t.Fatalf("layers at full opacity: %+v", scene.Layers)
	}
}

// Regression tests for whole-window opacity — covers the MIG-008i Wave 1 audit
// fixes: runtime SetOpacity(0) must stay fully transparent end to end, and
// repeated SetOpacity calls must not compound the clear-color alpha.
func TestWindowOpacityZeroFullyTransparent(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 300},
	})
	env.SetNativeOpacitySupported(false)

	App := kitex.FC("ZeroOpacityApp", func(kitex.NoProps) kitex.Node {
		opacity := ui.UseWindowState(func(s gfx.WindowState) float32 {
			return s.Opacity
		})
		return ui.Box(ui.BoxProps{Style: style.S().Width(style.Px(400)).Height(style.Px(300))},
			ui.Box(ui.BoxProps{ID: "op-label", Style: style.S()}, kitex.Text(opacityLabel(opacity))),
			ui.Box(ui.BoxProps{ID: "pane", Style: style.S().
				Width(style.Px(200)).Height(style.Px(100)).
				Background(style.RGB(255, 0, 0))}),
		)
	})
	mounted := uitest.Mount(t, env, App())

	for _, v := range []float32{0, -0.5} {
		env.SetOpacity(v)
		if got := env.Opacity(); got != 0 {
			t.Fatalf("Opacity after SetOpacity(%v) = %v, want 0", v, got)
		}
		domtest.Expect(t, env.GetNodeByID("op-label")).ToHaveTextContent("Opacity: 0")
		if !env.ClientOpacityActive() {
			t.Fatalf("expected client-side opacity fallback after SetOpacity(%v)", v)
		}
		if scene := env.LastScene(); len(scene.Commands) != 0 {
			t.Fatalf("a fully transparent root layer must drop its group, got %d commands after SetOpacity(%v)",
				len(scene.Commands), v)
		}
	}

	env.SetOpacity(1)
	if got := env.Opacity(); got != 1 {
		t.Fatalf("Opacity after SetOpacity(1) = %v, want 1", got)
	}
	if env.ClientOpacityActive() {
		t.Fatal("expected client-side opacity disabled at full opacity")
	}
	mounted.Rerender(App())
	if scene := env.LastScene(); scene.HasLayerEffect() {
		t.Fatalf("layers at full opacity: %+v", scene.Layers)
	}
}

func TestWindowOpacityFadesCanvasThroughTheRootLayer(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 300},
	})
	app := kitex.FC("noop", func(kitex.NoProps) kitex.Node { return ui.Box(ui.BoxProps{}) })
	mounted := uitest.Mount(t, env, app())
	want := env.LastScene().CanvasColor()
	if want.A != 1 {
		t.Fatalf("theme canvas of an opaque window = %+v, want opaque", want)
	}
	env.SetNativeOpacitySupported(false)

	env.SetOpacity(0.5)
	env.SetOpacity(0.5)
	scene := env.LastScene()
	if got := scene.CanvasColor(); got != want {
		t.Fatalf("canvas after two SetOpacity(0.5) calls = %+v, want unscaled %+v", got, want)
	}
	chain := scene.LayerChain(scene.Commands[0].Layer)
	if len(chain) != 1 || scene.Layers[chain[0]].Options.Transparency != 0.5 {
		t.Fatalf("canvas layers = %v of %+v, want one root layer of transparency 0.5 (no compounding)",
			chain, scene.Layers)
	}

	env.SetOpacity(1)
	mounted.Rerender(app())
	scene = env.LastScene()
	if got := scene.CanvasColor(); got != want {
		t.Fatalf("canvas after restoring opacity = %+v, want %+v", got, want)
	}
	if scene.Commands[0].Layer != backend.NoLayer {
		t.Fatalf("the canvas is still in layer %v at full opacity", scene.Commands[0].Layer)
	}
}

func TestReducedTransparencyLiveStyleSwitching(t *testing.T) {
	env := gfxtest.New(t, gfxtest.Config{
		Offscreen: offscreen.Config{Width: 400, Height: 300},
	})

	App := kitex.FC("TransparencyApp", func(kitex.NoProps) kitex.Node {
		return ui.Box(ui.BoxProps{Style: style.S().Width(style.Px(400)).Height(style.Px(300))},
			ui.Box(ui.BoxProps{ID: "pane", Style: style.S().
				Width(style.Px(200)).Height(style.Px(100)).
				Background(style.RGBA(255, 0, 0, 128)).
				Media(style.Q().ReducedTransparency(), style.S().Background(style.RGB(255, 0, 0)))}),
		)
	})
	uitest.Mount(t, env, App())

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

	if (gfx.WindowConfig{}).Backdrop != gfx.BackdropOpaque ||
		(gfx.PanelConfig{}).Backdrop != gfx.BackdropOpaque {
		t.Fatal("config zero values must be opaque")
	}
}

func waitUntil(t *testing.T, cond func() bool, desc string) {
	t.Helper()
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for !cond() {
		select {
		case <-deadline.C:
			t.Fatalf("timed out waiting for %s", desc)
		case <-tick.C:
		}
	}
}

func openOnStart(app *gfx.App, windows ...interface{ Open() *promise.Void }) {
	app.OnStart(func(ctx context.Context) error {
		for _, w := range windows {
			if _, err := w.Open().Await(ctx); err != nil {
				return err
			}
		}
		return nil
	})
}

func warningsOf(app *gfx.App, field string) []string {
	var out []string
	for _, w := range app.ResolvedConfig().Warnings {
		if w.Field == field {
			out = append(out, w.Message)
		}
	}
	return out
}

func TestLiveSettersUseTheSurfacesOwnCaps(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	fp.NativeOpacityIn("native")
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	native := app.CreateWindow(gfx.WindowConfig{Title: "native"})
	plain := app.CreateWindow(gfx.WindowConfig{Title: "plain"})
	openOnStart(app, native, plain)
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	t.Cleanup(func() {
		app.Quit()
		if err := <-done; err != nil {
			t.Errorf("Run: %v", err)
		}
	})
	<-fp.Running()
	waitUntil(t, func() bool {
		return len(fp.Windows()) == 2 && native.Capabilities() != 0 && plain.Capabilities() != 0
	}, "both windows to report their capabilities")

	native.SetOpacity(0.5)
	waitUntil(t, func() bool { return native.State().Opacity == 0.5 }, "native opacity")
	if got := warningsOf(app, "Opacity"); len(got) != 0 {
		t.Fatalf("a window with native opacity warned: %q", got)
	}

	plain.SetOpacity(0.5)
	waitUntil(t, func() bool { return plain.State().Opacity == 0.5 }, "client-side opacity")
	if got := warningsOf(app, "Opacity"); len(got) != 1 {
		t.Errorf("Opacity warnings = %q, want one for the window without native opacity", got)
	}
}

func openFakeSurfaces(
	t *testing.T,
	fp *gfxtest.FakePlatform,
	cfg gfx.WindowConfig,
) (*gfx.App, *gfx.WindowHandle, *gfx.PanelHandle) {
	t.Helper()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	win := app.CreateWindow(cfg)
	panel := app.CreatePanel(gfx.PanelConfig{Hidden: true})
	openOnStart(app, win, panel)
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	t.Cleanup(func() {
		app.Quit()
		if err := <-done; err != nil {
			t.Errorf("Run: %v", err)
		}
	})
	<-fp.Running()
	waitUntil(t, func() bool {
		return len(fp.Windows()) == 2 && win.Capabilities() != 0 && panel.Capabilities() != 0
	}, "both surfaces to report their capabilities")
	return app, win, panel
}

func TestToggleMaximizeRoundTrips(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	_, win, panel := openFakeSurfaces(t, fp, gfx.WindowConfig{})
	windows := fp.Windows()
	tests := []struct {
		name   string
		toggle func()
		state  func() gfx.WindowState
		native *gfxtest.FakeWindow
	}{
		{"window", win.ToggleMaximize, win.State, windows[0]},
		{"panel", panel.ToggleMaximize, panel.State, windows[1]},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tc.toggle()
			waitUntil(t, func() bool {
				return tc.state().Display == gfx.DisplayStateMaximized && tc.native.Maximized()
			}, "the surface to maximize")
			tc.toggle()
			waitUntil(t, func() bool {
				return tc.state().Display == gfx.DisplayStateNormal && !tc.native.Maximized()
			}, "the surface to restore")
		})
	}
}

func TestToggleMaximizeWithoutWindowManagementWarns(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	fp.NoWindowManagement()
	app, win, _ := openFakeSurfaces(t, fp, gfx.WindowConfig{})

	win.ToggleMaximize()
	waitUntil(t, func() bool { return len(warningsOf(app, "Maximized")) == 1 },
		"a warning for the unsupported toggle")
	if st := win.State(); st.Display != gfx.DisplayStateUnknown {
		t.Errorf("Display = %v, want unknown", st.Display)
	}
	if fp.Windows()[0].Maximized() {
		t.Error("the native window maximized although the backend has no window management")
	}
}

func pressBarControl(t *testing.T, win *gfx.WindowHandle, id string) {
	t.Helper()
	run := func(fn func()) {
		t.Helper()
		done := make(chan struct{})
		win.Post(func() {
			defer close(done)
			fn()
		})
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("timed out waiting for the platform loop")
		}
	}
	run(func() {
		bar := chrome.NewTitleBar(win, chrome.TitleBarOptions{Title: "T"})
		win.Body().AppendChild(bar.Element())
	})
	var rect geom.Rect
	waitUntil(t, func() bool {
		found := false
		run(func() {
			if el := win.Document().GetElementByID(id); el != nil {
				rect, found = el.GetBoundingClientRect()
				found = found && rect.Size.Width > 0
			}
		})
		return found
	}, "the titlebar control to lay out")
	x, y := rect.Origin.X+rect.Size.Width/2, rect.Origin.Y+rect.Size.Height/2
	run(func() {
		eng, ok := dom.HostAs[*host.Window](win.Document())
		if !ok {
			t.Error("window document has no GFX host")
			return
		}
		eng.SendMouse(x, y, event.ButtonLeft, false, false)
		eng.SendMouse(x, y, event.ButtonLeft, true, false)
	})
}

func TestTitleBarButtonsGoThroughTheWindowHandle(t *testing.T) {
	managed := gfx.WindowConfig{TitleBar: gfx.TitleBarConfig{
		Area:     gfx.TitleBarAreaOverlay,
		Controls: gfx.PresentManaged,
	}}
	t.Run("maximize toggles the window", func(t *testing.T) {
		fp := gfxtest.NewFakePlatform()
		_, win, _ := openFakeSurfaces(t, fp, managed)
		pressBarControl(t, win, "kite-titlebar-maximize")
		waitUntil(t, func() bool {
			return win.State().Display == gfx.DisplayStateMaximized && fp.Windows()[0].Maximized()
		},
			"the titlebar button to maximize the window")
	})
	t.Run("backend without window management warns and keeps state", func(t *testing.T) {
		fp := gfxtest.NewFakePlatform()
		fp.NoWindowManagement()
		app, win, _ := openFakeSurfaces(t, fp, managed)
		pressBarControl(t, win, "kite-titlebar-maximize")
		waitUntil(t, func() bool { return len(warningsOf(app, "Maximized")) == 1 },
			"a warning for the titlebar maximize button")
		if win.State().Display == gfx.DisplayStateMaximized || fp.Windows()[0].Maximized() {
			t.Error("the window maximized although the backend has no window management")
		}
	})
	t.Run("minimize warns on a backend without window management", func(t *testing.T) {
		fp := gfxtest.NewFakePlatform()
		fp.NoWindowManagement()
		app, win, _ := openFakeSurfaces(t, fp, managed)
		pressBarControl(t, win, "kite-titlebar-minimize")
		waitUntil(t, func() bool { return len(warningsOf(app, "Minimized")) == 1 },
			"a warning for the titlebar minimize button")
		if fp.Windows()[0].Minimized() {
			t.Error("the native window minimized although the backend has no window management")
		}
	})
}

func TestAppMenuHostAppearingAndDisappearingRefreshesTheWindow(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	fp.AppMenuHostAbsent()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	win := app.CreateWindow(gfx.WindowConfig{
		Menu: menu.New(menu.Submenu("File", menu.Item{ID: "new", Label: "New"})),
	})
	openOnStart(app, win)

	var (
		mu      sync.Mutex
		changes []gfx.Changed
	)
	win.OnStateChange(func(_ gfx.WindowState, c gfx.Changed) {
		mu.Lock()
		changes = append(changes, c)
		mu.Unlock()
	})
	appMenuChanges := func() int {
		mu.Lock()
		defer mu.Unlock()
		n := 0
		for _, c := range changes {
			if c&gfx.ChangedAppMenu != 0 {
				n++
			}
		}
		return n
	}
	done := make(chan error, 1)
	go func() { done <- app.Run(context.Background()) }()
	t.Cleanup(func() {
		app.Quit()
		if err := <-done; err != nil {
			t.Errorf("Run: %v", err)
		}
	})
	<-fp.Running()
	waitUntil(t, func() bool { return len(fp.Windows()) == 1 && win.Capabilities() != 0 },
		"the window to report its capabilities")
	waitUntil(t, func() bool { return win.State().Visible }, "initial menu state applied")
	native := fp.Windows()[0]

	if got := win.State().AppMenu; got != gfx.PresentManaged {
		t.Fatalf("AppMenu without a host = %v, want Managed", got)
	}
	if win.Capabilities().Has(backend.CapAppMenu) {
		t.Fatal("CapAppMenu set although no host is present")
	}
	before := appMenuChanges()

	native.SetAppMenuHost(true)
	waitUntil(t, func() bool { return win.State().AppMenu == gfx.PresentNative },
		"the app menu to move to the OS once a host appears")
	if !win.Capabilities().Has(backend.CapAppMenu) {
		t.Error("CapAppMenu not set after the host appeared")
	}
	waitUntil(t, func() bool { return !native.AppMenu().IsEmpty() },
		"the menu to be handed to the new host")
	waitUntil(t, func() bool { return appMenuChanges() > before },
		"the AppMenu state change after the host appeared")
	if got := appMenuChanges() - before; got != 1 {
		t.Errorf("AppMenu state changes after the host appeared = %d, want 1", got)
	}

	before = appMenuChanges()
	native.SetAppMenuHost(false)
	waitUntil(t, func() bool { return win.State().AppMenu == gfx.PresentManaged },
		"the app menu to return to the window once the host disappears")
	if win.Capabilities().Has(backend.CapAppMenu) {
		t.Error("CapAppMenu still set after the host disappeared")
	}
	waitUntil(t, func() bool { return native.AppMenu().IsEmpty() },
		"the OS menu bar to be cleared")
	waitUntil(t, func() bool { return appMenuChanges() > before },
		"the AppMenu state change after the host disappeared")
	if got := appMenuChanges() - before; got != 1 {
		t.Errorf("AppMenu state changes after the host disappeared = %d, want 1", got)
	}
}
