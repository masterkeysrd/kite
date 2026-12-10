package gfx

import (
	"context"
	"runtime"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
	"github.com/masterkeysrd/kite/platform/clipboard"
)

// ErrUnsupportedPlatform is returned by [Engine.Run] when a [Window] host
// cannot open a window on the current operating system.
var ErrUnsupportedPlatform = host.ErrUnsupportedPlatform

type windowConfig struct {
	platform.WindowOptions
	clearColor    style.Color
	clearColorSet bool
	ctxMenuPref   ContextMenuPreference
	appMenuPref   AppMenuPreference
}

// WindowOption configures a [Window] host.
type WindowOption func(*windowConfig)

// WithCanvasID selects the browser canvas element a [Window] draws into on
// js/wasm.
func WithCanvasID(id string) WindowOption {
	return func(c *windowConfig) {
		c.CanvasID = id
	}
}

// WithTitle sets the window title.
func WithTitle(title string) WindowOption {
	return func(c *windowConfig) {
		c.Title = title
	}
}

// WithSize sets the initial width and height of the content area in points.
func WithSize(w, h float32) WindowOption {
	return func(c *windowConfig) {
		c.Width, c.Height = w, h
	}
}

// WithMinSize sets the minimum width and height of the content area in points.
func WithMinSize(w, h float32) WindowOption {
	return func(c *windowConfig) {
		c.MinWidth, c.MinHeight = w, h
	}
}

// WithResizable controls whether the user can resize the window.
func WithResizable(v bool) WindowOption {
	return func(c *windowConfig) {
		c.Resizable = v
	}
}

// WithFrameless controls whether the window omits its native frame.
func WithFrameless(v bool) WindowOption {
	return func(c *windowConfig) {
		c.Frameless = v
	}
}

// TitleBarStyle selects the window chrome around the content area.
// [TitleBarNative] keeps the default OS titlebar; [TitleBarCustom] extends
// content into the titlebar area so apps can render unified headerbars.
type TitleBarStyle = platform.TitleBarStyle

// Supported [TitleBarStyle] values.
const (
	// TitleBarNative keeps the OS titlebar with its native caption buttons
	// and drag and resize frame.
	TitleBarNative = platform.TitleBarNative
	// TitleBarCustom hides the OS titlebar and extends content into its area.
	// The app draws its own headerbar (see [TitleBar]); native caption
	// buttons, snap behaviour and compositor move/resize stay available
	// through [UseWindowControls].
	TitleBarCustom = platform.TitleBarCustom
)

// WithTitleBarStyle selects the window chrome for the window.
func WithTitleBarStyle(s TitleBarStyle) WindowOption {
	return func(c *windowConfig) {
		c.TitleBarStyle = s
	}
}

// WithClearColor sets the color used to clear the window before drawing.
func WithClearColor(v style.Color) WindowOption {
	return func(c *windowConfig) {
		c.clearColor = v
		c.clearColorSet = true
	}
}

// WithTransparent requests a per-pixel transparent window surface so OS
// backdrops, window shadows, and the desktop show through. When no explicit
// [WithClearColor] is set, the window defaults to a fully transparent clear
// color so apps can render their own translucent backgrounds (e.g.
// Ghostty/Alacritty-style adjustable background opacity).
func WithTransparent(v bool) WindowOption {
	return func(c *windowConfig) {
		c.Transparent = v
	}
}

// WithOpacity sets the initial whole-window opacity in [0, 1]. The zero value
// (0) keeps the default fully opaque (1.0); values outside [0, 1] are clamped.
// Runtime changes use [WindowHandle.SetOpacity] and [gfx.UseWindowOpacity].
func WithOpacity(v float32) WindowOption {
	return func(c *windowConfig) {
		c.WindowOptions.Opacity = v
	}
}

// WithMacOSConfig sets optional macOS-specific window overrides (backdrop
// material, GPU driver). The zero value keeps automatic behavior.
func WithMacOSConfig(cfg MacOSWindowConfig) WindowOption {
	return func(c *windowConfig) {
		c.MacOS = cfg
	}
}

// WithWindowsConfig sets optional Windows-specific window overrides (DWM
// backdrop material, corner preference). The zero value keeps automatic behavior.
func WithWindowsConfig(cfg WindowsWindowConfig) WindowOption {
	return func(c *windowConfig) {
		c.Windows = cfg
	}
}

// WithLinuxConfig sets optional Linux-specific window overrides (display
// backend, Wayland decoration tier, backdrop mode). The zero value keeps
// automatic behavior.
func WithLinuxConfig(cfg LinuxWindowConfig) WindowOption {
	return func(c *windowConfig) {
		c.Linux = cfg
	}
}

// WithBackdrop requests a native translucent OS backdrop for the window
// (macOS vibrancy, Windows 11 Mica/Acrylic, KDE Wayland blur), falling back to
// an opaque surface where unsupported.
func WithBackdrop(b Backdrop) WindowOption {
	return func(c *windowConfig) {
		c.Backdrop = b
	}
}

// WithColorSchemePreference configures the window's initial color-scheme
// override ([PreferenceSystem], [PreferenceLight], or [PreferenceDark]).
func WithColorSchemePreference(p Preference) WindowOption {
	return func(c *windowConfig) {
		c.ColorSchemePreference = p
	}
}

// WithAppMenu sets the initial application menu for the window.
func WithAppMenu(m menu.Menu) WindowOption {
	cloned := m.Clone()
	return func(c *windowConfig) {
		c.AppMenu = &cloned
	}
}

// WithAppMenuPreference selects how the window presents its registered
// AppMenu: [AppMenuAuto] (OS global bar where available), [AppMenuNative],
// or [AppMenuCustom] (in-window rendering with shortcuts always active).
func WithAppMenuPreference(p AppMenuPreference) WindowOption {
	return func(c *windowConfig) {
		c.appMenuPref = p
	}
}

// WithContextMenuPreference selects whether the window prefers OS-native or
// Kite GPU floating popups for ephemeral context menus. It never affects
// AppMenu hosting.
func WithContextMenuPreference(p ContextMenuPreference) WindowOption {
	return func(c *windowConfig) {
		c.ctxMenuPref = p
	}
}

type windowHost struct {
	cfg     windowConfig
	host    *host.Host
	hostErr error
}

var _ Host = (*windowHost)(nil)

// Window returns a host that draws into a native window, or into a canvas on
// js/wasm. Nothing opens until [Engine.Run]. Opening the window, the macOS
// main-thread requirement and [ErrUnsupportedPlatform] are reported by Run.
//
// The engine uses system fonts, the OS clipboard and the window's color scheme
// and scale factor unless options override the fonts or clipboard. On macOS,
// call Run on the main OS thread.
func Window(opts ...WindowOption) Host {
	rt, rtErr := openHost(AppConfig{})
	if rtErr != nil {
		rt = fallbackHost()
	}
	h := &windowHost{host: rt, hostErr: rtErr, cfg: windowConfig{
		WindowOptions: platform.DefaultWindowOptions(),
		clearColor:    style.Hex("#edf3f5"),
	}}
	for _, opt := range opts {
		if opt != nil {
			opt(&h.cfg)
		}
	}
	applyTransparentDefault(&h.cfg)
	return h
}

// applyTransparentDefault defaults the clear color to fully transparent when
// the window requested a transparent surface and the author did not set an
// explicit clear color.
func applyTransparentDefault(c *windowConfig) {
	if c.Transparent && !c.clearColorSet {
		c.clearColor = style.Transparent
	}
}

func (h *windowHost) configure(o *Options) {
	o.Width, o.Height = h.cfg.Width, h.cfg.Height
	o.ClearColor = h.cfg.clearColor
	o.ExplicitClearColor = h.cfg.clearColorSet
	o.Backdrop = h.cfg.Backdrop
	o.ColorSchemePreference = h.cfg.ColorSchemePreference
	o.Fonts = NewSystemFontRegistry()
	o.Clipboard = clipboard.New()
	if h.cfg.AppMenu != nil {
		o.AppMenu = h.cfg.AppMenu.Clone()
	}
}

func (h *windowHost) driver() Driver   { return nil }
func (h *windowHost) surface() Surface { return nil }

func (h *windowHost) Run(ctx context.Context, eng *Engine) (err error) {
	if ctx.Err() != nil {
		return nil
	}
	// Pin the goroutine to one OS thread for the full window lifecycle (OpenWindow through
	// Close) so single-threaded native toolkits (AppKit, GTK/libdecor, Win32) never see
	// calls migrate across OS threads.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if h.hostErr != nil {
		return h.hostErr
	}
	winOpts := h.cfg.WindowOptions
	if winOpts.AppMenu != nil {
		wrapped := wrapMenuCallbacks(eng, *winOpts.AppMenu)
		winOpts.AppMenu = &wrapped
	}

	winOpts, _, err = h.host.PrepareWindow(winOpts)
	if err != nil {
		return err
	}
	win, err := h.host.OpenWindow(winOpts)
	if err != nil {
		return err
	}
	defer win.Close()

	drv, err := newDriver(win, false, rendererSettingsOf(h.host))
	if err != nil {
		return err
	}
	defer func() {
		if cerr := drv.Close(); err == nil {
			err = cerr
		}
	}()

	surf, err := drv.OpenSurface(win)
	if err != nil {
		return err
	}
	// Close surface before driver, and driver before win.
	defer func() {
		if cerr := surf.Close(); err == nil {
			err = cerr
		}
	}()
	defer eng.Close()

	eng.Bind(drv, surf)

	w, ht, scale := win.Size()
	eng.SetWaker(win.Wake)
	defer eng.SetWaker(nil)

	syncWindowTheme(win, eng, surf, h.cfg.Transparent)
	defer engine.ConfigureThemeHost(eng, nil)
	defer engine.ConfigureBackdropHost(eng, nil)
	wireWindowOpacityTarget(win, eng, winOpts.Opacity)
	defer clearWindowOpacityTarget(eng)
	eng.Resize(w, ht, scale)
	if eng.Err() != nil {
		return nil
	}

	wireWindowMenuTargets(win, eng, h.cfg.ctxMenuPref, h.cfg.appMenuPref)
	defer clearWindowMenuTargets(eng)
	wireWindowControlsTargets(win, eng, h.cfg.TitleBarStyle, nil)
	defer clearWindowControlsTargets(eng)

	var lastCtrlMaximized bool
	var lastCtrlInset geom.Edges
	if ctrl, ok := win.(platform.WindowControlsTarget); ok {
		lastCtrlMaximized = ctrl.Maximized()
		lastCtrlInset = ctrl.SafeInset()
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
		case <-eng.Stopping():
		case <-done:
			return
		}
		win.Wake()
	}()

	stopping := func() bool {
		select {
		case <-ctx.Done():
			return true
		case <-eng.Stopping():
			return true
		default:
			return false
		}
	}
	imeTarget, hasIME := win.(platform.IMETarget)
	frameSync, _ := win.(platform.FrameSyncTarget)
	var lastIMERect geom.Rect
	var lastIMEActive bool
	return win.Run(platform.Handler{
		OnInput: eng.HandleInput,
		OnResize: func(w, ht, scale float32) {
			eng.Resize(w, ht, scale)
			trackWindowControlsChange(win, eng, &lastCtrlMaximized, &lastCtrlInset)
		},
		OnVisibilityChange: eng.SetVisible,
		OnFrame: func() {
			if stopping() {
				if frameSync != nil {
					frameSync.EndFrame(false)
				}
				win.Close()
				return
			}
			before := engine.PresentCount(eng)
			eng.StepFrame()
			if frameSync != nil {
				frameSync.EndFrame(engine.PresentCount(eng) != before)
			}
			if eng.Err() != nil {
				win.Close()
				return
			}
			win.SetCursor(eng.HoveredCursor())
			if hasIME {
				rect, active := eng.IMECaretRect()
				if active != lastIMEActive || (active && rect != lastIMERect) {
					lastIMERect, lastIMEActive = rect, active
					imeTarget.SetIMECaretRect(rect, active)
				}
			}
		},
	})
}

func wireWindowMenuTargets(win platform.Window, eng *Engine, ctxPref ContextMenuPreference, appMenuPref AppMenuPreference) {
	eng.SetCaps(platform.CapsOf(win))
	AttachContextMenuFallback(eng)
	appMenuTarget, isAppMenuTarget := win.(platform.AppMenuTarget)
	hasAppMenuHost := isAppMenuTarget && appMenuTarget.HasAppMenuHost()

	// Suppress OS hosting BEFORE enabling it so opening an AppMenuCustom window
	// never flashes the OS menu bar.
	engine.SetAppMenuCustom(eng, appMenuPref == AppMenuCustom)

	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		if hasAppMenuHost {
			// Register the OS target even under AppMenuCustom so switching
			// back to AppMenuAuto/AppMenuNative at runtime immediately
			// populates the OS bar.
			h.OnAppMenu = func(m menu.Menu) {
				appMenuTarget.SetAppMenu(wrapMenuCallbacks(eng, m))
			}
		} else {
			h.OnAppMenu = nil
		}
		h.OnContextMenu = nil
		if ctxPref != ContextMenuCustom {
			if cm, ok := win.(platform.ContextMenuTarget); ok {
				h.OnContextMenu = func(m menu.Menu, x, y float32) bool {
					return cm.ShowContextMenu(wrapMenuCallbacks(eng, m), x, y)
				}
			}
		}
		h.OnWindowMenu = nil
		if wm, ok := win.(platform.WindowMenuTarget); ok {
			h.OnWindowMenu = wm.ShowWindowMenu
		}
	})

	engine.SetAppMenuHosted(eng, hasAppMenuHost)

	if hasAppMenuHost && engine.AppMenuHosted(eng) {
		if cur := eng.AppMenu(); !cur.IsEmpty() {
			appMenuTarget.SetAppMenu(wrapMenuCallbacks(eng, cur))
		}
	}
}

func clearWindowMenuTargets(eng *Engine) {
	unregisterFloatingDropdown(eng.Document())
	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		h.OnAppMenu = nil
		h.OnContextMenu = nil
		h.OnWindowMenu = nil
	})
}

// wireWindowControlsTargets binds e's internal window-control host to win's
// native [platform.WindowControlsTarget] (drag, resize, minimize, maximize,
// close, safe insets) and notifies the document so custom titlebars render.
// When onCloseReq is non-nil, the caption close button honors it: the window
// only receives [platform.WindowControlsTarget.Close] when onCloseReq returns
// true (mirroring OnCloseRequested semantics, e.g. SetCloseHides).
func wireWindowControlsTargets(win platform.Window, eng *Engine, titleBarStyle TitleBarStyle, onCloseReq func() bool) {
	ctrl, ok := win.(platform.WindowControlsTarget)
	if !ok {
		return
	}
	engine.ConfigureWindowControls(eng, func(h *engine.WindowControlsHost) {
		h.OnStartDrag = ctrl.StartDrag
		h.OnStartResize = func(edge uint8) {
			ctrl.StartResize(platform.ResizeEdge(edge))
		}
		h.OnMinimize = ctrl.Minimize
		h.OnToggleMaximize = func() {
			ctrl.ToggleMaximize()
			engine.NotifyWindowControlsChange(eng)
		}
		h.OnClose = func() {
			if onCloseReq == nil || onCloseReq() {
				ctrl.Close()
			}
		}
		h.OnMaximized = ctrl.Maximized
		h.OnSafeInset = ctrl.SafeInset
		h.ControlsOnLeft = ctrl.ControlsOnLeft()
		h.CustomTitleBar = titleBarStyle == TitleBarCustom
	})
	if wm, ok := win.(platform.WindowMenuTarget); ok {
		engine.ConfigureWindowControls(eng, func(h *engine.WindowControlsHost) {
			h.OnShowWindowMenu = wm.ShowWindowMenu
		})
	}
	if tb, ok := win.(platform.TitleBarTarget); ok {
		engine.ConfigureWindowControls(eng, func(h *engine.WindowControlsHost) {
			h.OnSetTitleBarStyle = func(s uint8) bool {
				return tb.SetTitleBarStyle(platform.TitleBarStyle(s))
			}
		})
	}
	engine.NotifyWindowControlsChange(eng)
}

// clearWindowControlsTargets detaches e's window-control host bindings.
func clearWindowControlsTargets(eng *Engine) {
	engine.ConfigureWindowControls(eng, func(h *engine.WindowControlsHost) {
		h.OnStartDrag = nil
		h.OnStartResize = nil
		h.OnMinimize = nil
		h.OnToggleMaximize = nil
		h.OnClose = nil
		h.OnShowWindowMenu = nil
		h.OnSetTitleBarStyle = nil
		h.OnMaximized = nil
		h.OnSafeInset = nil
		h.Maximized = false
		h.ControlsOnLeft = false
		h.SafeInset = geom.Edges{}
		h.CustomTitleBar = false
	})
}

// trackWindowControlsChange compares the window's live (maximized, safe inset)
// state against the last observed values and dispatches
// [engine.EventWindowControlsChange] when either changes.
func trackWindowControlsChange(win platform.Window, eng *Engine, lastMaximized *bool, lastInset *geom.Edges) {
	ctrl, ok := win.(platform.WindowControlsTarget)
	if !ok {
		return
	}
	curMax := ctrl.Maximized()
	curInset := ctrl.SafeInset()
	if *lastMaximized != curMax || *lastInset != curInset {
		*lastMaximized = curMax
		*lastInset = curInset
		engine.NotifyWindowControlsChange(eng)
	}
}

func wrapMenuCallbacks(eng *Engine, m menu.Menu) menu.Menu {
	out := m.Clone()
	wrapMenuItems(eng, out.Items)
	return out
}

func wrapMenuItems(eng *Engine, items []menu.Item) {
	for i := range items {
		if fn := items[i].OnClick; fn != nil {
			cb := fn
			items[i].OnClick = func() {
				eng.PostMacro(cb)
			}
		}
		if len(items[i].Submenu.Items) > 0 {
			wrapMenuItems(eng, items[i].Submenu.Items)
		}
	}
}

type surfaceDriver interface {
	Driver
	OpenSurface(win platform.Window) (Surface, error)
}

func windowTransparentSurface(win platform.Window) bool {
	if ts, ok := win.(platform.TransparentSurfaceTarget); ok {
		return ts.TransparentSurface()
	}
	return false
}

type transparentSurface interface {
	SetTransparent(transparent bool)
	SupportsTransparent() bool
}

type surfaceBackdropHost struct {
	win         platform.Window
	target      platform.BackdropTarget
	surface     transparentSurface
	transparent bool
}

func (h surfaceBackdropHost) SetBackdrop(b theme.Backdrop) bool {
	if b != theme.BackdropNone && h.surface != nil && !h.surface.SupportsTransparent() {
		_ = h.target.SetBackdrop(theme.BackdropNone)
		h.surface.SetTransparent(false)
		return false
	}
	active := h.target.SetBackdrop(b)
	if h.surface != nil {
		h.surface.SetTransparent((active || windowTransparentSurface(h.win) || h.transparent) && h.surface.SupportsTransparent())
	}
	return active
}

func syncWindowTheme(win platform.Window, eng *Engine, surf Surface, transparent bool) {
	var t Theme
	if tt, ok := win.(platform.ThemeTarget); ok {
		t = tt.Theme()
		engine.ConfigureThemeHost(eng, tt)
	} else {
		t = Theme{SystemScheme: win.ColorScheme()}.Normalized()
	}
	ts, _ := surf.(transparentSurface)
	wantTransparent := windowTransparentSurface(win) || transparent
	backdropActive := false
	if bt, ok := win.(platform.BackdropTarget); ok {
		backdropActive = bt.BackdropActive()
		wantTransparent = wantTransparent || backdropActive
		if wantTransparent && ts != nil && !ts.SupportsTransparent() {
			if backdropActive {
				_ = bt.SetBackdrop(theme.BackdropNone)
				backdropActive = false
			}
			ts.SetTransparent(false)
		} else if ts != nil {
			ts.SetTransparent(wantTransparent)
		}
		if ts != nil {
			engine.ConfigureBackdropHost(eng, surfaceBackdropHost{win: win, target: bt, surface: ts, transparent: transparent})
		} else {
			engine.ConfigureBackdropHost(eng, bt)
		}
	} else if ts != nil {
		ts.SetTransparent(wantTransparent && ts.SupportsTransparent())
	}
	if ts != nil {
		eng.Document().AddEventListener(event.EventBackdropChange, func(ev event.Event) {
			if be, ok := ev.(*theme.BackdropEvent); ok {
				if be.Active && !ts.SupportsTransparent() {
					ts.SetTransparent(false)
					eng.SetBackdropActive(false)
					return
				}
				ts.SetTransparent((be.Active || windowTransparentSurface(win) || transparent) && ts.SupportsTransparent())
			}
		})
	}
	engine.SetTransparentSurface(eng, transparent)
	engine.SyncInitialTheme(eng, t, backdropActive)
}
