package gfxtest_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
)

func warningsFor(app *gfx.App, field string) []string {
	var out []string
	for _, w := range app.ResolvedConfig().Warnings {
		if w.Field == field {
			out = append(out, w.Message)
		}
	}
	return out
}

func eventually(t *testing.T, cond func() bool, what string) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(time.Millisecond)
	}
}

func waitCapsKnown(t *testing.T, eng *gfx.Engine) {
	t.Helper()
	eventually(t, func() bool { return eng.Caps() != 0 }, "the surface to report its capabilities")
}

// liveFixture runs an app with one window and one panel on a fake platform
// that has no backdrop and no native opacity support.
func liveFixture(t *testing.T) (*gfx.App, *gfx.WindowHandle, *gfx.PanelHandle) {
	t.Helper()
	fp := gfxtest.NewFakePlatform()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	win := app.AddWindow(gfx.WindowConfig{})
	panel := app.AddPanel(gfx.PanelConfig{})
	stop := runApp(t, app)
	t.Cleanup(func() {
		if err := stop(); err != nil {
			t.Errorf("Run: %v", err)
		}
	})
	waitOpened(t, fp)
	waitOpened(t, fp)
	select {
	case <-fp.Running():
	case <-time.After(5 * time.Second):
		t.Fatal("app did not reach its event loop")
	}
	waitCapsKnown(t, win.Engine())
	waitCapsKnown(t, panel.Engine())
	return app, win, panel
}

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
