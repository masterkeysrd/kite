package engine

import (
	"image/color"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/style"
	input "github.com/masterkeysrd/kite/internal/event"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

type stubThemeHost struct {
	prefs []theme.Preference
}

func (h *stubThemeHost) SetColorSchemePreference(pref theme.Preference) {
	h.prefs = append(h.prefs, pref)
}

func TestEngineThemePreferenceAndSystemUpdates(t *testing.T) {
	rec := &gputest.Recorder{}
	e := New(Options{
		Width:       400,
		Height:      300,
		ScaleFactor: 1,
		ColorScheme: event.ColorSchemeDark,
	})
	e.Bind(rec, rec)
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
	e.HandleInput(&input.RawColorScheme{Scheme: event.ColorSchemeDark})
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

func TestEngineBackdropAutoClearColor(t *testing.T) {
	rec := &gputest.Recorder{}
	e := New(Options{
		Width:          320,
		Height:         240,
		ScaleFactor:    1,
		ColorScheme:    event.ColorSchemeDark,
		Backdrop:       theme.BackdropPanel,
		BackdropActive: true,
	})
	e.Bind(rec, rec)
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
	if got := e.painter.Scene.ClearColor(); got != (backend.Color{}) {
		t.Fatalf("active backdrop clearColor = %+v, want transparent", got)
	}

	// Deactivating backdrop switches auto clearColor to opaque dark fallback.
	e.SetBackdropActive(false)
	if got := e.painter.Scene.ClearColor(); got.A != 1 {
		t.Fatalf("inactive backdrop clearColor alpha = %v, want 1", got.A)
	}
	if len(backdropEvents) != 1 || backdropEvents[0] {
		t.Fatalf("backdropEvents = %v, want [false]", backdropEvents)
	}

	// Explicit SetClearColor disables automatic switching.
	e.SetClearColor(style.RGBA(12, 34, 56, 200))
	e.SetBackdropActive(true)
	want := backend.RGBA8(12, 34, 56, 200)
	if got := e.painter.Scene.ClearColor(); got != want {
		t.Fatalf("explicit clearColor overwritten: got %+v, want %+v", got, want)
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
	e.Bind(rec, rec)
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
	if got := e.painter.Scene.ClearColor(); got != (backend.Color{}) {
		t.Fatalf("ClearColor after SyncInitialTheme(backdrop=true) = %+v, want transparent", got)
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
	supported bool
	calls     []theme.Backdrop
}

func (h *stubBackdropHost) SetBackdrop(b theme.Backdrop) bool {
	h.calls = append(h.calls, b)
	return h.supported && b != theme.BackdropNone
}

func TestEngineSetBackdropAndAutoClearColorReset(t *testing.T) {
	rec := &gputest.Recorder{}
	e := New(Options{
		Width:       320,
		Height:      240,
		ScaleFactor: 1,
		ColorScheme: event.ColorSchemeDark,
	})
	e.Bind(rec, rec)
	defer e.Close()

	host := &stubBackdropHost{supported: true}
	ConfigureBackdropHost(e, host)

	var events []theme.Backdrop
	e.Document().AddEventListener(event.EventBackdropChange, func(ev event.Event) {
		if be, ok := ev.(*theme.BackdropEvent); ok {
			events = append(events, be.Backdrop)
		}
	})

	if e.EffectiveBackdrop() != theme.BackdropNone || e.MediaContext().Backdrop != theme.BackdropNone {
		t.Fatalf("initial EffectiveBackdrop = %v, want none", e.EffectiveBackdrop())
	}

	if !e.SetBackdrop(theme.BackdropWindow) {
		t.Fatal("SetBackdrop(BackdropWindow) returned false")
	}
	if e.Backdrop() != theme.BackdropWindow || e.EffectiveBackdrop() != theme.BackdropWindow || e.MediaContext().Backdrop != theme.BackdropWindow {
		t.Fatalf("after BackdropWindow: pref=%v eff=%v ctx=%v", e.Backdrop(), e.EffectiveBackdrop(), e.MediaContext().Backdrop)
	}
	if got := e.painter.Scene.ClearColor(); got != (backend.Color{}) {
		t.Fatalf("ClearColor under BackdropWindow = %+v, want transparent", got)
	}

	// Switch material in place (Window -> Sidebar) dispatches BackdropEvent with BackdropSidebar.
	if !e.SetBackdrop(theme.BackdropSidebar) {
		t.Fatal("SetBackdrop(BackdropSidebar) returned false")
	}
	if e.EffectiveBackdrop() != theme.BackdropSidebar || e.MediaContext().Backdrop != theme.BackdropSidebar {
		t.Fatalf("after BackdropSidebar: eff=%v ctx=%v", e.EffectiveBackdrop(), e.MediaContext().Backdrop)
	}

	// Disabling backdrop restores opaque ClearColor.
	if e.SetBackdrop(theme.BackdropNone) {
		t.Fatal("SetBackdrop(BackdropNone) returned true")
	}
	if e.EffectiveBackdrop() != theme.BackdropNone || e.BackdropActive() {
		t.Fatalf("after BackdropNone: eff=%v active=%v", e.EffectiveBackdrop(), e.BackdropActive())
	}
	if got := e.painter.Scene.ClearColor(); got.A != 1 {
		t.Fatalf("ClearColor after disabling backdrop has alpha %v, want 1", got.A)
	}

	if len(events) != 3 || events[0] != theme.BackdropWindow || events[1] != theme.BackdropSidebar || events[2] != theme.BackdropNone {
		t.Fatalf("events = %v, want [window sidebar none]", events)
	}
}
