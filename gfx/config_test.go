package gfx

import (
	"go/ast"
	"go/parser"
	"go/token"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
)

var sharedSurfaceFields = []string{
	"Width", "Height", "ClearColor", "Backdrop", "ColorSchemePreference",
	"Transparent", "MacOS", "Windows", "Linux",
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
	if !o.Resizable || o.Hidden || o.Transparent || o.Frameless {
		t.Errorf("zero window flags = %+v", o)
	}
	if o.Role != platform.WindowRoleNormal {
		t.Errorf("zero window role = %v", o.Role)
	}
	if o.AlwaysOnTop || o.SkipTaskbar || o.HideOnBlur {
		t.Errorf("zero window panel flags = %+v", o)
	}
	if o.Opacity != 0 {
		t.Errorf("Opacity = %v, want 0 (live state only)", o.Opacity)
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
		Transparent:           true,
		CanvasID:              "c",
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
	if o.MinWidth != 100 || o.MinHeight != 50 || o.CanvasID != "c" {
		t.Errorf("min size/canvas = %vx%v %q", o.MinWidth, o.MinHeight, o.CanvasID)
	}
	if o.Resizable || !o.Frameless || !o.Hidden || !o.Transparent {
		t.Errorf("flags = %+v", o)
	}
	if o.TitleBarStyle != platform.TitleBarNative || o.Backdrop != BackdropWindow {
		t.Errorf("chrome = %v %v", o.TitleBarStyle, o.Backdrop)
	}
	if o.ColorSchemePreference != PreferenceDark {
		t.Errorf("preference = %v", o.ColorSchemePreference)
	}
	if o.MacOS.BackdropMaterial != MacOSBackdropLiquidGlass {
		t.Errorf("macOS config = %+v", o.MacOS)
	}
	wantWin := platform.WindowsWindowConfig{
		BackdropMaterial: WindowsBackdropMica,
		CornerPreference: WindowsCornerRoundSmall,
	}
	if o.Windows != wantWin {
		t.Errorf("windows config = %+v", o.Windows)
	}
	wantLinux := platform.LinuxWindowConfig{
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
	if o.Role != platform.WindowRolePanel || !o.Frameless || o.Resizable {
		t.Errorf("zero panel role/frame = %+v", o)
	}
	if !o.Hidden || !o.AlwaysOnTop || !o.SkipTaskbar || !o.HideOnBlur {
		t.Errorf("zero panel flags = %+v", o)
	}
	if o.Width != 320 || o.Height != 400 || o.Transparent {
		t.Errorf("zero panel size = %vx%v", o.Width, o.Height)
	}
	if zero.autoHeight || zero.pinned {
		t.Errorf("zero panel autoHeight=%v pinned=%v", zero.autoHeight, zero.pinned)
	}

	full := resolvePanelConfig(PanelConfig{
		Width:          280,
		Height:         180,
		StartVisible:   true,
		StayOpenOnBlur: true,
		Pinned:         true,
		Transparent:    true,
		AutoHeight:     HeightRange{Min: 90, Max: 60},
		MacOS:          MacOSWindowConfig{BackdropMaterial: MacOSBackdropPopover},
	})
	o = full.spec.options()
	if o.Hidden || o.HideOnBlur || !o.Transparent {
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

// TestZeroClearColorMeansTheme verifies that an unset ClearColor leaves the
// engine on the theme-driven default and that a set one is explicit.
func TestZeroClearColorMeansTheme(t *testing.T) {
	app, err := NewApp(AppConfig{})
	if err != nil {
		t.Fatal(err)
	}
	themed := app.AddWindow(WindowConfig{})
	if engine.ExplicitClearColor(themed.Engine()) {
		t.Error("zero ClearColor must not be explicit")
	}
	explicit := app.AddWindow(WindowConfig{ClearColor: style.RGB(1, 2, 3)})
	if !engine.ExplicitClearColor(explicit.Engine()) {
		t.Error("set ClearColor must be explicit")
	}
	transparent := app.AddPanel(PanelConfig{Transparent: true})
	if engine.ExplicitClearColor(transparent.Engine()) {
		t.Error("Transparent without ClearColor must stay theme-driven")
	}
}

func TestAppConfigHostConfig(t *testing.T) {
	cfg := AppConfig{
		Renderer:    RendererConfig{Driver: GPUDriverVulkan, Rasterizer: RasterizerGo},
		Diagnostics: DiagnosticsConfig{GPUValidation: ToggleOn, Profiler: ToggleOff, Debug: ToggleOn},
		Linux:       LinuxAppConfig{DisplayBackend: LinuxBackendX11, WaylandDecoration: LinuxDecorSSD},
	}.hostConfig()
	if cfg.Renderer.Driver != GPUDriverVulkan || cfg.Renderer.Rasterizer != RasterizerGo ||
		cfg.Diagnostics.GPUValidation != ToggleOn || cfg.Diagnostics.Profiler != ToggleOff || cfg.Diagnostics.Debug != ToggleOn ||
		cfg.Linux.DisplayBackend != LinuxBackendX11 || cfg.Linux.WaylandDecoration != LinuxDecorSSD {
		t.Errorf("hostConfig = %+v", cfg)
	}
}

func TestNewAppResolvedConfigRecordsSources(t *testing.T) {
	app, err := NewApp(AppConfig{Renderer: RendererConfig{Rasterizer: RasterizerGo}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { applyRasterizer(RasterizerAuto) })
	r := app.ResolvedConfig()
	if r.Rasterizer.Value != RasterizerGo || r.Rasterizer.Source != host.SourceOption {
		t.Errorf("Rasterizer = %+v, want go from option", r.Rasterizer)
	}
}

func TestNewAppInvalidExplicitSettingFailsImmediately(t *testing.T) {
	app, err := NewApp(AppConfig{Renderer: RendererConfig{Driver: GPUDriver(99)}})
	if err == nil || !strings.Contains(err.Error(), "Renderer.Driver") {
		t.Fatalf("NewApp error = %v, want Renderer.Driver validation failure", err)
	}
	if app != nil {
		t.Error("NewApp must not return an app alongside an error")
	}
}

func TestWindowConfigTitleBarArea(t *testing.T) {
	tests := []struct {
		name          string
		area          TitleBarArea
		wantStyle     platform.TitleBarStyle
		wantFrameless bool
	}{
		{"zero is the OS titlebar", TitleBarAreaNative, platform.TitleBarNative, false},
		{"overlay extends content", TitleBarAreaOverlay, platform.TitleBarCustom, false},
		{"none removes the frame", TitleBarAreaNone, platform.TitleBarNative, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			o := WindowConfig{TitleBar: TitleBarConfig{Area: tc.area}}.spec().options()
			if o.TitleBarStyle != tc.wantStyle || o.Frameless != tc.wantFrameless {
				t.Errorf("style=%v frameless=%v, want %v %v",
					o.TitleBarStyle, o.Frameless, tc.wantStyle, tc.wantFrameless)
			}
			if got := platform.TitleBarAreaOf(o); got != tc.area {
				t.Errorf("area round trip = %v, want %v", got, tc.area)
			}
		})
	}
}

func TestPanelConfigStaysFrameless(t *testing.T) {
	o := resolvePanelConfig(PanelConfig{}).spec.options()
	if !o.Frameless || o.TitleBarStyle != platform.TitleBarNative {
		t.Errorf("panel frameless=%v style=%v, want frameless native", o.Frameless, o.TitleBarStyle)
	}
}

func TestEngineSetTitleBarStyleNoEngine(t *testing.T) {
	if engine.SetTitleBarStyle(nil, uint8(platform.TitleBarCustom)) {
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
		"ClearColor":            {},
		"Backdrop":              {"SetBackdrop", "Backdrop"},
		"ColorSchemePreference": {"SetColorSchemePreference", "ColorScheme"},
		"Transparent":           {},
		"AppMenu":               {"SetAppMenu", "AppMenu"},
		"AppMenuConfig":         {"SetAppMenuPresentation", "AppMenu"},
		"ContextMenu":           {"SetContextMenuPresentation", "ContextMenu"},
		"CloseAction":           {},
		"CanvasID":              {},
		"MacOS":                 {},
		"Windows":               {},
		"Linux":                 {},
	},
	"PanelConfig": {
		"Width":                 {"SetSize", "Size"},
		"Height":                {"SetSize", "Size"},
		"AutoHeight":            {},
		"ClearColor":            {},
		"Backdrop":              {"SetBackdrop", "Backdrop"},
		"ColorSchemePreference": {"SetColorSchemePreference", "ColorScheme"},
		"Transparent":           {},
		"StayOpenOnBlur":        {},
		"Pinned":                {"SetPinned", "Pinned"},
		"StartVisible":          {},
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
