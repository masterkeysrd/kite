package host

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/theme"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

type stubThemeHost struct {
	prefs []theme.Preference
}

func (h *stubThemeHost) SetColorSchemePreference(pref theme.Preference) {
	h.prefs = append(h.prefs, pref)
}

type canvasTarget struct {
	gputest.Recorder
	canvas backend.Color
}

func (target *canvasTarget) EndFrame() (backend.FrameOutcome, error) {
	if err := target.Recorder.EndFrame(); err != nil {
		return backend.FrameDiscarded, err
	}
	return backend.FrameSubmitted, nil
}

func (*canvasTarget) MapPoint(p geom.Point, done func(geom.Point, bool)) { done(p, false) }
func (target *canvasTarget) SetCanvasColor(c backend.Color)              { target.canvas = c }

func TestNativeCanvasFollowsTheme(t *testing.T) {
	e := New(Options{Width: 400, Height: 300, ScaleFactor: 1, ColorScheme: event.ColorSchemeDark})
	defer e.Close()
	target := new(canvasTarget)
	BindWindow(e, target)
	for _, pref := range []theme.Preference{theme.PreferenceSystem, theme.PreferenceLight,
		theme.PreferenceDark} {
		e.SetColorSchemePreference(pref)
		want := canvasColor(e.Theme().Scheme)
		if target.canvas != want || e.painter.CanvasColor() != want {
			t.Errorf("preference %v: native %v, want %v", pref, target.canvas, want)
		}
	}
}

func TestEngineThemePreferenceAndSystemUpdates(t *testing.T) {
	rec := &gputest.Recorder{}
	e := New(Options{
		Width:       400,
		Height:      300,
		ScaleFactor: 1,
		ColorScheme: event.ColorSchemeDark,
	})
	e.Bind(rec)
	defer e.Close()

	host := &stubThemeHost{}
	ConfigureThemeHost(e, host)

	var themeEvents []theme.Theme
	var schemeEvents []event.ColorScheme
	e.Document().AddEventListener(event.EventThemeChange, func(ev event.Event) {
		if te, ok := ev.(*theme.ChangeEvent); ok {
			themeEvents = append(themeEvents, te.Theme)
		}
	})
	e.Document().AddEventListener(event.EventColorSchemeChange, func(ev event.Event) {
		if se, ok := ev.(*event.ColorSchemeEvent); ok {
			schemeEvents = append(schemeEvents, se.Scheme)
		}
	})

	if got := e.Theme(); got.Scheme != theme.SchemeDark || got.SystemScheme != theme.SchemeDark || got.Preference != theme.PreferenceSystem {
		t.Fatalf("initial Theme = %+v, want dark/dark/system", got)
	}

	// Override to light: updates effective scheme, notifies host, dispatches both events.
	e.SetColorSchemePreference(theme.PreferenceLight)
	if got := e.Theme(); got.Scheme != theme.SchemeLight || got.SystemScheme != theme.SchemeDark || got.Preference != theme.PreferenceLight {
		t.Fatalf("after PreferenceLight: %+v", got)
	}
	if len(host.prefs) != 1 || host.prefs[0] != theme.PreferenceLight {
		t.Fatalf("host prefs = %v, want [light]", host.prefs)
	}
	if len(themeEvents) != 1 || len(schemeEvents) != 1 || schemeEvents[0] != event.ColorSchemeLight {
		t.Fatalf("events: theme=%d scheme=%v", len(themeEvents), schemeEvents)
	}

	// OS updates accent & accessibility while SystemScheme switches to light; effective Scheme stays light.
	accent := color.RGBA{R: 10, G: 132, B: 255, A: 255}
	e.HandleInput(&input.RawTheme{Theme: theme.Theme{
		SystemScheme:  theme.SchemeLight,
		Accent:        accent,
		ReducedMotion: true,
		HighContrast:  true,
	}})
	got := e.Theme()
	if got.Accent != accent || !got.ReducedMotion || !got.HighContrast || got.Scheme != theme.SchemeLight {
		t.Fatalf("after RawTheme: %+v", got)
	}
	if len(themeEvents) != 2 || len(schemeEvents) != 1 {
		t.Fatalf("expected ThemeChange without duplicate ColorSchemeChange: theme=%d scheme=%d", len(themeEvents), len(schemeEvents))
	}

	// OS switches back to dark while PreferenceLight is active: effective Scheme remains light.
	e.SetColorScheme(event.ColorSchemeDark)
	if e.ColorScheme() != event.ColorSchemeLight || e.Theme().SystemScheme != theme.SchemeDark {
		t.Fatalf("PreferenceLight should hold over OS dark: %+v", e.Theme())
	}

	// Switching preference back to System resolves to live SystemScheme (dark).
	e.SetColorSchemePreference(theme.PreferenceSystem)
	if e.ColorScheme() != event.ColorSchemeDark {
		t.Fatalf("PreferenceSystem should restore dark, got %v", e.ColorScheme())
	}
	if len(schemeEvents) != 2 || schemeEvents[1] != event.ColorSchemeDark {
		t.Fatalf("schemeEvents = %v, want [light dark]", schemeEvents)
	}
}

func TestEngineBackdropDrivesCanvas(t *testing.T) {
	rec := &gputest.Recorder{}
	e := New(Options{
		Width:          320,
		Height:         240,
		ScaleFactor:    1,
		ColorScheme:    event.ColorSchemeDark,
		Backdrop:       theme.BackdropPanel,
		BackdropActive: true,
	})
	e.Bind(rec)
	defer e.Close()

	var backdropEvents []bool
	e.Document().AddEventListener(event.EventBackdropChange, func(ev event.Event) {
		if be, ok := ev.(*theme.BackdropEvent); ok {
			backdropEvents = append(backdropEvents, be.Active)
		}
	})

	if !e.BackdropActive() {
		t.Fatal("expected BackdropActive() == true")
	}
	if got := e.painter.CanvasColor(); got != (backend.Color{}) {
		t.Fatalf("active backdrop canvas = %+v, want transparent", got)
	}

	// Deactivating the backdrop switches the canvas to the opaque theme color.
	e.SetBackdropActive(false)
	if got := e.painter.CanvasColor(); got.A != 1 {
		t.Fatalf("inactive backdrop canvas alpha = %v, want 1", got.A)
	}
	if len(backdropEvents) != 1 || backdropEvents[0] {
		t.Fatalf("backdropEvents = %v, want [false]", backdropEvents)
	}

	// Reactivating the backdrop makes the canvas transparent again.
	e.SetBackdropActive(true)
	if got := e.painter.CanvasColor(); got != (backend.Color{}) {
		t.Fatalf("canvas after reactivating the backdrop = %+v, want transparent", got)
	}
}

func TestSyncInitialThemeNotifiesMountedListeners(t *testing.T) {
	rec := &gputest.Recorder{}
	e := New(Options{
		Width:       320,
		Height:      240,
		ScaleFactor: 1,
		ColorScheme: event.ColorSchemeLight,
		Backdrop:    theme.BackdropWindow,
	})
	e.Bind(rec)
	defer e.Close()

	var gotThemes []theme.Theme
	var gotSchemes []event.ColorScheme
	var gotBackdrops []bool
	e.Document().AddEventListener(event.EventThemeChange, func(ev event.Event) {
		if te, ok := ev.(*theme.ChangeEvent); ok {
			gotThemes = append(gotThemes, te.Theme)
		}
	})
	e.Document().AddEventListener(event.EventColorSchemeChange, func(ev event.Event) {
		if se, ok := ev.(*event.ColorSchemeEvent); ok {
			gotSchemes = append(gotSchemes, se.Scheme)
		}
	})
	e.Document().AddEventListener(event.EventBackdropChange, func(ev event.Event) {
		if be, ok := ev.(*theme.BackdropEvent); ok {
			gotBackdrops = append(gotBackdrops, be.Active)
		}
	})

	accent := color.RGBA{R: 10, G: 132, B: 255, A: 255}
	SyncInitialTheme(e, theme.Theme{
		SystemScheme: theme.SchemeDark,
		Accent:       accent,
	}, true)

	if len(gotThemes) != 1 || gotThemes[0].Scheme != theme.SchemeDark || gotThemes[0].Accent != accent {
		t.Fatalf("gotThemes = %+v, want dark with accent", gotThemes)
	}
	if len(gotSchemes) != 1 || gotSchemes[0] != event.ColorSchemeDark {
		t.Fatalf("gotSchemes = %v, want [dark]", gotSchemes)
	}
	if len(gotBackdrops) != 1 || !gotBackdrops[0] {
		t.Fatalf("gotBackdrops = %v, want [true]", gotBackdrops)
	}
	if got := e.painter.CanvasColor(); got != (backend.Color{}) {
		t.Fatalf("canvas after SyncInitialTheme(backdrop=true) = %+v, want transparent", got)
	}

	// Calling SyncInitialTheme again with identical values does not emit duplicate events.
	SyncInitialTheme(e, theme.Theme{
		SystemScheme: theme.SchemeDark,
		Accent:       accent,
	}, true)
	if len(gotThemes) != 1 || len(gotSchemes) != 1 || len(gotBackdrops) != 1 {
		t.Fatalf("duplicate events on identical SyncInitialTheme: themes=%d schemes=%d backdrops=%d", len(gotThemes), len(gotSchemes), len(gotBackdrops))
	}
}

type stubBackdropHost struct {
	eng       *Window
	supported bool
	calls     []theme.Backdrop
}

func (h *stubBackdropHost) SetBackdrop(b theme.Backdrop) {
	h.calls = append(h.calls, b)
	h.eng.SetBackdropActive(h.supported && b != theme.BackdropOpaque)
}

func TestEngineSetBackdropAndCanvasReset(t *testing.T) {
	rec := &gputest.Recorder{}
	e := New(Options{
		Width:       320,
		Height:      240,
		ScaleFactor: 1,
		ColorScheme: event.ColorSchemeDark,
	})
	e.Bind(rec)
	defer e.Close()

	host := &stubBackdropHost{eng: e, supported: true}
	ConfigureBackdropHost(e, host)

	var events []theme.Backdrop
	e.Document().AddEventListener(event.EventBackdropChange, func(ev event.Event) {
		if be, ok := ev.(*theme.BackdropEvent); ok {
			events = append(events, be.Backdrop)
		}
	})

	if e.EffectiveBackdrop() != theme.BackdropOpaque || e.MediaContext().Backdrop != theme.BackdropOpaque {
		t.Fatalf("initial EffectiveBackdrop = %v, want opaque", e.EffectiveBackdrop())
	}

	e.SetBackdrop(theme.BackdropWindow)
	if !e.BackdropActive() {
		t.Fatal("no backdrop active after SetBackdrop(BackdropWindow)")
	}
	if e.Backdrop() != theme.BackdropWindow || e.EffectiveBackdrop() != theme.BackdropWindow || e.MediaContext().Backdrop != theme.BackdropWindow {
		t.Fatalf("after BackdropWindow: pref=%v eff=%v ctx=%v", e.Backdrop(), e.EffectiveBackdrop(), e.MediaContext().Backdrop)
	}
	if got := e.painter.CanvasColor(); got != (backend.Color{}) {
		t.Fatalf("canvas under BackdropWindow = %+v, want transparent", got)
	}

	// Switch material in place (Window -> Sidebar) dispatches BackdropEvent with BackdropSidebar.
	e.SetBackdrop(theme.BackdropSidebar)
	if !e.BackdropActive() {
		t.Fatal("no backdrop active after SetBackdrop(BackdropSidebar)")
	}
	if e.EffectiveBackdrop() != theme.BackdropSidebar || e.MediaContext().Backdrop != theme.BackdropSidebar {
		t.Fatalf("after BackdropSidebar: eff=%v ctx=%v", e.EffectiveBackdrop(), e.MediaContext().Backdrop)
	}

	// Disabling the backdrop restores the opaque theme canvas.
	e.SetBackdrop(theme.BackdropOpaque)
	if e.EffectiveBackdrop() != theme.BackdropOpaque || e.BackdropActive() {
		t.Fatalf("after BackdropOpaque: eff=%v active=%v", e.EffectiveBackdrop(), e.BackdropActive())
	}
	if got := e.painter.CanvasColor(); got.A != 1 {
		t.Fatalf("canvas after disabling backdrop has alpha %v, want 1", got.A)
	}

	if len(events) != 3 || events[0] != theme.BackdropWindow || events[1] != theme.BackdropSidebar || events[2] != theme.BackdropOpaque {
		t.Fatalf("events = %v, want [window sidebar opaque]", events)
	}
}

// TestEngineMaterialActive checks that only an active material counts: a
// see-through window without one is active but has no material behind it.
func TestEngineMaterialActive(t *testing.T) {
	tests := []struct {
		backdrop theme.Backdrop
		active   bool
		want     bool
	}{
		{theme.BackdropOpaque, false, false},
		{theme.BackdropTransparent, true, false},
		{theme.BackdropPanel, true, true},
		{theme.BackdropWindow, true, true},
		{theme.BackdropSidebar, true, true},
		{theme.BackdropWindow, false, false},
	}
	for _, tc := range tests {
		e := New(Options{
			Width: 100, Height: 100, ScaleFactor: 1,
			Backdrop: tc.backdrop, BackdropActive: tc.active,
		})
		if got := e.MaterialActive(); got != tc.want {
			t.Errorf("MaterialActive(%v, active=%v) = %v, want %v",
				tc.backdrop, tc.active, got, tc.want)
		}
		e.Close()
	}
}
