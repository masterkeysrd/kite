package gfx

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/resolve"
	"github.com/masterkeysrd/kite/internal/gfx/text"
)

// AppConfig configures an [App] created by [New]. The zero value is valid:
// every field defaults to automatic behavior.
type AppConfig struct {
	// Menu supplies the application menu inherited by windows without an override.
	Menu menu.Menu
	// PopupSurface sets the default surface for popups and managed menus (creation).
	PopupSurface PopupSurface
	// QuitPolicy controls whether closing the last window requests a quit.
	QuitPolicy QuitPolicy
	// QuitDeadline bounds the window vote. Zero uses the backend default.
	QuitDeadline time.Duration
	// Accessory hides the application from the macOS Dock (appropriate for
	// tray-panel-only utilities).
	Accessory bool
	// Fonts optionally supplies a shared [FontRegistry] used across every
	// window, panel, and floating popup created by the app. When nil, a single
	// system registry is created lazily and shared by all surfaces.
	Fonts *FontRegistry
	// Clipboard is the clipboard provider shared by every window and panel.
	// Each surface wraps it in its own [Clipboard]. Nil installs the
	// operating system's clipboard (platform/clipboard).
	Clipboard ClipboardProvider
	// StrictClipboard applies the W3C permission model to every clipboard
	// call. A window must have system focus, reads and writes need transient
	// user activation, and clipboardchange needs sticky activation. The
	// zero value trusts the native app and grants every call (creation).
	StrictClipboard bool
	// ColorSchemePreference sets the default app-level color-scheme override
	// inherited by windows and panels that do not specify their own preference.
	ColorSchemePreference Preference
	// Renderer selects the glyph rasterizer. The zero value is Auto: the
	// KITE_GFX_RASTERIZER environment variable may decide, otherwise the
	// platform default applies. The rasterizer choice applies to the whole
	// process, not to this app: the last app created wins. The GPU driver
	// belongs to the backend.
	Renderer RendererConfig
	// Diagnostics holds debugging switches.
	Diagnostics DiagnosticsConfig
}

// WindowConfig configures a top-level window registered via [App.CreateWindow] or
// opened by [Run]. The zero value produces a visible, resizable 800×600 window
// titled "Kite".
//
// Every field is documented as either "(creation)" or "(live: setter)".
// Creation fields are applied when the window opens and cannot change later.
// Live fields have a matching setter on [WindowHandle]; setters go through the
// same validation and capability fallbacks as the config, and a value that is
// invalid is ignored and recorded as a warning (see [App.ResolvedConfig]).
// Whole-window opacity has no config field: it is live only, through
// [WindowHandle.SetOpacity].
//
// The fields Width, Height, Backdrop, ColorSchemePreference, MacOS, Windows
// and Linux are shared with [PanelConfig] and have the same type and meaning
// there.
type WindowConfig struct {
	// PopupSurface overrides the app default for popups and managed menus (creation).
	PopupSurface PopupSurface
	// Title is the window title (live: [WindowHandle.SetTitle]). Empty means
	// "Kite".
	Title string
	// Width and Height are the initial content size in logical points. Zero
	// means 800 and 600 (live: [WindowHandle.SetSize]).
	Width, Height float32
	// MinWidth and MinHeight bound the content size the user can resize to.
	// Zero means no limit (live: [WindowHandle.SetMinSize]).
	MinWidth, MinHeight float32
	// MaxWidth and MaxHeight bound the content size the user can resize to.
	// Zero means no limit (live: [WindowHandle.SetMaxSize]).
	MaxWidth, MaxHeight float32
	// FixedSize prevents the user from resizing the window (live:
	// [WindowHandle.SetResizable]).
	FixedSize bool
	// AlwaysOnTop floats the window above other windows (live:
	// [WindowHandle.SetAlwaysOnTop]).
	AlwaysOnTop bool
	// TitleBar says who owns the titlebar area and who draws the window
	// controls (live: [WindowHandle.SetTitleBar]).
	TitleBar TitleBarConfig
	// Hidden opens the window hidden; show it with [WindowHandle.Show]
	// (creation).
	Hidden bool
	// Backdrop makes the window see-through: [BackdropTransparent] shows the
	// desktop unfiltered wherever the content paints nothing, and the
	// materials (macOS vibrancy, Windows 11 Mica/Acrylic, KDE Wayland blur)
	// show it through a blur. The zero value, [BackdropOpaque], is an opaque
	// window painted with the root element's background (or the theme's canvas
	// color when the root has none). Where the backend cannot do it the window
	// falls back to opaque (live: [WindowHandle.SetBackdrop]).
	Backdrop Backdrop
	// ColorSchemePreference overrides the OS appearance for this window. The
	// zero value inherits [AppConfig.ColorSchemePreference] (live:
	// [WindowHandle.SetColorSchemePreference]).
	ColorSchemePreference Preference
	// Menu overrides the application menu. Empty inherits the app's menu
	// (live: [WindowHandle.SetMenu]).
	Menu menu.Menu
	// AppMenu selects the in-window slot form (live: [WindowHandle.SetAppMenuForm]).
	AppMenu AppMenuForm
	// AppMenuConfig selects the dropdown surface (creation).
	AppMenuConfig AppMenuConfig
	// ContextMenu selects who handles context menus: the OS or Kite (live:
	// [WindowHandle.SetContextMenuPresentation]).
	ContextMenu ContextMenuConfig
	// CloseAction is what the window does when the user asks to close it. The
	// zero value closes it unless a listener prevents the request (creation).
	CloseAction CloseAction
	// MacOS carries optional macOS-specific overrides. Every nested field is
	// applied when the window opens (creation).
	MacOS MacOSWindowConfig
	// Windows carries optional Windows-specific overrides. Every nested field
	// is applied when the window opens (creation).
	Windows WindowsWindowConfig
	// Linux carries optional Linux-specific overrides. Every nested field is
	// applied when the window opens (creation).
	Linux LinuxWindowConfig
}

// HeightRange specifies minimum and maximum heights (in logical pixels) for
// content-driven auto-height panels. Setting Max > 0 enables auto-height.
type HeightRange struct {
	Min float32
	Max float32
}

// PanelConfig configures a frameless, always-on-top panel created by
// [App.CreatePanel]. The default panel is 320×400 and hides on blur.
//
// Every field is documented as either "(creation)" or "(live: setter)", with
// the same meaning as on [WindowConfig]: live fields have a matching setter
// on [PanelHandle]. Whole-panel opacity has no config field: it is live only,
// through [PanelHandle.SetOpacity].
//
// The fields Width, Height, Backdrop, ColorSchemePreference, MacOS, Windows
// and Linux are shared with [WindowConfig] and have the same type and meaning
// there.
type PanelConfig struct {
	// Width and Height are the initial content size in logical points. Zero
	// means 320 and 400 (live: [PanelHandle.SetSize]).
	Width, Height float32
	// AutoHeight sizes the panel to its content within the range when either
	// bound is set (creation).
	AutoHeight HeightRange
	// Backdrop makes the panel see-through, with [BackdropTransparent] or a
	// native material, as on [WindowConfig] (live: [PanelHandle.SetBackdrop]).
	Backdrop Backdrop
	// ColorSchemePreference overrides the OS appearance for this panel. The
	// zero value inherits [AppConfig.ColorSchemePreference] (live:
	// [PanelHandle.SetColorSchemePreference]).
	ColorSchemePreference Preference
	// KeepOpenOnBlur keeps the panel open when it loses focus (creation).
	KeepOpenOnBlur bool
	// Pinned keeps the panel open across blur and Escape (live:
	// [PanelHandle.SetPinned]).
	Pinned bool
	// Hidden suppresses automatic show at readiness. Set it for tray panels (creation).
	Hidden bool
	// MacOS carries optional macOS-specific overrides. Every nested field is
	// applied when the panel opens (creation).
	MacOS MacOSWindowConfig
	// Windows carries optional Windows-specific overrides. Every nested field
	// is applied when the panel opens (creation).
	Windows WindowsWindowConfig
	// Linux carries optional Linux-specific overrides. Every nested field is
	// applied when the panel opens (creation).
	Linux LinuxWindowConfig
}

// TrayConfig configures a system tray item created by [App.CreateTray].
// Browsers have no OS tray, so the backend supplies an
// in-memory [tray.MemoryTray] that shows nothing outside the page.
type TrayConfig struct {
	Icon    tray.Icon
	Title   string
	Tooltip string
	Menu    menu.Menu
	// OnClick receives clicks on the app loop.
	OnClick func(tray.ClickEvent)
}

const (
	defaultWindowTitle  = "Kite"
	defaultWindowWidth  = 800
	defaultWindowHeight = 600
	defaultPanelWidth   = 320
	defaultPanelHeight  = 400
)

// surfaceSpec is the role-independent description of one native surface.
// Windows and panels convert to it so defaults, inheritance and the
// conversion to native options are written once.
type surfaceSpec struct {
	title                 string
	width, height         float32
	minWidth, minHeight   float32
	maxWidth, maxHeight   float32
	resizable             bool
	frameless             bool
	titleBar              backend.TitleBarStyle
	titleBarControls      Presentation
	role                  backend.WindowRole
	hidden                bool
	alwaysOnTop           bool
	skipTaskbar           bool
	hideOnBlur            bool
	backdrop              Backdrop
	colorSchemePreference Preference
	appMenu               *menu.Menu
	macos                 MacOSWindowConfig
	windows               WindowsWindowConfig
	linux                 LinuxWindowConfig
}

// options converts the spec to native window options.
func (s surfaceSpec) options() backend.WindowOptions {
	return backend.WindowOptions{
		Title:                 s.title,
		Width:                 s.width,
		Height:                s.height,
		MinWidth:              s.minWidth,
		MinHeight:             s.minHeight,
		Resizable:             s.resizable,
		Frameless:             s.frameless,
		Role:                  s.role,
		TitleBarStyle:         s.titleBar,
		AlwaysOnTop:           s.alwaysOnTop,
		SkipTaskbar:           s.skipTaskbar,
		HideOnBlur:            s.hideOnBlur,
		AppMenu:               s.appMenu,
		Backdrop:              s.backdrop,
		ColorSchemePreference: s.colorSchemePreference,
		MacOS:                 s.macos.toPlatform(),
		Windows:               s.windows.toPlatform(),
		Linux:                 s.linux.toPlatform(),
	}
}

// inheritPreference applies the app-level color-scheme preference to surfaces
// that did not set their own.
func (s *surfaceSpec) inheritPreference(app Preference) {
	if s.colorSchemePreference == PreferenceSystem {
		s.colorSchemePreference = app
	}
}

func (c WindowConfig) spec() surfaceSpec {
	s := surfaceSpec{
		title:                 defaultWindowTitle,
		width:                 defaultWindowWidth,
		height:                defaultWindowHeight,
		minWidth:              c.MinWidth,
		minHeight:             c.MinHeight,
		maxWidth:              c.MaxWidth,
		maxHeight:             c.MaxHeight,
		resizable:             !c.FixedSize,
		alwaysOnTop:           c.AlwaysOnTop,
		titleBarControls:      c.TitleBar.Controls,
		hidden:                c.Hidden,
		backdrop:              c.Backdrop,
		colorSchemePreference: c.ColorSchemePreference,
		macos:                 c.MacOS,
		windows:               c.Windows,
		linux:                 c.Linux,
	}
	s.titleBar, s.frameless = c.TitleBar.Area.WindowChrome()
	if c.Title != "" {
		s.title = c.Title
	}
	if c.Width > 0 {
		s.width = c.Width
	}
	if c.Height > 0 {
		s.height = c.Height
	}
	if !c.Menu.IsEmpty() {
		cloned := c.Menu.Clone()
		s.appMenu = &cloned
	}
	return s
}

func (c PanelConfig) spec() surfaceSpec {
	s := surfaceSpec{
		title:                 defaultWindowTitle,
		width:                 defaultPanelWidth,
		height:                defaultPanelHeight,
		frameless:             true,
		role:                  backend.WindowRolePanel,
		hidden:                c.Hidden,
		alwaysOnTop:           true,
		skipTaskbar:           true,
		hideOnBlur:            !c.KeepOpenOnBlur,
		backdrop:              c.Backdrop,
		colorSchemePreference: c.ColorSchemePreference,
		macos:                 c.MacOS,
		windows:               c.Windows,
		linux:                 c.Linux,
	}
	if c.Width > 0 {
		s.width = c.Width
	}
	if c.Height > 0 {
		s.height = c.Height
	}
	return s
}

// panelConfig is a [PanelConfig] after defaults are applied.
type panelConfig struct {
	spec       surfaceSpec
	autoHeight bool
	minHeight  float32
	maxHeight  float32
	pinned     bool
}

func resolvePanelConfig(cfg PanelConfig) panelConfig {
	out := panelConfig{spec: cfg.spec(), pinned: cfg.Pinned}
	if cfg.AutoHeight.Min > 0 || cfg.AutoHeight.Max > 0 {
		out.autoHeight = true
		out.minHeight = max(0, cfg.AutoHeight.Min)
		out.maxHeight = cfg.AutoHeight.Max
		if out.maxHeight > 0 && out.maxHeight < out.minHeight {
			out.maxHeight = out.minHeight
		}
	}
	return out
}

// AppMenuForm chooses what the app-placed application menu slot draws.
type AppMenuForm = resolve.AppMenuForm

const (
	// AppMenuAuto follows desktop conventions and leaves native menus to the OS.
	AppMenuAuto = resolve.AppMenuAuto
	// AppMenuNone hides the slot without disabling shortcuts or native menus.
	AppMenuNone = resolve.AppMenuNone
	// AppMenuBar shows a horizontal menu bar.
	AppMenuBar = resolve.AppMenuBar
	// AppMenuButton shows a single menu button.
	AppMenuButton = resolve.AppMenuButton
	// AppMenuTitleBar shows a compact button only in a managed title bar slot.
	AppMenuTitleBar = resolve.AppMenuTitleBar
)

// AppMenuConfig configures dropdowns of the application menu.
type AppMenuConfig struct {
	// PopupSurface overrides the window default for menu dropdowns.
	PopupSurface PopupSurface
}

// Rasterizer selects the glyph rasterizer. The zero value [RasterizerAuto]
// prefers the OS-native rasterizer, and lets KITE_GFX_RASTERIZER override that
// choice. The rasterizer is process-wide: the last app created wins.
type Rasterizer uint8

// Supported [Rasterizer] values.
const (
	// RasterizerAuto uses the OS-native rasterizer (CoreText, DirectWrite or
	// FreeType) and falls back to pure Go when it is unavailable, unless
	// KITE_GFX_RASTERIZER selects one explicitly.
	RasterizerAuto Rasterizer = iota
	// RasterizerNative forces the OS-native glyph rasterizer.
	RasterizerNative
	// RasterizerGo forces the pure-Go glyph rasterizer, which renders
	// identically on every OS.
	RasterizerGo
)

// String returns the lowercase rasterizer name accepted by
// KITE_GFX_RASTERIZER.
func (r Rasterizer) String() string {
	switch r {
	case RasterizerAuto:
		return "auto"
	case RasterizerNative:
		return "native"
	case RasterizerGo:
		return "go"
	default:
		return "invalid"
	}
}

// Toggle is a tri-state switch. The zero value [ToggleAuto] lets the
// environment decide; [ToggleOn] and [ToggleOff] are explicit and cannot be
// overridden by an environment variable.
type Toggle = backend.Toggle

// Supported [Toggle] values.
const (
	// ToggleAuto defers to the matching environment variable and is off
	// when that variable is unset.
	ToggleAuto = backend.ToggleAuto
	// ToggleOn enables the feature regardless of the environment.
	ToggleOn = backend.ToggleOn
	// ToggleOff disables the feature regardless of the environment.
	ToggleOff = backend.ToggleOff
)

// RendererConfig selects the glyph rasterizer for an app. The GPU driver is a
// setting of the backend.
type RendererConfig struct {
	// Rasterizer selects the glyph rasterizer. It applies to the whole
	// process, not to this app: the rasterizer is a single global shared by
	// every app, so when several apps are created in one process the last
	// one created wins. Auto lets KITE_GFX_RASTERIZER or the platform default
	// decide.
	Rasterizer Rasterizer
}

// DiagnosticsConfig holds debugging switches for an app.
type DiagnosticsConfig struct {
	// Profiler is reserved for a future profiler and currently has no effect.
	Profiler Toggle
	// Debug prints the resolved app configuration and warnings to stderr at
	// startup. Auto defers to KITE_GFX_DEBUG.
	Debug Toggle
}

// Source records where a resolved setting came from: the explicit config
// field, a KITE_* environment variable, or auto-detection.
type Source = resolve.Source

// Setting is a resolved value and the [Source] that decided it.
type Setting[T comparable] = resolve.Setting[T]

// Warning reports a setting the app ignored or downgraded, such as an invalid
// environment value or a feature the backend cannot provide. Its String
// method formats it as "Field: Message".
type Warning = resolve.Warning

// Supported [Source] values.
const (
	// SourceAuto means neither the config nor the environment set a value.
	SourceAuto = resolve.SourceAuto
	// SourceEnv means a KITE_* environment variable supplied the value.
	SourceEnv = resolve.SourceEnv
	// SourceOption means the explicit config field supplied the value.
	SourceOption = resolve.SourceOption
)

// ResolvedConfig is the app-level configuration after merging the explicit
// [AppConfig] fields, the KITE_* environment variables and auto-detection.
// Every setting records its source: option, env or auto.
type ResolvedConfig struct {
	Rasterizer Setting[Rasterizer]
	Profiler   Setting[bool]
	Debug      Setting[bool]
	Warnings   []Warning
}

const (
	envRasterizer = "KITE_GFX_RASTERIZER"
	envDebug      = "KITE_GFX_DEBUG"
)

// appEnvironment is the part of the process environment the app reads.
type appEnvironment struct {
	rasterizer string
	debug      string
}

func captureAppEnvironment() appEnvironment {
	return appEnvironment{
		rasterizer: os.Getenv(envRasterizer),
		debug:      os.Getenv(envDebug),
	}
}

func parseRasterizer(s string) (Rasterizer, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "auto":
		return RasterizerAuto, true
	case "native":
		return RasterizerNative, true
	case "go":
		return RasterizerGo, true
	}
	return 0, false
}

func (c AppConfig) validate() error {
	var errs []error
	if c.Renderer.Rasterizer > RasterizerGo {
		errs = append(errs, fmt.Errorf("gfx: unknown Renderer.Rasterizer %d", c.Renderer.Rasterizer))
	}
	for name, t := range map[string]Toggle{
		"Diagnostics.Profiler": c.Diagnostics.Profiler,
		"Diagnostics.Debug":    c.Diagnostics.Debug,
	} {
		if t > ToggleOff {
			errs = append(errs, fmt.Errorf("gfx: unknown %s %d", name, t))
		}
	}
	return errors.Join(errs...)
}

// resolveAppConfig merges cfg with env: an explicit field beats the
// environment, an invalid environment value is a warning and falls back to
// auto, and an invalid explicit value is an error.
func resolveAppConfig(cfg AppConfig, env appEnvironment) (ResolvedConfig, error) {
	if err := cfg.validate(); err != nil {
		return ResolvedConfig{}, err
	}
	var r ResolvedConfig
	switch {
	case cfg.Renderer.Rasterizer != RasterizerAuto:
		r.Rasterizer = Setting[Rasterizer]{Value: cfg.Renderer.Rasterizer, Source: SourceOption}
	case strings.TrimSpace(env.rasterizer) != "":
		rz, ok := parseRasterizer(env.rasterizer)
		switch {
		case !ok:
			r.Warnings = append(r.Warnings, Warning{
				Field: "Renderer.Rasterizer",
				Message: fmt.Sprintf(
					"invalid %s %q (want native or go); using auto", envRasterizer, env.rasterizer,
				),
			})
		case rz != RasterizerAuto:
			r.Rasterizer = Setting[Rasterizer]{Value: rz, Source: SourceEnv}
		}
	}
	r.Debug = resolve.Toggle(
		cfg.Diagnostics.Debug, env.debug, envDebug, "Diagnostics.Debug", &r.Warnings,
	)
	r.Profiler = resolve.Toggle(
		cfg.Diagnostics.Profiler, "", "", "Diagnostics.Profiler", &r.Warnings,
	)
	return r, nil
}

// String formats the resolved settings and warnings for diagnostics, one
// setting per line with its source.
func (r ResolvedConfig) String() string {
	var b strings.Builder
	line := func(name string, value any, s Source) {
		fmt.Fprintf(&b, "  %-24s %v (%s)\n", name, value, s)
	}
	b.WriteString("gfx: resolved config\n")
	line("Renderer.Rasterizer", r.Rasterizer.Value, r.Rasterizer.Source)
	line("Diagnostics.Profiler", r.Profiler.Value, r.Profiler.Source)
	line("Diagnostics.Debug", r.Debug.Value, r.Debug.Source)
	for _, w := range r.Warnings {
		fmt.Fprintf(&b, "  warning: %s\n", w)
	}
	return b.String()
}

// applyRasterizer installs r as the glyph rasterizer. [text.SetRasterizer]
// is process-wide, so the rasterizer of the last app created wins.
func applyRasterizer(r Rasterizer) {
	switch r {
	case RasterizerNative:
		text.SetRasterizer(text.RasterizerNative)
	case RasterizerGo:
		text.SetRasterizer(text.RasterizerGo)
	default:
		text.SetRasterizer(text.RasterizerAuto)
	}
}
