package gfx

import (
	"os"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
	"github.com/masterkeysrd/kite/internal/gfx/text"
)

// AppConfig configures an [App] created by [NewApp]. The zero value is valid:
// every field defaults to automatic behavior.
type AppConfig struct {
	// Accessory hides the application from the macOS Dock (appropriate for
	// tray-panel-only utilities).
	Accessory bool
	// Fonts optionally supplies a shared [FontRegistry] used across every
	// window, panel, and floating popup created by the app. When nil, a single
	// system registry is created lazily and shared by all surfaces.
	Fonts *FontRegistry
	// Clipboard is the clipboard provider shared by every window and panel.
	// Nil installs the operating system's clipboard (platform/clipboard).
	Clipboard Clipboard
	// ColorSchemePreference sets the default app-level color-scheme override
	// inherited by windows and panels that do not specify their own preference.
	ColorSchemePreference Preference
	// Renderer selects the GPU driver and glyph rasterizer. Zero values are
	// Auto: the KITE_GFX_DRIVER and KITE_GFX_RASTERIZER environment
	// variables may decide, otherwise the platform default applies. The
	// rasterizer choice applies to the whole process, not to this app: the
	// last app created wins.
	Renderer RendererConfig
	// Diagnostics holds debugging switches.
	Diagnostics DiagnosticsConfig
	// Linux holds app-level Linux settings.
	Linux LinuxAppConfig
}

// WindowConfig configures a top-level window registered via [App.AddWindow] or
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
// The fields Width, Height, ClearColor, Backdrop, ColorSchemePreference,
// Transparent, MacOS, Windows and Linux are shared with [PanelConfig] and have
// the same type and meaning there.
type WindowConfig struct {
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
	// ClearColor is the color the surface is cleared to before painting. The
	// zero value means "use the theme"; set Transparent for a per-pixel
	// transparent window (creation).
	ClearColor style.Color
	// Backdrop requests a native translucent backdrop (macOS vibrancy,
	// Windows 11 Mica/Acrylic, KDE Wayland blur), falling back to an opaque
	// surface where unsupported (live: [WindowHandle.SetBackdrop]).
	Backdrop Backdrop
	// ColorSchemePreference overrides the OS appearance for this window. The
	// zero value inherits [AppConfig.ColorSchemePreference] (live:
	// [WindowHandle.SetColorSchemePreference]).
	ColorSchemePreference Preference
	// Transparent requests a per-pixel transparent surface so OS backdrops,
	// window shadows and the desktop show through (creation). Unless
	// ClearColor is set, the window clears to a fully transparent color.
	Transparent bool
	// AppMenu is the initial application menu (live: [WindowHandle.SetAppMenu]).
	AppMenu menu.Menu
	// AppMenuConfig selects who shows the AppMenu: the OS global menu bar
	// where the backend has one, or the in-window [AppMenu] slot (live:
	// [WindowHandle.SetAppMenuPresentation]).
	AppMenuConfig AppMenuConfig
	// ContextMenu selects who handles context menus: the OS or Kite (live:
	// [WindowHandle.SetContextMenuPresentation]).
	ContextMenu ContextMenuConfig
	// CloseAction is what the window does when the user asks to close it. The
	// zero value closes it. [WindowHandle.OnCloseRequested] overrides it at
	// runtime (creation).
	CloseAction CloseAction
	// CanvasID selects the browser canvas element the window draws into on
	// js/wasm (creation). It is ignored elsewhere.
	CanvasID string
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

// PanelConfig configures a floating utility panel created by [App.AddPanel] or
// [RunTray]. The zero value produces a 320×400 frameless panel that starts
// hidden and hides on blur.
//
// Every field is documented as either "(creation)" or "(live: setter)", with
// the same meaning as on [WindowConfig]: live fields have a matching setter
// on [PanelHandle]. Whole-panel opacity has no config field: it is live only,
// through [PanelHandle.SetOpacity].
//
// The fields Width, Height, ClearColor, Backdrop, ColorSchemePreference,
// Transparent, MacOS, Windows and Linux are shared with [WindowConfig] and
// have the same type and meaning there.
type PanelConfig struct {
	// Width and Height are the initial content size in logical points. Zero
	// means 320 and 400 (live: [PanelHandle.SetSize]).
	Width, Height float32
	// AutoHeight sizes the panel to its content within the range when either
	// bound is set (creation).
	AutoHeight HeightRange
	// ClearColor is the color the surface is cleared to before painting. The
	// zero value means "use the theme"; set Transparent for a per-pixel
	// transparent panel (creation).
	ClearColor style.Color
	// Backdrop requests a native translucent backdrop (live:
	// [PanelHandle.SetBackdrop]).
	Backdrop Backdrop
	// ColorSchemePreference overrides the OS appearance for this panel. The
	// zero value inherits [AppConfig.ColorSchemePreference] (live:
	// [PanelHandle.SetColorSchemePreference]).
	ColorSchemePreference Preference
	// Transparent requests a per-pixel transparent surface (creation). Unless
	// ClearColor is set, the panel clears to a fully transparent color.
	Transparent bool
	// StayOpenOnBlur keeps the panel open when it loses focus (creation).
	StayOpenOnBlur bool
	// Pinned keeps the panel open across blur and Escape (live:
	// [PanelHandle.SetPinned]).
	Pinned bool
	// StartVisible shows the panel as soon as the app runs instead of
	// waiting for [PanelHandle.Show] or a tray click (creation).
	StartVisible bool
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

// TrayConfig configures a system tray item created by [App.AddTray] or
// [RunTray]. On js/wasm there is no OS tray: the item is backed by an
// in-memory [tray.MemoryTray] that shows nothing outside the page.
type TrayConfig struct {
	Icon    tray.Icon
	Title   string
	Tooltip string
	Menu    menu.Menu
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
	titleBar              platform.TitleBarStyle
	titleBarControls      Presentation
	role                  platform.WindowRole
	hidden                bool
	alwaysOnTop           bool
	skipTaskbar           bool
	hideOnBlur            bool
	canvasID              string
	backdrop              Backdrop
	colorSchemePreference Preference
	transparent           bool
	appMenu               *menu.Menu
	macos                 MacOSWindowConfig
	windows               WindowsWindowConfig
	linux                 LinuxWindowConfig
}

// options converts the spec to native window options.
func (s surfaceSpec) options() platform.WindowOptions {
	return platform.WindowOptions{
		CanvasID:              s.canvasID,
		Title:                 s.title,
		Width:                 s.width,
		Height:                s.height,
		MinWidth:              s.minWidth,
		MinHeight:             s.minHeight,
		Resizable:             s.resizable,
		Frameless:             s.frameless,
		Role:                  s.role,
		TitleBarStyle:         s.titleBar,
		Hidden:                s.hidden,
		AlwaysOnTop:           s.alwaysOnTop,
		SkipTaskbar:           s.skipTaskbar,
		HideOnBlur:            s.hideOnBlur,
		AppMenu:               s.appMenu,
		Backdrop:              s.backdrop,
		ColorSchemePreference: s.colorSchemePreference,
		Transparent:           s.transparent,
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
		canvasID:              c.CanvasID,
		backdrop:              c.Backdrop,
		colorSchemePreference: c.ColorSchemePreference,
		transparent:           c.Transparent,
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
	if !c.AppMenu.IsEmpty() {
		cloned := c.AppMenu.Clone()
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
		role:                  platform.WindowRolePanel,
		hidden:                !c.StartVisible,
		alwaysOnTop:           true,
		skipTaskbar:           true,
		hideOnBlur:            !c.StayOpenOnBlur,
		backdrop:              c.Backdrop,
		colorSchemePreference: c.ColorSchemePreference,
		transparent:           c.Transparent,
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

// AppMenuConfig configures how a window presents its application menu. It is
// data only: renderers belong to the [AppMenu] slot, never to config.
type AppMenuConfig struct {
	// Presentation says who shows the application menu. [PresentAuto] uses
	// the OS global menu bar where the backend has one (macOS, KDE) and Kite's
	// [AppMenu] slot elsewhere; [PresentNative] insists on the OS menu bar and
	// falls back to the slot where there is none; [PresentManaged] always
	// uses the slot.
	Presentation Presentation
}

// GPUDriver selects the GPU driver an app renders with. The zero value
// [GPUDriverAuto] lets the platform pick, and then lets the KITE_GFX_DRIVER
// environment variable override that choice.
type GPUDriver = platform.GPUDriver

// Supported [GPUDriver] values.
const (
	// GPUDriverAuto uses the platform default driver (Metal on macOS, Vulkan
	// on Linux, Direct3D 11 on Windows, WebGL2 in browsers) unless
	// KITE_GFX_DRIVER names another supported driver.
	GPUDriverAuto = platform.GPUDriverAuto
	// GPUDriverMetal renders with Metal. Available on macOS only.
	GPUDriverMetal = platform.GPUDriverMetal
	// GPUDriverVulkan renders with Vulkan. Available on macOS and Linux.
	GPUDriverVulkan = platform.GPUDriverVulkan
	// GPUDriverD3D11 renders with Direct3D 11. Available on Windows only.
	GPUDriverD3D11 = platform.GPUDriverD3D11
	// GPUDriverWebGL renders with WebGL2. Available in browsers (js/wasm) only.
	GPUDriverWebGL = platform.GPUDriverWebGL
)

// Rasterizer selects the glyph rasterizer. The zero value [RasterizerAuto]
// prefers the OS-native rasterizer, and lets KITE_GFX_RASTERIZER override that
// choice. The rasterizer is process-wide: the last app created wins.
type Rasterizer = platform.Rasterizer

// Supported [Rasterizer] values.
const (
	// RasterizerAuto uses the OS-native rasterizer (CoreText, DirectWrite or
	// FreeType) and falls back to pure Go when it is unavailable, unless
	// KITE_GFX_RASTERIZER selects one explicitly.
	RasterizerAuto = platform.RasterizerAuto
	// RasterizerNative forces the OS-native glyph rasterizer.
	RasterizerNative = platform.RasterizerNative
	// RasterizerGo forces the pure-Go glyph rasterizer, which renders
	// identically on every OS.
	RasterizerGo = platform.RasterizerGo
)

// Toggle is a tri-state switch. The zero value [ToggleAuto] lets the
// environment decide; [ToggleOn] and [ToggleOff] are explicit and cannot be
// overridden by an environment variable.
type Toggle = platform.Toggle

// Supported [Toggle] values.
const (
	// ToggleAuto defers to the matching environment variable and is off
	// when that variable is unset.
	ToggleAuto = platform.ToggleAuto
	// ToggleOn enables the feature regardless of the environment.
	ToggleOn = platform.ToggleOn
	// ToggleOff disables the feature regardless of the environment.
	ToggleOff = platform.ToggleOff
)

// RendererConfig selects the GPU driver and glyph rasterizer for an app.
type RendererConfig struct {
	// Driver selects the GPU driver. Auto lets KITE_GFX_DRIVER or the
	// platform default decide.
	Driver GPUDriver
	// Rasterizer selects the glyph rasterizer. Unlike Driver, it applies to
	// the whole process, not to this app: the rasterizer is a single global
	// shared by every app, so when several apps are created in one process
	// the last one created wins. Auto lets KITE_GFX_RASTERIZER or the
	// platform default decide.
	Rasterizer Rasterizer
}

// DiagnosticsConfig holds debugging switches for an app.
type DiagnosticsConfig struct {
	// GPUValidation enables GPU API validation layers (Vulkan). Auto defers
	// to KITE_VULKAN_VALIDATION.
	GPUValidation Toggle
	// Profiler is reserved for a future profiler and currently has no effect.
	Profiler Toggle
	// Debug prints the resolved app configuration and warnings to stderr at
	// startup. Auto defers to KITE_GFX_DEBUG.
	Debug Toggle
}

// LinuxAppConfig holds app-level Linux settings. Per-window values in
// [LinuxWindowConfig] take precedence.
type LinuxAppConfig struct {
	// DisplayBackend selects Wayland or X11. Auto defers to
	// KITE_GFX_BACKEND, then auto-detects.
	DisplayBackend LinuxDisplayBackend
	// WaylandDecoration selects the Wayland decoration tier. Auto defers to
	// KITE_WAYLAND_DECOR, then the platform default.
	WaylandDecoration LinuxWaylandDecoration
}

// ResolvedConfig is the app-level configuration after merging the explicit
// [AppConfig] fields, the KITE_* environment variables and auto-detection.
// Every setting records its source: option, env or auto.
type ResolvedConfig = host.AppResolved

func (c AppConfig) hostConfig() host.Config {
	return host.Config{
		Renderer: host.RendererConfig{Driver: c.Renderer.Driver, Rasterizer: c.Renderer.Rasterizer},
		Diagnostics: host.DiagnosticsConfig{
			GPUValidation: c.Diagnostics.GPUValidation,
			Profiler:      c.Diagnostics.Profiler,
			Debug:         c.Diagnostics.Debug,
		},
		Linux: host.LinuxConfig{
			DisplayBackend:    c.Linux.DisplayBackend,
			WaylandDecoration: c.Linux.WaylandDecoration,
		},
	}
}

func openHost(cfg AppConfig, b *host.Backend) (*host.Host, error) {
	var h *host.Host
	var err error
	if b != nil {
		h, err = host.OpenBackend(cfg.hostConfig(), b)
	} else {
		h, err = host.Open(cfg.hostConfig())
	}
	if err != nil {
		return nil, err
	}
	applyRasterizer(h.Resolved().Rasterizer.Value)
	h.SetDebugOutput(os.Stderr)
	return h, nil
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
