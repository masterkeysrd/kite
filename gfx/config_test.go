package gfx

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
)

func TestHandlesHideLoop(t *testing.T) {
	for _, handle := range []reflect.Type{
		reflect.TypeFor[*WindowHandle](),
		reflect.TypeFor[*PanelHandle](),
		reflect.TypeFor[*PopupHandle](),
	} {
		if _, ok := handle.MethodByName("Loop"); ok {
			t.Errorf("%v exposes Loop", handle)
		}
	}
}

var sharedSurfaceFields = []string{
	"Width", "Height", "Backdrop", "ColorSchemePreference",
	"MacOS", "Windows", "Linux",
}

// TestSharedSurfaceFieldsMatch enforces that the appearance fields shared by
// WindowConfig and PanelConfig keep the same name and type. Replace it with an
// embedded SurfaceConfig once the module is on Go 1.27.
func TestSharedSurfaceFieldsMatch(t *testing.T) {
	wt := reflect.TypeFor[WindowConfig]()
	pt := reflect.TypeFor[PanelConfig]()
	for _, name := range sharedSurfaceFields {
		wf, wok := wt.FieldByName(name)
		pf, pok := pt.FieldByName(name)
		if !wok || !pok {
			t.Errorf("field %s: in WindowConfig = %v, in PanelConfig = %v",
				name, wok, pok)
			continue
		}
		if wf.Type != pf.Type {
			t.Errorf("field %s: WindowConfig type %v != PanelConfig type %v",
				name, wf.Type, pf.Type)
		}
	}
}

// TestConfigStructsHaveNoPointerFields keeps the zero value meaningful: no
// optional pointers and no live-state Opacity in surface configs.
func TestConfigStructsHaveNoPointerFields(t *testing.T) {
	types := []reflect.Type{
		reflect.TypeFor[WindowConfig](),
		reflect.TypeFor[PanelConfig](),
	}
	for _, typ := range types {
		for f := range typ.Fields() {
			if f.Type.Kind() == reflect.Pointer {
				t.Errorf("%s.%s is a pointer; use a zero-value default",
					typ.Name(), f.Name)
			}
		}
		if _, ok := typ.FieldByName("Opacity"); ok {
			t.Errorf("%s must not carry Opacity: it is live state", typ.Name())
		}
	}
}

func TestWindowConfigSpecDefaults(t *testing.T) {
	o := WindowConfig{}.spec().options()
	if o.Title != "Kite" || o.Width != 800 || o.Height != 600 {
		t.Errorf("zero window title/size = %q %vx%v", o.Title, o.Width, o.Height)
	}
	if !o.Resizable || o.Frameless {
		t.Errorf("zero window flags = %+v", o)
	}
	if o.Backdrop != BackdropOpaque {
		t.Errorf("zero window backdrop = %v, want opaque", o.Backdrop)
	}
	if o.Role != backend.WindowRoleNormal {
		t.Errorf("zero window role = %v", o.Role)
	}
	if o.AlwaysOnTop || o.SkipTaskbar || o.HideOnBlur {
		t.Errorf("zero window panel flags = %+v", o)
	}
	if o.Transparency != 0 {
		t.Errorf("Transparency = %v, want 0 (live state only)", o.Transparency)
	}
}

func TestWindowConfigSpecExplicit(t *testing.T) {
	cfg := WindowConfig{
		Title:                 "T",
		Width:                 300,
		Height:                200,
		MinWidth:              100,
		MinHeight:             50,
		FixedSize:             true,
		TitleBar:              TitleBarConfig{Area: TitleBarAreaNone},
		Hidden:                true,
		Backdrop:              BackdropWindow,
		ColorSchemePreference: PreferenceDark,
		MacOS: MacOSWindowConfig{
			BackdropMaterial: MacOSBackdropLiquidGlass,
		},
		Windows: WindowsWindowConfig{
			BackdropMaterial: WindowsBackdropMica,
			CornerPreference: WindowsCornerRoundSmall,
		},
		Linux: LinuxWindowConfig{
			DisplayBackend:    LinuxBackendWayland,
			WaylandDecoration: LinuxDecorLibdecor,
			BackdropMode:      LinuxBackdropBlur,
		},
	}
	o := cfg.spec().options()

	if o.Title != "T" || o.Width != 300 || o.Height != 200 {
		t.Errorf("title/size = %q %vx%v", o.Title, o.Width, o.Height)
	}
	if o.MinWidth != 100 || o.MinHeight != 50 {
		t.Errorf("min size = %vx%v", o.MinWidth, o.MinHeight)
	}
	if o.Resizable || !o.Frameless {
		t.Errorf("flags = %+v", o)
	}
	if o.TitleBarStyle != backend.TitleBarNative || o.Backdrop != BackdropWindow {
		t.Errorf("chrome = %v %v", o.TitleBarStyle, o.Backdrop)
	}
	if o.ColorSchemePreference != PreferenceDark {
		t.Errorf("preference = %v", o.ColorSchemePreference)
	}
	if o.MacOS.BackdropMaterial != MacOSBackdropLiquidGlass {
		t.Errorf("macOS config = %+v", o.MacOS)
	}
	wantWin := backend.WindowsWindowConfig{
		BackdropMaterial: WindowsBackdropMica,
		CornerPreference: WindowsCornerRoundSmall,
	}
	if o.Windows != wantWin {
		t.Errorf("windows config = %+v", o.Windows)
	}
	wantLinux := backend.LinuxWindowConfig{
		DisplayBackend:    LinuxBackendWayland,
		WaylandDecoration: LinuxDecorLibdecor,
		BackdropMode:      LinuxBackdropBlur,
	}
	if o.Linux != wantLinux {
		t.Errorf("linux config = %+v", o.Linux)
	}
}

func TestPanelConfigSpec(t *testing.T) {
	zero := resolvePanelConfig(PanelConfig{})
	o := zero.spec.options()
	if o.Role != backend.WindowRolePanel || !o.Frameless || o.Resizable {
		t.Errorf("zero panel role/frame = %+v", o)
	}
	if !o.AlwaysOnTop || !o.SkipTaskbar || !o.HideOnBlur {
		t.Errorf("zero panel flags = %+v", o)
	}
	if o.Width != 320 || o.Height != 400 || o.Backdrop != BackdropOpaque {
		t.Errorf("zero panel size = %vx%v", o.Width, o.Height)
	}
	if zero.autoHeight || zero.pinned {
		t.Errorf("zero panel autoHeight=%v pinned=%v", zero.autoHeight, zero.pinned)
	}

	full := resolvePanelConfig(PanelConfig{
		Width:          280,
		Height:         180,
		Hidden:         true,
		KeepOpenOnBlur: true,
		Pinned:         true,
		Backdrop:       BackdropTransparent,
		AutoHeight:     HeightRange{Min: 90, Max: 60},
		MacOS:          MacOSWindowConfig{BackdropMaterial: MacOSBackdropPopover},
	})
	o = full.spec.options()
	if o.HideOnBlur || o.Backdrop != BackdropTransparent {
		t.Errorf("full panel flags = %+v", o)
	}
	if o.Width != 280 || o.Height != 180 {
		t.Errorf("full panel size = %vx%v", o.Width, o.Height)
	}
	if o.MacOS.BackdropMaterial != MacOSBackdropPopover {
		t.Errorf("full panel macOS = %+v", o.MacOS)
	}
	if !full.autoHeight || full.minHeight != 90 || full.maxHeight != 90 {
		t.Errorf("full panel auto-height = %+v", full)
	}
	if !full.pinned {
		t.Error("full panel must be pinned")
	}
}

func TestInheritPreference(t *testing.T) {
	s := WindowConfig{}.spec()
	s.inheritPreference(PreferenceDark)
	if s.colorSchemePreference != PreferenceDark {
		t.Errorf("no preference inherited %v, want dark", s.colorSchemePreference)
	}
	s = WindowConfig{ColorSchemePreference: PreferenceLight}.spec()
	s.inheritPreference(PreferenceDark)
	if s.colorSchemePreference != PreferenceLight {
		t.Errorf("explicit preference was overridden: %v", s.colorSchemePreference)
	}
}

func TestBackdropReachesNativeOptions(t *testing.T) {
	for _, b := range []Backdrop{
		BackdropOpaque, BackdropTransparent, BackdropPanel, BackdropWindow, BackdropSidebar,
	} {
		if got := (WindowConfig{Backdrop: b}).spec().options().Backdrop; got != b {
			t.Errorf("window backdrop %v reached the options as %v", b, got)
		}
		if got := resolvePanelConfig(PanelConfig{Backdrop: b}).spec.options().Backdrop; got != b {
			t.Errorf("panel backdrop %v reached the options as %v", b, got)
		}
	}
}

func TestResolveAppConfigPrecedence(t *testing.T) {
	tests := []struct {
		name   string
		env    appEnvironment
		cfg    AppConfig
		get    func(ResolvedConfig) (any, Source)
		want   any
		source Source
	}{
		{
			"rasterizer option beats env",
			appEnvironment{rasterizer: "go"},
			AppConfig{Renderer: RendererConfig{Rasterizer: RasterizerNative}},
			func(r ResolvedConfig) (any, Source) { return r.Rasterizer.Value, r.Rasterizer.Source },
			RasterizerNative, SourceOption,
		},
		{
			"rasterizer env beats auto",
			appEnvironment{rasterizer: " GO "},
			AppConfig{},
			func(r ResolvedConfig) (any, Source) { return r.Rasterizer.Value, r.Rasterizer.Source },
			RasterizerGo, SourceEnv,
		},
		{
			"rasterizer auto",
			appEnvironment{},
			AppConfig{},
			func(r ResolvedConfig) (any, Source) { return r.Rasterizer.Value, r.Rasterizer.Source },
			RasterizerAuto, SourceAuto,
		},
		{
			"debug option beats env",
			appEnvironment{debug: "0"},
			AppConfig{Diagnostics: DiagnosticsConfig{Debug: ToggleOn}},
			func(r ResolvedConfig) (any, Source) { return r.Debug.Value, r.Debug.Source },
			true, SourceOption,
		},
		{
			"debug env beats auto",
			appEnvironment{debug: "1"},
			AppConfig{},
			func(r ResolvedConfig) (any, Source) { return r.Debug.Value, r.Debug.Source },
			true, SourceEnv,
		},
		{
			"profiler option",
			appEnvironment{},
			AppConfig{Diagnostics: DiagnosticsConfig{Profiler: ToggleOn}},
			func(r ResolvedConfig) (any, Source) { return r.Profiler.Value, r.Profiler.Source },
			true, SourceOption,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, err := resolveAppConfig(tc.cfg, tc.env)
			if err != nil {
				t.Fatalf("resolveAppConfig: %v", err)
			}
			got, src := tc.get(r)
			if got != tc.want || src != tc.source {
				t.Errorf("got (%v, %s), want (%v, %s)", got, src, tc.want, tc.source)
			}
			if len(r.Warnings) != 0 {
				t.Errorf("unexpected warnings: %v", r.Warnings)
			}
		})
	}
}

func TestResolveAppConfigInvalidEnvWarns(t *testing.T) {
	tests := []struct {
		name  string
		env   appEnvironment
		field string
	}{
		{"rasterizer", appEnvironment{rasterizer: "cairo"}, "Renderer.Rasterizer"},
		{"debug", appEnvironment{debug: "loud"}, "Diagnostics.Debug"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r, err := resolveAppConfig(AppConfig{}, tc.env)
			if err != nil {
				t.Fatalf("resolveAppConfig: %v", err)
			}
			if len(r.Warnings) != 1 || r.Warnings[0].Field != tc.field {
				t.Fatalf("warnings = %v, want one for %s", r.Warnings, tc.field)
			}
			if r.Rasterizer != (Setting[Rasterizer]{}) || r.Debug != (Setting[bool]{}) {
				t.Errorf("value did not fall back to auto: %+v", r)
			}
		})
	}
}

func TestResolvedConfigString(t *testing.T) {
	r, err := resolveAppConfig(AppConfig{}, appEnvironment{rasterizer: "go", debug: "x"})
	if err != nil {
		t.Fatal(err)
	}
	got := r.String()
	for _, want := range []string{"Renderer.Rasterizer", "go (env)", "warning: Diagnostics.Debug"} {
		if !strings.Contains(got, want) {
			t.Errorf("report missing %q:\n%s", want, got)
		}
	}
}

func TestCaptureAppEnvironment(t *testing.T) {
	t.Setenv("KITE_GFX_RASTERIZER", "go")
	t.Setenv("KITE_GFX_DEBUG", "1")
	if got := captureAppEnvironment(); got != (appEnvironment{rasterizer: "go", debug: "1"}) {
		t.Errorf("captureAppEnvironment = %+v", got)
	}
}

func TestNewResolvedConfigRecordsSources(t *testing.T) {
	app, err := New(
		headless.New(headless.Config{}),
		AppConfig{Renderer: RendererConfig{Rasterizer: RasterizerGo}},
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { applyRasterizer(RasterizerAuto) })
	r := app.ResolvedConfig()
	if r.Rasterizer.Value != RasterizerGo || r.Rasterizer.Source != SourceOption {
		t.Errorf("Rasterizer = %+v, want go from option", r.Rasterizer)
	}
}

func TestNewInvalidExplicitSettingFailsImmediately(t *testing.T) {
	app, err := New(
		headless.New(headless.Config{}),
		AppConfig{Renderer: RendererConfig{Rasterizer: Rasterizer(99)}},
	)
	if err == nil || !strings.Contains(err.Error(), "Renderer.Rasterizer") {
		t.Fatalf("New error = %v, want Renderer.Rasterizer validation failure", err)
	}
	if app != nil {
		t.Error("New must not return an app alongside an error")
	}
}

func TestWindowConfigTitleBarArea(t *testing.T) {
	tests := []struct {
		name          string
		area          TitleBarArea
		wantStyle     backend.TitleBarStyle
		wantFrameless bool
	}{
		{"zero is the OS titlebar", TitleBarAreaNative, backend.TitleBarNative, false},
		{"overlay extends content", TitleBarAreaOverlay, backend.TitleBarCustom, false},
		{"none removes the frame", TitleBarAreaNone, backend.TitleBarNative, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o := WindowConfig{TitleBar: TitleBarConfig{Area: tc.area}}.spec().options()
			if o.TitleBarStyle != tc.wantStyle || o.Frameless != tc.wantFrameless {
				t.Errorf("style=%v frameless=%v, want %v %v",
					o.TitleBarStyle, o.Frameless, tc.wantStyle, tc.wantFrameless)
			}
			if got := backend.TitleBarAreaOf(o); got != tc.area {
				t.Errorf("area round trip = %v, want %v", got, tc.area)
			}
		})
	}
}

func TestPanelConfigStaysFrameless(t *testing.T) {
	o := resolvePanelConfig(PanelConfig{}).spec.options()
	if !o.Frameless || o.TitleBarStyle != backend.TitleBarNative {
		t.Errorf("panel frameless=%v style=%v, want frameless native", o.Frameless, o.TitleBarStyle)
	}
}

func TestEngineSetTitleBarStyleNoEngine(t *testing.T) {
	if runtime.SetTitleBarStyle(nil, uint8(backend.TitleBarCustom), nil) {
		t.Error("engine.SetTitleBarStyle(nil, ...) = true, want false")
	}
}

// liveField names how a live config field is exposed on the handle: the
// setter that changes it and the [WindowState] field that reports the value in
// effect.
type liveField struct {
	setter string
	state  string
}

// configLifetimes classifies every WindowConfig and PanelConfig field. A zero
// liveField means the field is applied at creation only; otherwise the field is
// live and names its setter on the handle type and the WindowState field that
// reports it. Adding a config field fails TestConfigFieldLifetimes until it is
// listed here.
var configLifetimes = map[string]map[string]liveField{
	"WindowConfig": {
		"Title":                 {"SetTitle", "Title"},
		"Width":                 {"SetSize", "Size"},
		"Height":                {"SetSize", "Size"},
		"MinWidth":              {"SetMinSize", "MinSize"},
		"MinHeight":             {"SetMinSize", "MinSize"},
		"MaxWidth":              {"SetMaxSize", "MaxSize"},
		"MaxHeight":             {"SetMaxSize", "MaxSize"},
		"FixedSize":             {"SetResizable", "Resizable"},
		"AlwaysOnTop":           {"SetAlwaysOnTop", "AlwaysOnTop"},
		"TitleBar":              {"SetTitleBar", "TitleBar"},
		"Hidden":                {},
		"Backdrop":              {"SetBackdrop", "Backdrop"},
		"ColorSchemePreference": {"SetColorSchemePreference", "ColorScheme"},
		"AppMenu":               {"SetAppMenuForm", "AppMenuForm"},
		"Menu":                  {"SetMenu", "AppMenu"},
		"AppMenuConfig":         {},
		"ContextMenu":           {"SetContextMenuPresentation", "ContextMenu"},
		"CloseAction":           {},
		"PopupSurface":          {},
		"MacOS":                 {},
		"Windows":               {},
		"Linux":                 {},
	},
	"PanelConfig": {
		"Width":                 {"SetSize", "Size"},
		"Height":                {"SetSize", "Size"},
		"AutoHeight":            {},
		"Backdrop":              {"SetBackdrop", "Backdrop"},
		"ColorSchemePreference": {"SetColorSchemePreference", "ColorScheme"},
		"KeepOpenOnBlur":        {},
		"Pinned":                {"SetPinned", "Pinned"},
		"Hidden":                {},
		"MacOS":                 {},
		"Windows":               {},
		"Linux":                 {},
	},
}

var (
	creationDoc = regexp.MustCompile(`\(creation\)`)
	liveDoc     = regexp.MustCompile(`\(live: \[(\w+)\.(\w+)\]\)`)
)

func TestConfigFieldLifetimes(t *testing.T) {
	if got := (WindowState{}).Display; got != DisplayStateUnknown {
		t.Errorf("unreported display state = %v, want unknown", got)
	}
	tests := []struct {
		name   string
		cfg    reflect.Type
		handle reflect.Type
	}{
		{"WindowConfig", reflect.TypeFor[WindowConfig](), reflect.TypeFor[*WindowHandle]()},
		{"PanelConfig", reflect.TypeFor[PanelConfig](), reflect.TypeFor[*PanelHandle]()},
	}
	docs := configFieldDocs(t)
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			table := configLifetimes[tc.name]
			seen := make(map[string]bool)
			for f := range tc.cfg.Fields() {
				seen[f.Name] = true
				live, ok := table[f.Name]
				if !ok {
					t.Errorf("field %s is unclassified: add it to configLifetimes as "+
						"creation-only or live with its setter and state field", f.Name)
					continue
				}
				setter := live.setter
				if setter != "" {
					if _, ok := tc.handle.MethodByName(setter); !ok {
						t.Errorf("live field %s: %s has no method %s",
							f.Name, tc.handle, setter)
					}
					if _, ok := reflect.TypeFor[WindowState]().FieldByName(live.state); !ok {
						t.Errorf("live field %s: WindowState has no field %q",
							f.Name, live.state)
					}
				}
				checkLifetimeDoc(t, tc.name, f.Name, setter, docs[tc.name][f.Name])
			}
			for name := range table {
				if !seen[name] {
					t.Errorf("configLifetimes lists %s.%s, which does not exist",
						tc.name, name)
				}
			}
		})
	}
}

func checkLifetimeDoc(t *testing.T, cfg, field, setter, doc string) {
	t.Helper()
	handle := strings.TrimSuffix(cfg, "Config") + "Handle"
	if setter == "" {
		if !creationDoc.MatchString(doc) || liveDoc.MatchString(doc) {
			t.Errorf("%s.%s is creation-only: its doc comment must say %q and not "+
				"name a setter, got %q", cfg, field, "(creation)", doc)
		}
		return
	}
	want := "[" + handle + "." + setter + "]"
	m := liveDoc.FindStringSubmatch(doc)
	if m == nil || m[1]+"."+m[2] != handle+"."+setter {
		t.Errorf("%s.%s is live: its doc comment must say (live: %s), got %q",
			cfg, field, want, doc)
	}
}

func configFieldDocs(t *testing.T) map[string]map[string]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "config.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse config.go: %v", err)
	}
	out := make(map[string]map[string]string)
	for _, decl := range file.Decls {
		gd, ok := decl.(*ast.GenDecl)
		if !ok {
			continue
		}
		for _, spec := range gd.Specs {
			ts, ok := spec.(*ast.TypeSpec)
			if !ok {
				continue
			}
			st, ok := ts.Type.(*ast.StructType)
			if !ok || configLifetimes[ts.Name.Name] == nil {
				continue
			}
			fields := make(map[string]string)
			for _, f := range st.Fields.List {
				doc := strings.Join(strings.Fields(f.Doc.Text()), " ")
				for _, n := range f.Names {
					fields[n.Name] = doc
				}
			}
			out[ts.Name.Name] = fields
		}
	}
	return out
}
