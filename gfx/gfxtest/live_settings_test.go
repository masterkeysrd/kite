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

func waitCapsKnown(t *testing.T, eng *gfx.Engine) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for eng.Caps() == 0 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if eng.Caps() == 0 {
		t.Fatal("surface never reported its capabilities")
	}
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
		name string
		set  func(gfx.Backdrop) bool
		get  func() gfx.Backdrop
	}{
		{"window", win.SetBackdrop, win.Backdrop},
		{"panel", panel.SetBackdrop, panel.Backdrop},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if tc.set(gfx.BackdropWindow) {
				t.Error("SetBackdrop reported an active backdrop on a backend without support")
			}
			if got := tc.get(); got != gfx.BackdropNone {
				t.Errorf("Backdrop = %v, want none after the fallback", got)
			}
		})
	}
	if got := warningsFor(app, "Backdrop"); len(got) != 1 {
		t.Errorf("backdrop warnings = %q, want one deduplicated warning", got)
	}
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
				name string
				set  func(float32)
				get  func() float32
			}{
				{"window", win.SetOpacity, win.Opacity},
				{"panel", panel.SetOpacity, panel.Opacity},
			}
			for _, s := range surfaces {
				for _, v := range tc.sets {
					s.set(v)
				}
				if got := s.get(); got != tc.want {
					t.Errorf("%s opacity = %v, want %v", s.name, got, tc.want)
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
	if got := win.Theme().Preference; got != gfx.PreferenceDark {
		t.Errorf("window preference = %v, want dark", got)
	}
	if got := panel.Theme().Preference; got != gfx.PreferenceLight {
		t.Errorf("panel preference = %v, want light", got)
	}

	win.SetColorSchemePreference(gfx.Preference(99))
	panel.SetColorSchemePreference(gfx.Preference(99))
	app.SetColorSchemePreference(gfx.Preference(99))
	if got := win.Theme().Preference; got != gfx.PreferenceDark {
		t.Errorf("invalid window preference changed state to %v", got)
	}
	if got := panel.Theme().Preference; got != gfx.PreferenceLight {
		t.Errorf("invalid panel preference changed state to %v", got)
	}
	if got := warningsFor(app, "ColorSchemePreference"); len(got) != 1 ||
		!strings.Contains(got[0], "invalid value ignored") {
		t.Errorf("warnings = %q, want one invalid-value warning", got)
	}

	app.SetColorSchemePreference(gfx.PreferenceLight)
	if got := win.Theme().Preference; got != gfx.PreferenceLight {
		t.Errorf("window preference after app change = %v, want light", got)
	}
}

func TestLiveTitleBarStyleInvalidIsIgnored(t *testing.T) {
	app, win, _ := liveFixture(t)
	if win.SetTitleBarStyle(gfx.TitleBarStyle(99)) {
		t.Error("SetTitleBarStyle accepted an unknown style")
	}
	if got := warningsFor(app, "TitleBarStyle"); len(got) != 1 {
		t.Errorf("titlebar warnings = %q, want one", got)
	}
}

func TestLiveBackdropBeforeOpenIsApplied(t *testing.T) {
	fp := gfxtest.NewFakePlatform()
	app := gfxtest.NewApp(t, gfx.AppConfig{}, fp)
	win := app.AddWindow(gfx.WindowConfig{})
	win.SetBackdrop(gfx.BackdropWindow)
	if got := win.Backdrop(); got != gfx.BackdropWindow {
		t.Errorf("Backdrop = %v, want the requested value while capabilities are unknown", got)
	}
	if got := warningsFor(app, "Backdrop"); len(got) != 0 {
		t.Errorf("unexpected warnings %q", got)
	}
}
