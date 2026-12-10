package gfx

import (
	"reflect"
	"testing"

	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

var sharedSurfaceFields = []string{
	"Width", "Height", "ClearColor", "Backdrop", "ColorSchemePreference",
	"Transparent", "MacOS", "Windows", "Linux",
}

// TestSharedSurfaceFieldsMatch enforces that the appearance fields shared by
// WindowConfig and PanelConfig keep the same name and type. Replace it with an
// embedded SurfaceConfig once the module is on Go 1.27.
func TestSharedSurfaceFieldsMatch(t *testing.T) {
	wt := reflect.TypeOf(WindowConfig{})
	pt := reflect.TypeOf(PanelConfig{})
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
		reflect.TypeOf(WindowConfig{}),
		reflect.TypeOf(PanelConfig{}),
	}
	for _, typ := range types {
		for i := range typ.NumField() {
			f := typ.Field(i)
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
		Frameless:             true,
		Hidden:                true,
		Transparent:           true,
		CanvasID:              "c",
		TitleBarStyle:         TitleBarCustom,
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
	if o.TitleBarStyle != TitleBarCustom || o.Backdrop != BackdropWindow {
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
