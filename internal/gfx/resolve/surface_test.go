package resolve

import (
	"math"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func linuxTraits() backend.Traits { return backend.Traits{ShortcutOS: "linux"} }

var macSidebar = SurfaceSpec{
	MacOS: backend.MacOSWindowConfig{
		BackdropMaterial: backend.MacOSBackdropSidebar,
	},
}

func TestResolveSurfaceFallbacks(t *testing.T) {
	tests := []struct {
		name      string
		os        string
		caps      backend.Caps
		known     bool
		spec      SurfaceSpec
		wantField string
		check     func(Resolved) bool
	}{
		{"backdrop without cap", "linux", backend.CapOpacity, true, SurfaceSpec{Backdrop: theme.BackdropWindow}, "Backdrop",
			func(r Resolved) bool { return r.Spec.Backdrop == theme.BackdropOpaque }},
		{"backdrop with cap", "linux", backend.CapBackdrop, true, SurfaceSpec{Backdrop: theme.BackdropWindow}, "",
			func(r Resolved) bool { return r.Spec.Backdrop == theme.BackdropWindow }},
		{"backdrop caps unknown", "linux", 0, false, SurfaceSpec{Backdrop: theme.BackdropWindow}, "",
			func(r Resolved) bool { return r.Spec.Backdrop == theme.BackdropWindow }},
		{"transparent backdrop without cap", "linux", 0, true,
			SurfaceSpec{Backdrop: theme.BackdropTransparent}, "Backdrop",
			func(r Resolved) bool { return r.Spec.Backdrop == theme.BackdropOpaque }},
		{"transparent backdrop with cap", "linux", backend.CapBackdrop, true,
			SurfaceSpec{Backdrop: theme.BackdropTransparent}, "",
			func(r Resolved) bool { return r.Spec.Backdrop == theme.BackdropTransparent }},
		{"opacity without cap", "linux", 0, true, SurfaceSpec{Opacity: 0.5}, "Opacity",
			func(r Resolved) bool { return r.Spec.Opacity == 0.5 }},
		{"macos settings on linux", "linux", 0, false, macSidebar, "MacOS",
			func(r Resolved) bool { return r.Spec.MacOS == (backend.MacOSWindowConfig{}) }},
		{"macos settings on darwin", "darwin", 0, false, macSidebar, "",
			func(r Resolved) bool { return r.Spec.MacOS == macSidebar.MacOS }},
		{"windows settings on darwin", "darwin", 0, false, SurfaceSpec{Windows: backend.WindowsWindowConfig{BackdropMaterial: backend.WindowsBackdropMica}}, "Windows",
			func(r Resolved) bool { return r.Spec.Windows == (backend.WindowsWindowConfig{}) }},
		{"linux settings on windows", "windows", 0, false, SurfaceSpec{Linux: backend.LinuxWindowConfig{BackdropMode: backend.LinuxBackdropNone}}, "Linux",
			func(r Resolved) bool { return r.Spec.Linux == (backend.LinuxWindowConfig{}) }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := New(backend.Traits{ShortcutOS: tc.os})
			resolve := h.Resolve
			if tc.known {
				resolve = func(spec SurfaceSpec) (Resolved, []Warning, error) {
					return h.ResolveFor(spec, tc.caps)
				}
			}
			res, warns, err := resolve(tc.spec)
			if err != nil {
				t.Fatalf("Resolve: %v", err)
			}
			switch {
			case tc.wantField == "" && len(warns) != 0:
				t.Errorf("unexpected warnings: %v", warns)
			case tc.wantField != "" && (len(warns) != 1 || warns[0].Field != tc.wantField):
				t.Errorf("warnings = %v, want one for %s", warns, tc.wantField)
			}
			if !tc.check(res) {
				t.Errorf("unexpected resolved spec: %+v", res.Spec)
			}
		})
	}
}

func TestResolveSurfaceInvalid(t *testing.T) {
	h := New(linuxTraits())
	tests := []struct {
		name string
		spec SurfaceSpec
		want string
	}{
		{"negative width", SurfaceSpec{Width: -1}, "Width"},
		{"opacity above one", SurfaceSpec{Opacity: 1.5}, "Opacity"},
		{"unknown backdrop", SurfaceSpec{Backdrop: 9}, "Backdrop"},
		{"unknown preference", SurfaceSpec{ColorSchemePreference: 9}, "ColorSchemePreference"},
		{"unknown linux setting", SurfaceSpec{Linux: backend.LinuxWindowConfig{DisplayBackend: 9}}, "Linux window setting"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := h.Resolve(tc.spec); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want mention of %q", err, tc.want)
			}
		})
	}
}

func TestCheckWindow(t *testing.T) {
	h := New(linuxTraits())
	if err := h.CheckWindow(backend.WindowOptions{Width: 800, Height: 600}); err != nil {
		t.Fatalf("CheckWindow of valid options: %v", err)
	}
	if err := h.CheckWindow(backend.WindowOptions{Transparency: -1}); err == nil {
		t.Error("CheckWindow must reject invalid options")
	}
}

func TestSpecFromOptionsConvertsTransparencyToOpacity(t *testing.T) {
	nan := float32(math.NaN())
	for _, tc := range []struct {
		name         string
		transparency float32
		want         float32
	}{
		{"zero options are fully visible", 0, 1},
		{"quarter", 0.25, 0.75},
		{"invisible", 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := SpecFromOptions(backend.WindowOptions{Transparency: tc.transparency}).Opacity
			if got != tc.want {
				t.Errorf("Opacity = %v, want %v", got, tc.want)
			}
		})
	}
	if got := SpecFromOptions(backend.WindowOptions{Transparency: nan}).Opacity; got == got {
		t.Errorf("NaN transparency gave opacity %v, want NaN so Resolve rejects it", got)
	}
}

func TestHostDedupesWarnings(t *testing.T) {
	h := New(linuxTraits())
	opts := backend.WindowOptions{Width: 800, Height: 600}
	opts.MacOS = macSidebar.MacOS
	for range 3 {
		if err := h.CheckWindow(opts); err != nil {
			t.Fatal(err)
		}
	}
	if got := h.Warnings(); len(got) != 1 || got[0].Field != "MacOS" {
		t.Errorf("warnings = %v, want a single deduplicated MacOS warning", got)
	}
}

// TestResolveForUsesTheSurfacesOwnCaps covers two windows of one app whose
// backends differ: each must be judged by its own capabilities, not by
// whichever window opened first.
func TestResolveForUsesTheSurfacesOwnCaps(t *testing.T) {
	h := New(linuxTraits())
	backdrop := SurfaceSpec{Backdrop: theme.BackdropWindow, Opacity: 0.5}
	tests := []struct {
		name         string
		caps         backend.Caps
		wantBackdrop theme.Backdrop
		wantWarnings int
	}{
		{"first window supports both", backend.CapBackdrop | backend.CapOpacity,
			theme.BackdropWindow, 0},
		{"second window supports neither", 0, theme.BackdropOpaque, 2},
		{"third window supports backdrop only", backend.CapBackdrop, theme.BackdropWindow, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res, warns, err := h.ResolveFor(backdrop, tc.caps)
			if err != nil {
				t.Fatalf("ResolveFor: %v", err)
			}
			if res.Spec.Backdrop != tc.wantBackdrop {
				t.Errorf("Backdrop = %v, want %v", res.Spec.Backdrop, tc.wantBackdrop)
			}
			if len(warns) != tc.wantWarnings {
				t.Errorf("warnings = %v, want %d", warns, tc.wantWarnings)
			}
		})
	}
}

func TestResolveLiveUsesTheSurfacesOwnCaps(t *testing.T) {
	h := New(linuxTraits())
	spec := SurfaceSpec{Backdrop: theme.BackdropWindow}
	withCap, ok := h.ResolveLive("Backdrop", spec, backend.CapBackdrop)
	if !ok || withCap.Backdrop != theme.BackdropWindow {
		t.Fatalf("window with the capability: got %+v, ok=%v", withCap, ok)
	}
	if got := h.Warnings(); len(got) != 0 {
		t.Fatalf("a window with the capability must not warn: %v", got)
	}
	without, ok := h.ResolveLive("Backdrop", spec, 0)
	if !ok || without.Backdrop != theme.BackdropOpaque {
		t.Fatalf("window without the capability: got %+v, ok=%v", without, ok)
	}
	if got := h.Warnings(); len(got) != 1 || got[0].Field != "Backdrop" {
		t.Errorf("warnings = %v, want one Backdrop warning", got)
	}
}

func TestResolveUnopenedChecksValidityOnly(t *testing.T) {
	h := New(linuxTraits())
	got, ok := h.ResolveUnopened("Backdrop", SurfaceSpec{Backdrop: theme.BackdropWindow})
	if !ok || got.Backdrop != theme.BackdropWindow {
		t.Errorf("ResolveUnopened = %+v, ok=%v; capabilities are unknown so nothing falls back", got, ok)
	}
	if _, ok := h.ResolveUnopened("Backdrop", SurfaceSpec{Backdrop: 9}); ok {
		t.Error("an unknown backdrop must be ignored")
	}
	if got := h.Warnings(); len(got) != 1 || got[0].Field != "Backdrop" {
		t.Errorf("warnings = %v, want one for the invalid value", got)
	}
}

func TestResolveLive(t *testing.T) {
	nan := float32(math.NaN())
	tests := []struct {
		name      string
		caps      backend.Caps
		field     string
		spec      SurfaceSpec
		wantOK    bool
		wantField string
		check     func(SurfaceSpec) bool
	}{
		{"valid backdrop", backend.CapBackdrop, "Backdrop",
			SurfaceSpec{Backdrop: theme.BackdropWindow}, true, "",
			func(s SurfaceSpec) bool { return s.Backdrop == theme.BackdropWindow }},
		{"backdrop without cap falls back", backend.CapOpacity, "Backdrop",
			SurfaceSpec{Backdrop: theme.BackdropWindow}, true, "Backdrop",
			func(s SurfaceSpec) bool { return s.Backdrop == theme.BackdropOpaque }},
		{"opacity without cap applies with warning", 0, "Opacity",
			SurfaceSpec{Opacity: 0.5}, true, "Opacity",
			func(s SurfaceSpec) bool { return s.Opacity == 0.5 }},
		{"valid preference", 0, "ColorSchemePreference",
			SurfaceSpec{ColorSchemePreference: theme.PreferenceDark}, true, "",
			func(s SurfaceSpec) bool { return s.ColorSchemePreference == theme.PreferenceDark }},
		{"nan opacity is ignored", backend.CapOpacity, "Opacity",
			SurfaceSpec{Opacity: nan}, false, "Opacity",
			func(s SurfaceSpec) bool { return s.Opacity != s.Opacity }},
		{"unknown backdrop is ignored", backend.CapBackdrop, "Backdrop",
			SurfaceSpec{Backdrop: 9}, false, "Backdrop",
			func(s SurfaceSpec) bool { return s.Backdrop == 9 }},
		{"unknown preference is ignored", 0, "ColorSchemePreference",
			SurfaceSpec{ColorSchemePreference: 9}, false, "ColorSchemePreference",
			func(s SurfaceSpec) bool { return s.ColorSchemePreference == 9 }},
		{"unknown title bar area is ignored", 0, "TitleBar",
			SurfaceSpec{TitleBarArea: 9}, false, "TitleBar",
			func(s SurfaceSpec) bool { return s.TitleBarArea == 9 }},
		{"unknown title bar controls are ignored", 0, "TitleBar",
			SurfaceSpec{TitleBarControls: 9}, false, "TitleBar",
			func(s SurfaceSpec) bool { return s.TitleBarControls == 9 }},
		{"valid size", 0, "Size",
			SurfaceSpec{Width: 640, Height: 480}, true, "",
			func(s SurfaceSpec) bool { return s.Width == 640 && s.Height == 480 }},
		{"nan size is ignored", 0, "Size",
			SurfaceSpec{Width: nan, Height: 480}, false, "Size",
			func(s SurfaceSpec) bool { return s.Height == 480 }},
		{"negative size is ignored", 0, "Size",
			SurfaceSpec{Width: -1, Height: 480}, false, "Size",
			func(s SurfaceSpec) bool { return s.Width == -1 }},
		{"valid size limits", 0, "MaxSize",
			SurfaceSpec{MinWidth: 100, MaxWidth: 200, MinHeight: 50, MaxHeight: 0}, true, "",
			func(s SurfaceSpec) bool { return s.MaxWidth == 200 }},
		{"min wider than max is ignored", 0, "MinSize",
			SurfaceSpec{MinWidth: 300, MaxWidth: 200}, false, "MinSize",
			func(s SurfaceSpec) bool { return s.MinWidth == 300 }},
		{"min taller than max is ignored", 0, "MaxSize",
			SurfaceSpec{MinHeight: 300, MaxHeight: 200}, false, "MaxSize",
			func(s SurfaceSpec) bool { return s.MinHeight == 300 }},
		{"negative max is ignored", 0, "MaxSize",
			SurfaceSpec{MaxWidth: -5}, false, "MaxSize",
			func(s SurfaceSpec) bool { return s.MaxWidth == -5 }},
		{"negative position is valid", 0, "Position",
			SurfaceSpec{X: -1200, Y: -40}, true, "",
			func(s SurfaceSpec) bool { return s.X == -1200 && s.Y == -40 }},
		{"nan position is ignored", 0, "Position",
			SurfaceSpec{X: nan}, false, "Position",
			func(s SurfaceSpec) bool { return s.X != s.X }},
		{"infinite position is ignored", 0, "Position",
			SurfaceSpec{Y: float32(math.Inf(-1))}, false, "Position",
			func(s SurfaceSpec) bool { return s.Y < 0 }},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := New(linuxTraits())
			got, ok := h.ResolveLive(tc.field, tc.spec, tc.caps)
			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}
			if !tc.check(got) {
				t.Errorf("unexpected spec: %+v", got)
			}
			warns := h.Warnings()
			switch {
			case tc.wantField == "" && len(warns) != 0:
				t.Errorf("unexpected warnings: %v", warns)
			case tc.wantField != "" && (len(warns) != 1 || warns[0].Field != tc.wantField):
				t.Errorf("warnings = %v, want one for %s", warns, tc.wantField)
			}
		})
	}
}

func TestResolveLiveWarningsAreDeduplicatedAndLogged(t *testing.T) {
	var sb strings.Builder
	h := New(linuxTraits())
	h.SetDebugOutput(&sb)
	for range 3 {
		h.ResolveLive("Backdrop", SurfaceSpec{Backdrop: theme.BackdropWindow}, backend.CapOpacity)
	}
	if got := h.Warnings(); len(got) != 1 {
		t.Errorf("warnings = %v, want one deduplicated backdrop warning", got)
	}
	if n := strings.Count(sb.String(), "gfx: warning: Backdrop"); n != 1 {
		t.Errorf("debug output has %d backdrop warnings, want 1:\n%s", n, sb.String())
	}
}

func TestRequireCaps(t *testing.T) {
	tests := []struct {
		name     string
		caps     backend.Caps
		need     backend.Caps
		want     bool
		wantWarn bool
	}{
		{"supported", backend.CapWindowPosition, backend.CapWindowPosition, true, false},
		{"supported among others",
			backend.CapWindowPosition | backend.CapFullscreen, backend.CapFullscreen, true, false},
		{"unsupported warns", backend.CapFullscreen, backend.CapWindowPosition, false, true},
		{"no caps warns", 0, backend.CapActivation, false, true},
		{"needing nothing passes", 0, 0, true, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			h := New(linuxTraits())
			if got := h.RequireCaps("Position", tc.caps, tc.need, "moving the window"); got != tc.want {
				t.Fatalf("RequireCaps = %v, want %v", got, tc.want)
			}
			warns := h.Warnings()
			if tc.wantWarn && (len(warns) != 1 || warns[0].Field != "Position") {
				t.Errorf("warnings = %v, want one for Position", warns)
			}
			if !tc.wantWarn && len(warns) != 0 {
				t.Errorf("unexpected warnings: %v", warns)
			}
		})
	}
}

func TestClampOpacity(t *testing.T) {
	inf := float32(math.Inf(1))
	tests := []struct {
		in, want float32
	}{
		{-1, 0}, {0, 0}, {0.25, 0.25}, {1, 1}, {2, 1}, {inf, 1}, {-inf, 0},
	}
	for _, tc := range tests {
		if got := ClampOpacity(tc.in); got != tc.want {
			t.Errorf("ClampOpacity(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
	if got := ClampOpacity(float32(math.NaN())); got == got {
		t.Errorf("ClampOpacity(NaN) = %v, want NaN", got)
	}
}

func TestDebugOutputIsOptional(t *testing.T) {
	var sb strings.Builder
	h := New(linuxTraits())
	h.SetDebugOutput(&sb)
	h.Warn("Field", "message")
	if got, want := sb.String(), "gfx: warning: Field: message\n"; got != want {
		t.Errorf("debug output = %q, want %q", got, want)
	}
	quiet := New(linuxTraits())
	quiet.Warn("Field", "message")
	if got := quiet.Warnings(); len(got) != 1 {
		t.Errorf("warnings = %v, want one", got)
	}
}

func TestToggle(t *testing.T) {
	tests := []struct {
		name      string
		opt       backend.Toggle
		env       string
		want      Setting[bool]
		wantWarns int
	}{
		{"explicit on beats env", backend.ToggleOn, "0", Setting[bool]{true, SourceOption}, 0},
		{"explicit off beats env", backend.ToggleOff, "1", Setting[bool]{false, SourceOption}, 0},
		{"env applies", backend.ToggleAuto, "1", Setting[bool]{true, SourceEnv}, 0},
		{"empty env is auto", backend.ToggleAuto, " ", Setting[bool]{}, 0},
		{"invalid env warns", backend.ToggleAuto, "maybe", Setting[bool]{}, 1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var warns []Warning
			got := Toggle(tc.opt, tc.env, "KITE_X", "X", &warns)
			if got != tc.want || len(warns) != tc.wantWarns {
				t.Errorf("Toggle = %+v with %d warnings, want %+v with %d",
					got, len(warns), tc.want, tc.wantWarns)
			}
		})
	}
}

func TestParseSwitch(t *testing.T) {
	for in, want := range map[string]bool{"1": true, "On": true, " yes ": true, "0": false, "NO": false} {
		got, ok := ParseSwitch(in)
		if !ok || got != want {
			t.Errorf("ParseSwitch(%q) = %v, %v; want %v, true", in, got, ok, want)
		}
	}
	if _, ok := ParseSwitch("maybe"); ok {
		t.Error("ParseSwitch(maybe) ok, want false")
	}
}

func TestResolvePresentation(t *testing.T) {
	const (
		auto    = backend.PresentAuto
		native  = backend.PresentNative
		managed = backend.PresentManaged
	)
	tests := []struct {
		name      string
		p         backend.Presentation
		renderer  bool
		preferred bool
		supported bool
		want      backend.Presentation
		warned    bool
	}{
		{"auto, traits native", auto, false, true, true, native, false},
		{"auto, traits managed", auto, false, false, true, managed, false},
		{"auto, preferred but unsupported", auto, false, true, false, managed, false},
		{"auto with renderer", auto, true, true, true, managed, false},
		{"native supported", native, false, false, true, native, false},
		{"native supported with renderer", native, true, false, true, native, false},
		{"native unsupported warns", native, false, false, false, managed, true},
		{"native unsupported with renderer", native, true, false, false, managed, false},
		{"managed", managed, false, true, true, managed, false},
		{"managed with renderer", managed, true, true, true, managed, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, warn := ResolvePresentation(
				"ContextMenu", tc.p, tc.renderer, tc.preferred, tc.supported,
			)
			if got != tc.want {
				t.Errorf("presentation = %v, want %v", got, tc.want)
			}
			if (warn != nil) != tc.warned {
				t.Errorf("warning = %v, want warned=%v", warn, tc.warned)
			}
		})
	}
}

func TestResolveContextMenuReadsCapsAndTraits(t *testing.T) {
	h := New(backend.Traits{
		ShortcutOS:                "darwin",
		PrefersNativeContextMenus: true,
	})
	got, _ := h.ResolveContextMenu(backend.PresentAuto, false, backend.CapContextMenu)
	if got != backend.PresentNative {
		t.Errorf("auto with cap = %v, want Native", got)
	}
	got, _ = h.ResolveContextMenu(backend.PresentAuto, false, 0)
	if got != backend.PresentManaged {
		t.Errorf("auto without cap = %v, want Managed", got)
	}
}

func TestResolveAppMenu(t *testing.T) {
	windows := backend.Traits{
		TitleBarChrome: backend.TitleBarChromeWindows,
	}
	gnome := backend.Traits{
		ShortcutOS:     "linux",
		TitleBarChrome: backend.TitleBarChromeGNOME,
	}
	kde := backend.Traits{
		ShortcutOS:     "linux",
		TitleBarChrome: backend.TitleBarChromeKDE,
	}
	mac := backend.Traits{
		AppMenuHostedByOS: true,
	}

	const native = backend.CapAppMenu
	for _, tc := range []struct {
		name   string
		traits backend.Traits
		form   AppMenuForm
		caps   backend.Caps
		want   AppMenuForm
	}{
		{"global", mac, AppMenuAuto, native, AppMenuNone},
		{"windows", windows, AppMenuAuto, 0, AppMenuBar},
		{"gnome", gnome, AppMenuAuto, 0, AppMenuButton},
		{"kde", kde, AppMenuAuto, 0, AppMenuBar},
		{"registrar", kde, AppMenuAuto, native, AppMenuNone},
		{"none", windows, AppMenuNone, 0, AppMenuNone},
		{"button", mac, AppMenuButton, native, AppMenuButton},
		{"bar", mac, AppMenuBar, native, AppMenuBar},
		{"titlebar", gnome, AppMenuTitleBar, 0, AppMenuTitleBar},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := New(tc.traits)
			if got := h.ResolveAppMenu(tc.form, tc.caps); got != tc.want || len(h.Warnings()) != 0 {
				t.Errorf("form=%v warnings=%v, want %v without warnings", got, h.Warnings(), tc.want)
			}
		})
	}
}

func TestResolveTitleBarControls(t *testing.T) {
	const (
		auto    = backend.PresentAuto
		native  = backend.PresentNative
		managed = backend.PresentManaged

		areaNative  = backend.TitleBarAreaNative
		areaOverlay = backend.TitleBarAreaOverlay
		areaNone    = backend.TitleBarAreaNone
	)
	tests := []struct {
		name     string
		area     backend.TitleBarArea
		p        backend.Presentation
		renderer bool
		caps     backend.Caps
		want     backend.Presentation
		warned   bool
	}{
		{"native area is native", areaNative, auto, false, 0, native, false},
		{"native area ignores managed request", areaNative, managed, true, 0, native, false},
		{"overlay auto with native controls", areaOverlay, auto, false,
			backend.CapOverlayControls, native, false},
		{"overlay auto without native controls", areaOverlay, auto, false, 0, managed, false},
		{"overlay auto with renderer", areaOverlay, auto, true,
			backend.CapOverlayControls, managed, false},
		{"overlay native with renderer and cap", areaOverlay, native, true,
			backend.CapOverlayControls, native, false},
		{"overlay native without cap warns", areaOverlay, native, false, 0, managed, true},
		{"overlay native without cap, renderer", areaOverlay, native, true, 0, managed, false},
		{"overlay managed", areaOverlay, managed, false,
			backend.CapOverlayControls, managed, false},
		{"none auto", areaNone, auto, false, backend.CapOverlayControls, managed, false},
		{"none native warns", areaNone, native, false,
			backend.CapOverlayControls, managed, true},
	}
	h := New(linuxTraits())
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, warn := h.ResolveTitleBarControls(tc.area, tc.p, tc.renderer, tc.caps)
			if got != tc.want {
				t.Errorf("controls = %v, want %v", got, tc.want)
			}
			if (warn != nil) != tc.warned {
				t.Errorf("warning = %v, want warned=%v", warn, tc.warned)
			}
		})
	}
}

func TestResolveSurfaceTitleBarControls(t *testing.T) {
	h := New(linuxTraits())
	res, warns, err := h.ResolveFor(
		SurfaceSpec{TitleBarArea: backend.TitleBarAreaOverlay},
		backend.CapOverlayControls,
	)
	if err != nil || len(warns) != 0 {
		t.Fatalf("Resolve: err=%v warns=%v", err, warns)
	}
	if res.Spec.TitleBarControls != backend.PresentNative {
		t.Errorf("controls = %v, want Native", res.Spec.TitleBarControls)
	}
	res, _, _ = h.ResolveFor(SurfaceSpec{
		TitleBarArea:     backend.TitleBarAreaOverlay,
		TitleBarControls: backend.PresentManaged,
	}, backend.CapOverlayControls)
	if res.Spec.TitleBarControls != backend.PresentManaged {
		t.Errorf("controls = %v, want Managed", res.Spec.TitleBarControls)
	}
}

func TestResolveSurfaceContextMenu(t *testing.T) {
	h := New(linuxTraits())
	res, warns, err := h.ResolveFor(SurfaceSpec{ContextMenu: backend.PresentNative}, 0)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if res.Spec.ContextMenu != backend.PresentManaged {
		t.Errorf("ContextMenu = %v, want Managed", res.Spec.ContextMenu)
	}
	if len(warns) != 1 || warns[0].Field != "ContextMenu" {
		t.Errorf("warnings = %v, want one ContextMenu warning", warns)
	}

	_, warns, err = h.ResolveFor(SurfaceSpec{
		ContextMenu:         backend.PresentNative,
		ContextMenuRenderer: true,
	}, 0)
	if err != nil || len(warns) != 0 {
		t.Errorf("with renderer: err=%v warns=%v, want none", err, warns)
	}

	if _, _, err = h.Resolve(SurfaceSpec{ContextMenu: 9}); err == nil {
		t.Error("unknown presentation must be an error")
	}
}
