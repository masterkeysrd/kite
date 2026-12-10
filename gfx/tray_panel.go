package gfx

import (
	"context"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/apphook"
	"github.com/masterkeysrd/kite/platform/clipboard"
)

// HeightRange specifies minimum and maximum heights (in logical pixels) for
// content-driven auto-height panels. Setting Max > 0 enables auto-height.
type HeightRange struct {
	Min float32
	Max float32
}

// PanelConfig configures a floating utility panel created by [App.AddPanel] or
// embedded in [TrayPanelConfig]. The zero value produces a 320×400 frameless
// panel that starts hidden and auto-hides on blur.
type PanelConfig struct {
	Width                 float32
	Height                float32
	AutoHeight            HeightRange
	ClearColor            style.Color
	Backdrop              Backdrop
	ColorSchemePreference Preference
	StayOpenOnBlur        bool
	Pinned                bool
	StartVisible          bool
	// Transparent requests a per-pixel transparent panel surface. When
	// ClearColor is unset, the panel defaults to a fully transparent clear
	// color.
	Transparent bool
	// Opacity is the initial whole-panel opacity in [0, 1]. Zero (the
	// default) means fully opaque (1.0).
	Opacity float32
	// MacOS carries optional macOS-specific window overrides.
	MacOS MacOSWindowConfig
	// Windows carries optional Windows-specific window overrides.
	Windows WindowsWindowConfig
	// Linux carries optional Linux-specific window overrides.
	Linux LinuxWindowConfig
}

// TrayConfig configures a system tray item created by [App.AddTray] or
// embedded in [TrayPanelConfig].
type TrayConfig struct {
	Icon    tray.Icon
	Title   string
	Tooltip string
	Menu    menu.Menu
	OnClick func(tray.ClickEvent)
}

// TrayPanelConfig configures a single-call [TrayPanel] host combining a
// floating [PanelConfig] and a bound [TrayConfig].
type TrayPanelConfig struct {
	Panel PanelConfig
	Tray  TrayConfig
}

type resolvedPanelConfig struct {
	title         string
	width         float32
	height        float32
	autoHeight    bool
	minHeight     float32
	maxHeight     float32
	clearColor    style.Color
	clearColorSet bool
	backdrop      Backdrop
	preference    Preference
	hideOnBlur    bool
	pinned        bool
	startVisible  bool
	transparent   bool
	opacity       float32
	macos         MacOSWindowConfig
	windows       WindowsWindowConfig
	linux         LinuxWindowConfig
}

func resolvePanelConfig(cfg PanelConfig) resolvedPanelConfig {
	out := resolvedPanelConfig{
		title:        "Kite",
		width:        320,
		height:       400,
		clearColor:   style.Hex("#edf3f5"),
		backdrop:     cfg.Backdrop,
		preference:   cfg.ColorSchemePreference,
		hideOnBlur:   !cfg.StayOpenOnBlur,
		pinned:       cfg.Pinned,
		startVisible: cfg.StartVisible,
		transparent:  cfg.Transparent,
		opacity:      cfg.Opacity,
		macos:        cfg.MacOS,
		windows:      cfg.Windows,
		linux:        cfg.Linux,
	}
	if cfg.Transparent {
		out.clearColor = style.Transparent
	}
	if cfg.Width > 0 {
		out.width = cfg.Width
	}
	if cfg.Height > 0 {
		out.height = cfg.Height
	}
	if cfg.ClearColor != (style.Color{}) {
		out.clearColor = cfg.ClearColor
		out.clearColorSet = true
	}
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

type trayPanelHost struct {
	cfg   TrayPanelConfig
	panel resolvedPanelConfig
	hooks apphook.Backends
}

var _ Host = (*trayPanelHost)(nil)

// TrayPanel returns an ergonomic single-call [Host] for tray-panel-only
// applications, built on [NewApp] with accessory mode, a system tray item, and
// a bound floating panel.
func TrayPanel(cfg ...TrayPanelConfig) Host {
	var c TrayPanelConfig
	if len(cfg) > 0 {
		c = cfg[0]
		c.Tray.Menu = c.Tray.Menu.Clone()
	}
	return &trayPanelHost{
		cfg:   c,
		panel: resolvePanelConfig(c.Panel),
	}
}

func (h *trayPanelHost) configure(o *Options) {
	o.Width, o.Height = h.panel.width, h.panel.height
	o.ClearColor = h.panel.clearColor
	o.ExplicitClearColor = h.panel.clearColorSet
	o.Backdrop = h.panel.backdrop
	o.ColorSchemePreference = h.panel.preference
	o.Fonts = NewSystemFontRegistry()
	o.Clipboard = clipboard.New()
	o.Hidden = !h.panel.startVisible
	o.AutoHeight = h.panel.autoHeight
	if h.hooks.Tray != nil {
		o.Tray = h.hooks.Tray
	}
}

func (h *trayPanelHost) driver() Driver   { return nil }
func (h *trayPanelHost) surface() Surface { return nil }

func (h *trayPanelHost) Run(ctx context.Context, eng *Engine) error {
	if ctx.Err() != nil {
		return nil
	}

	app := NewApp(AppConfig{Accessory: true})
	app.hooks.Platform = h.hooks.Platform

	panel := app.attachPanelEngine(eng, h.panel)
	tr := app.AddTray(h.cfg.Tray)
	if h.hooks.Tray != nil {
		tr.setBackend(h.hooks.Tray)
	}
	tr.BindPanel(panel)

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-eng.Stopping():
			app.Quit()
		case <-done:
		}
	}()

	return app.Run(ctx)
}
