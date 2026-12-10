package gfx

import (
	"context"
	"errors"
	"math"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/platform/clipboard"
)

// AppConfig configures a multi-surface [App] created by [NewApp].
type AppConfig struct {
	// Accessory hides the application from the macOS Dock (appropriate for
	// tray-panel-only utilities).
	Accessory bool
	// Fonts optionally supplies a shared [FontRegistry] used across every
	// window, panel, and floating popup created by the app. When nil, a single
	// system registry is created lazily and shared by all surfaces.
	Fonts *FontRegistry
	// Platform injects a custom [platform.App] backend, useful for
	// deterministic headless multi-surface testing.
	Platform platform.App
	// Driver optionally supplies a shared GPU [Driver] for headless or custom
	// multi-surface [App] tests. When nil and Platform is set, windows default
	// to a no-op driver.
	Driver Driver
	// SurfaceFactory overrides how per-window [Surface] instances are created
	// inside [App.Run]. When nil and Platform is set, windows default to a
	// no-op surface.
	SurfaceFactory func(platform.Window) (Surface, error)
	// ColorSchemePreference sets the default app-level color-scheme override
	// inherited by windows and panels that do not specify their own preference.
	ColorSchemePreference Preference
	// Renderer selects the GPU driver and glyph rasterizer. Zero values are
	// Auto: the KITE_GFX_DRIVER and KITE_GFX_RASTERIZER environment
	// variables may decide, otherwise the platform default applies.
	Renderer RendererConfig
	// Diagnostics holds debugging switches.
	Diagnostics DiagnosticsConfig
	// Linux holds app-level Linux settings.
	Linux LinuxAppConfig
}

// WindowConfig configures a top-level window registered via [App.AddWindow].
// The zero value produces a resizable 800×600 window titled "Kite".
type WindowConfig struct {
	Title                 string
	Width                 float32
	Height                float32
	MinWidth              float32
	MinHeight             float32
	FixedSize             bool
	Frameless             bool
	TitleBarStyle         TitleBarStyle
	Hidden                bool
	ClearColor            style.Color
	Backdrop              Backdrop
	ColorSchemePreference Preference
	AppMenu               menu.Menu
	ContextMenuPreference ContextMenuPreference
	// AppMenuPreference selects how the window presents its registered
	// AppMenu ([AppMenuAuto], [AppMenuNative], or [AppMenuCustom]).
	AppMenuPreference AppMenuPreference
	CanvasID          string
	// Transparent requests a per-pixel transparent window surface. When
	// ClearColor is unset, the window defaults to a fully transparent clear
	// color.
	Transparent bool
	// Opacity is the initial whole-window opacity in [0, 1]. Zero (the
	// default) means fully opaque (1.0).
	Opacity float32
	// MacOS carries optional macOS-specific window overrides.
	MacOS MacOSWindowConfig
	// Windows carries optional Windows-specific window overrides.
	Windows WindowsWindowConfig
	// Linux carries optional Linux-specific window overrides.
	Linux LinuxWindowConfig
}

func resolveAppWindowConfig(cfg WindowConfig) windowConfig {
	opts := platform.DefaultWindowOptions()
	if cfg.Title != "" {
		opts.Title = cfg.Title
	}
	if cfg.Width > 0 {
		opts.Width = cfg.Width
	}
	if cfg.Height > 0 {
		opts.Height = cfg.Height
	}
	if cfg.MinWidth > 0 {
		opts.MinWidth = cfg.MinWidth
	}
	if cfg.MinHeight > 0 {
		opts.MinHeight = cfg.MinHeight
	}
	opts.Resizable = !cfg.FixedSize
	opts.Frameless = cfg.Frameless
	opts.TitleBarStyle = cfg.TitleBarStyle
	opts.Hidden = cfg.Hidden
	opts.CanvasID = cfg.CanvasID
	opts.Backdrop = cfg.Backdrop
	opts.ColorSchemePreference = cfg.ColorSchemePreference
	opts.Transparent = cfg.Transparent
	opts.Opacity = cfg.Opacity
	opts.MacOS = cfg.MacOS
	opts.Windows = cfg.Windows
	opts.Linux = cfg.Linux
	if !cfg.AppMenu.IsEmpty() {
		cloned := cfg.AppMenu.Clone()
		opts.AppMenu = &cloned
	}
	clearColor := style.Hex("#edf3f5")
	clearColorSet := false
	if cfg.Transparent {
		clearColor = style.Transparent
	}
	if cfg.ClearColor != (style.Color{}) {
		clearColor = cfg.ClearColor
		clearColorSet = true
	}
	return windowConfig{
		WindowOptions: opts,
		clearColor:    clearColor,
		clearColorSet: clearColorSet,
		ctxMenuPref:   cfg.ContextMenuPreference,
		appMenuPref:   cfg.AppMenuPreference,
	}
}

// App coordinates multiple native windows, floating tray panels, and system
// tray items on one shared OS event loop.
type App struct {
	cfg            AppConfig
	host           *host.Host
	hostErr        error
	platformTraits platform.Traits
	mu             sync.Mutex
	fonts          *FontRegistry
	atlas          *gpu.Atlas
	windows        []*WindowHandle
	panels         []*PanelHandle
	trays          []*TrayHandle

	running  atomic.Bool
	quitOnce sync.Once
	quitReq  chan struct{}
	pAppMu   sync.Mutex
	pApp     platform.App
	drvMu    sync.Mutex
	gpuDrv   surfaceDriver
	popup    *popupMenuHost
	runErr   error
}

// sharedFonts returns the single FontRegistry shared by all windows, panels,
// and floating popups belonging to this App.
func (a *App) sharedFonts() *FontRegistry {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.fonts == nil {
		if a.cfg.Fonts != nil {
			a.fonts = a.cfg.Fonts
		} else {
			a.fonts = NewSystemFontRegistry()
		}
	}
	return a.fonts
}

// sharedAtlas returns the single *gpu.Atlas shared across windows, panels,
// and floating popups when using a shared GPU driver.
func (a *App) sharedAtlas() *gpu.Atlas {
	if a.cfg.SurfaceFactory != nil && a.cfg.Driver == nil {
		return nil
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.atlas == nil {
		a.atlas = gpu.NewAtlas(2048)
	}
	return a.atlas
}

// ResolvedConfig returns the app-level configuration after merging the
// explicit [AppConfig] fields, the KITE_* environment variables and
// auto-detection, with the source of each value and any warnings recorded so
// far.
func (a *App) ResolvedConfig() ResolvedConfig {
	r := a.host.Resolved()
	r.Warnings = a.host.Warnings()
	return r
}

// NewApp constructs a multi-surface application host. Invalid explicit
// settings are reported by [App.Run].
func NewApp(cfg ...AppConfig) *App {
	var c AppConfig
	if len(cfg) > 0 {
		c = cfg[0]
	}
	h, err := openHost(c)
	if err != nil {
		h = fallbackHost()
	}
	return &App{
		cfg:            c,
		host:           h,
		hostErr:        err,
		platformTraits: h.Traits(),
		quitReq:        make(chan struct{}),
	}
}

// traits returns the app's resolved platform conventions, falling back to the
// running environment's defaults for zero-valued apps.
func (a *App) traits() platform.Traits {
	if a == nil || a.platformTraits.ShortcutOS == "" {
		return defaultTraits()
	}
	return a.platformTraits
}

// defaultTraits returns the running environment's platform conventions. It is
// the single place gfx asks host for them, so internal/gfx/engine never links
// native backends.
func defaultTraits() platform.Traits {
	return host.DefaultTraits()
}

// AddWindow registers a top-level window on the application and creates its
// [Engine] immediately so UI trees can be mounted before [App.Run].
func (a *App) AddWindow(cfg ...WindowConfig) *WindowHandle {
	var c WindowConfig
	if len(cfg) > 0 {
		c = cfg[0]
	}
	resolved := resolveAppWindowConfig(c)
	if resolved.ColorSchemePreference == PreferenceSystem && a.cfg.ColorSchemePreference != PreferenceSystem {
		resolved.ColorSchemePreference = a.cfg.ColorSchemePreference
	}
	engOpts := Options{
		Width:                 resolved.Width,
		Height:                resolved.Height,
		ScaleFactor:           1,
		ClearColor:            resolved.clearColor,
		ExplicitClearColor:    resolved.clearColorSet,
		Backdrop:              resolved.Backdrop,
		ColorSchemePreference: resolved.ColorSchemePreference,
		Fonts:                 a.sharedFonts(),
		Atlas:                 a.sharedAtlas(),
		Clipboard:             clipboard.New(),
		Hidden:                resolved.Hidden,
		Traits:                a.traits(),
	}
	if resolved.AppMenu != nil {
		engOpts.AppMenu = resolved.AppMenu.Clone()
	}
	eng := engine.New(nil, nil, engOpts)
	AttachContextMenuFallback(eng)

	h := &WindowHandle{
		app: a,
		cfg: resolved,
		eng: eng,
	}
	a.mu.Lock()
	a.windows = append(a.windows, h)
	a.mu.Unlock()
	return h
}

// AddPanel registers a persistent floating tray panel on the application and
// creates its [Engine] immediately. Panels default to frameless, always-on-top,
// skip-taskbar, and hidden until shown.
func (a *App) AddPanel(cfg ...PanelConfig) *PanelHandle {
	var c PanelConfig
	if len(cfg) > 0 {
		c = cfg[0]
	}
	resolved := resolvePanelConfig(c)
	if resolved.preference == PreferenceSystem && a.cfg.ColorSchemePreference != PreferenceSystem {
		resolved.preference = a.cfg.ColorSchemePreference
	}
	engOpts := Options{
		Width:                 resolved.width,
		Height:                resolved.height,
		ScaleFactor:           1,
		ClearColor:            resolved.clearColor,
		ExplicitClearColor:    resolved.clearColorSet,
		Backdrop:              resolved.backdrop,
		ColorSchemePreference: resolved.preference,
		Fonts:                 a.sharedFonts(),
		Atlas:                 a.sharedAtlas(),
		Clipboard:             clipboard.New(),
		Hidden:                !resolved.startVisible,
		Traits:                a.traits(),
	}
	eng := engine.New(nil, nil, engOpts)
	return a.attachPanelEngine(eng, resolved)
}

func (a *App) attachPanelEngine(eng *Engine, cfg resolvedPanelConfig) *PanelHandle {
	if cfg.autoHeight {
		engine.SetAutoHeight(eng, true)
	}
	AttachContextMenuFallback(eng)

	p := &PanelHandle{
		app: a,
		cfg: cfg,
		eng: eng,
	}
	p.pinned.Store(cfg.pinned)
	p.wireEscapeHide()

	a.mu.Lock()
	a.panels = append(a.panels, p)
	a.mu.Unlock()
	return p
}

// AddTray registers a system tray item on the application.
func (a *App) AddTray(cfg ...TrayConfig) *TrayHandle {
	var c TrayConfig
	if len(cfg) > 0 {
		c = cfg[0]
	}
	th := &TrayHandle{
		app:           a,
		tray:          c.Backend,
		customBackend: c.Backend != nil,
		hasMenu:       !c.Menu.IsEmpty(),
		onClick:       c.OnClick,
		icon:          c.Icon,
		hasIcon:       !c.Icon.IsZero(),
		title:         c.Title,
		hasTitle:      c.Title != "",
		tooltip:       c.Tooltip,
		hasTooltip:    c.Tooltip != "",
		menu:          c.Menu.Clone(),
	}
	a.mu.Lock()
	a.trays = append(a.trays, th)
	a.mu.Unlock()
	return th
}

// Quit requests that the application event loop exit cleanly.
func (a *App) Quit() {
	a.quitOnce.Do(func() { close(a.quitReq) })
	a.pAppMu.Lock()
	pApp := a.pApp
	a.pAppMu.Unlock()
	if pApp != nil {
		pApp.Quit()
	}
}

func (a *App) setErr(err error) {
	if err == nil {
		return
	}
	a.mu.Lock()
	a.runErr = errors.Join(a.runErr, err)
	a.mu.Unlock()
}

func (a *App) openSurface(win platform.Window) (Driver, Surface, error) {
	if a.cfg.SurfaceFactory != nil {
		drv := a.cfg.Driver
		if drv == nil {
			drv = nopDriver{}
		}
		surf, err := a.cfg.SurfaceFactory(win)
		if err != nil {
			return nil, nil, err
		}
		if surf == nil {
			surf = nopSurface{}
		}
		return drv, surf, nil
	}
	if a.cfg.Platform != nil {
		drv := a.cfg.Driver
		if drv == nil {
			drv = nopDriver{}
		}
		return drv, nopSurface{}, nil
	}
	a.drvMu.Lock()
	defer a.drvMu.Unlock()
	if a.gpuDrv == nil {
		drv, err := newDriver(win, true, rendererSettingsOf(a.host))
		if err != nil {
			return nil, nil, err
		}
		a.gpuDrv = drv
	}
	surf, err := a.gpuDrv.OpenSurface(win)
	if err != nil {
		return nil, nil, err
	}
	return a.gpuDrv, surf, nil
}

// Run opens the platform application loop, materializes all registered windows,
// panels, and trays, binds GPU drivers, and runs until ctx is cancelled or
// [App.Quit] is called.
func (a *App) Run(ctx context.Context) error {
	if ctx.Err() != nil {
		return nil
	}
	if a.hostErr != nil {
		return a.hostErr
	}
	if !a.running.CompareAndSwap(false, true) {
		return errors.New("gfx: app is already running or has run")
	}

	if a.cfg.Platform == nil {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
	}

	var pApp platform.App
	var err error
	if a.cfg.Platform != nil {
		pApp = a.cfg.Platform
	} else {
		pApp, err = a.host.OpenApp(platform.AppOptions{Accessory: a.cfg.Accessory})
		if err != nil {
			return err
		}
	}

	a.pAppMu.Lock()
	a.pApp = pApp
	a.popup = newPopupMenuHost(a, pApp)
	a.pAppMu.Unlock()
	defer func() {
		a.pAppMu.Lock()
		a.pApp = nil
		a.popup = nil
		a.pAppMu.Unlock()
		a.drvMu.Lock()
		a.gpuDrv = nil
		a.drvMu.Unlock()
	}()

	a.mu.Lock()
	trays := append([]*TrayHandle(nil), a.trays...)
	windows := append([]*WindowHandle(nil), a.windows...)
	panels := append([]*PanelHandle(nil), a.panels...)
	a.mu.Unlock()

	var openedTrays []tray.Tray
	var openedWins []platform.Window
	var openedSurfaces []Surface

	cleanupAll := func() {
		a.pAppMu.Lock()
		popup := a.popup
		a.pAppMu.Unlock()
		if popup != nil {
			popup.cleanup()
		}
		for _, h := range windows {
			h.eng.SetWaker(nil)
			engine.ConfigureThemeHost(h.eng, nil)
			engine.ConfigureBackdropHost(h.eng, nil)
			clearWindowMenuTargets(h.eng)
			clearWindowControlsTargets(h.eng)
			clearWindowOpacityTarget(h.eng)
			h.eng.Close()
		}
		for _, p := range panels {
			p.eng.SetWaker(nil)
			engine.ConfigureThemeHost(p.eng, nil)
			engine.ConfigureBackdropHost(p.eng, nil)
			clearWindowMenuTargets(p.eng)
			clearWindowControlsTargets(p.eng)
			clearWindowOpacityTarget(p.eng)
			p.eng.Close()
		}
		for _, s := range openedSurfaces {
			if cerr := s.Close(); cerr != nil {
				a.setErr(cerr)
			}
		}
		a.drvMu.Lock()
		gpuDrv := a.gpuDrv
		a.gpuDrv = nil
		a.drvMu.Unlock()
		if gpuDrv != nil {
			if cerr := gpuDrv.Close(); cerr != nil {
				a.setErr(cerr)
			}
		} else if a.cfg.Driver != nil {
			if cerr := a.cfg.Driver.Close(); cerr != nil {
				a.setErr(cerr)
			}
		}
		for _, w := range openedWins {
			w.Close()
		}
		for _, t := range openedTrays {
			_ = t.Close()
		}
	}
	defer cleanupAll()

	for _, th := range trays {
		if err := th.open(pApp); err != nil {
			return err
		}
		openedTrays = append(openedTrays, th.Tray())
	}

	for _, wh := range windows {
		win, surf, err := a.openSurfaceWindow(pApp, wh.cfg.WindowOptions, wh.cfg.ctxMenuPref, wh.cfg.appMenuPref, wh.eng, func() bool {
			if wh.closeHides.Load() {
				wh.Hide()
				return false
			}
			return true
		})
		if err != nil {
			return err
		}
		wh.mu.Lock()
		wh.win = win
		wh.mu.Unlock()
		openedWins = append(openedWins, win)
		openedSurfaces = append(openedSurfaces, surf)
	}

	for _, ph := range panels {
		winOpts := platform.WindowOptions{
			Title:                 ph.cfg.title,
			Width:                 ph.cfg.width,
			Height:                ph.cfg.height,
			Resizable:             false,
			Frameless:             true,
			Role:                  platform.WindowRolePanel,
			Hidden:                !ph.cfg.startVisible,
			AlwaysOnTop:           true,
			SkipTaskbar:           true,
			HideOnBlur:            ph.cfg.hideOnBlur,
			Backdrop:              ph.cfg.backdrop,
			ColorSchemePreference: ph.cfg.preference,
			Transparent:           ph.cfg.transparent,
			Opacity:               ph.cfg.opacity,
			MacOS:                 ph.cfg.macos,
			Windows:               ph.cfg.windows,
			Linux:                 ph.cfg.linux,
		}
		win, surf, err := a.openSurfaceWindow(pApp, winOpts, ContextMenuAuto, AppMenuAuto, ph.eng, nil)
		if err != nil {
			return err
		}
		ph.mu.Lock()
		ph.win = win
		ph.mu.Unlock()
		ph.eng.Document().AddEventListener(event.EventVisibilityChange, func(ev event.Event) {
			ve, ok := ev.(*event.VisibilityEvent)
			if !ok {
				return
			}
			if !ve.Visible {
				ph.mu.Lock()
				explicit := ph.explicitHide
				ph.explicitHide = false
				if !explicit {
					ph.lastBlurHide = time.Now()
				}
				w := ph.win
				ph.mu.Unlock()
				if pt, ok := w.(platform.PanelTarget); ok && pt != nil && pt.Visible() {
					pt.Hide()
				}
			}
		})
		if pt, ok := win.(platform.PanelTarget); ok {
			pt.SetPinned(ph.pinned.Load())
		}
		if ph.cfg.autoHeight {
			ph.eng.OnBeforePresent(ph.syncAutoHeight)
			if ph.cfg.startVisible {
				ph.syncAutoHeight()
			}
		}
		if len(trays) == 1 && ph.eng.Tray() == nil {
			ph.eng.SetTray(trays[0].Tray())
		}
		openedWins = append(openedWins, win)
		openedSurfaces = append(openedSurfaces, surf)
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
		case <-a.quitReq:
		case <-done:
			return
		}
		pApp.Quit()
	}()

	runErr := pApp.Run()
	a.mu.Lock()
	combined := errors.Join(runErr, a.runErr)
	a.mu.Unlock()
	return combined
}

func (a *App) openSurfaceWindow(
	pApp platform.App,
	winOpts platform.WindowOptions,
	ctxPref ContextMenuPreference,
	appMenuPref AppMenuPreference,
	eng *Engine,
	onCloseReq func() bool,
) (platform.Window, Surface, error) {
	if winOpts.AppMenu != nil {
		wrapped := wrapMenuCallbacks(eng, *winOpts.AppMenu)
		winOpts.AppMenu = &wrapped
	}

	var win platform.Window
	var imeTarget platform.IMETarget
	var hasIME bool
	var frameSync platform.FrameSyncTarget
	var lastIMERect geom.Rect
	var lastIMEActive bool
	var lastCtrlMaximized bool
	var lastCtrlInset geom.Edges

	handler := platform.Handler{
		OnInput: eng.HandleInput,
		OnResize: func(w, ht, scale float32) {
			eng.Resize(w, ht, scale)
			trackWindowControlsChange(win, eng, &lastCtrlMaximized, &lastCtrlInset)
		},
		OnVisibilityChange: eng.SetVisible,
		OnCloseRequested:   onCloseReq,
		OnFocusChange: func(focused bool) {
			if focused {
				a.pAppMu.Lock()
				popup := a.popup
				a.pAppMu.Unlock()
				if popup != nil {
					popup.closeIfParent(eng)
				}
				eng.CloseContextMenu()
			} else {
				eng.CloseContextMenu()
				a.pAppMu.Lock()
				popup := a.popup
				a.pAppMu.Unlock()
				if popup != nil {
					popup.closeNonActivatingIfParent(eng)
				}
			}
		},
		OnFrame: func() {
			if eng.IsClosed() {
				if frameSync != nil {
					frameSync.EndFrame(false)
				}
				if win != nil {
					win.Close()
				}
				return
			}
			before := engine.PresentCount(eng)
			eng.StepFrame()
			if frameSync != nil {
				frameSync.EndFrame(engine.PresentCount(eng) != before)
			}
			if err := eng.Err(); err != nil {
				a.setErr(err)
				a.Quit()
				return
			}
			if win != nil {
				win.SetCursor(eng.HoveredCursor())
				if hasIME {
					rect, active := eng.IMECaretRect()
					if active != lastIMEActive || (active && rect != lastIMERect) {
						lastIMERect, lastIMEActive = rect, active
						imeTarget.SetIMECaretRect(rect, active)
					}
				}
			}
		},
	}

	var err error
	win, err = pApp.OpenWindow(winOpts, handler)
	if err != nil {
		return nil, nil, err
	}
	imeTarget, hasIME = win.(platform.IMETarget)
	frameSync, _ = win.(platform.FrameSyncTarget)

	drv, surf, err := a.openSurface(win)
	if err != nil {
		win.Close()
		return nil, nil, err
	}
	eng.Bind(drv, surf)

	w, ht, scale := win.Size()
	eng.SetWaker(win.Wake)
	syncWindowTheme(win, eng, surf, winOpts.Transparent)
	wireWindowOpacityTarget(win, eng, winOpts.Opacity)
	eng.Resize(w, ht, scale)
	a.wireSurfaceMenuTargets(win, eng, ctxPref, appMenuPref)
	wireWindowControlsTargets(win, eng, winOpts.TitleBarStyle, onCloseReq)
	if ctrl, ok := win.(platform.WindowControlsTarget); ok {
		lastCtrlMaximized = ctrl.Maximized()
		lastCtrlInset = ctrl.SafeInset()
	}
	return win, surf, nil
}

func (a *App) wireSurfaceMenuTargets(win platform.Window, eng *Engine, ctxPref ContextMenuPreference, appMenuPref AppMenuPreference) {
	wireWindowMenuTargets(win, eng, ctxPref, appMenuPref)
	a.pAppMu.Lock()
	popup := a.popup
	a.pAppMu.Unlock()
	if popup == nil {
		unregisterFloatingDropdown(eng.Document())
		return
	}

	caps := eng.Caps()
	hasScreenCoords := caps.Has(platform.CapScreenCoords)
	hasChildPopup := caps.Has(platform.CapChildPopups)
	hasNativeCtx := caps.Has(platform.CapContextMenu)
	canFloat := hasScreenCoords || hasChildPopup

	if canFloat {
		registerFloatingDropdown(
			eng.Document(),
			func(m menu.Menu, x, y float32, onDismiss func()) bool {
				return popup.show(win, eng, m, x, y, onDismiss)
			},
			popup.closeAll,
		)
	} else {
		unregisterFloatingDropdown(eng.Document())
	}

	if (ctxPref == ContextMenuCustom || !hasNativeCtx) && canFloat {
		engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
			h.OnContextMenu = func(m menu.Menu, x, y float32) bool {
				return popup.show(win, eng, m, x, y, nil)
			}
		})
	}
}

// WindowHandle controls a window registered with [App.AddWindow].
type WindowHandle struct {
	app        *App
	cfg        windowConfig
	eng        *Engine
	closeHides atomic.Bool

	mu  sync.Mutex
	win platform.Window
}

// Engine returns the window's [Engine].
func (w *WindowHandle) Engine() *Engine {
	return w.eng
}

// Show displays the window.
func (w *WindowHandle) Show() {
	w.eng.SetVisible(true)
	w.mu.Lock()
	win := w.win
	w.mu.Unlock()
	if pt, ok := win.(platform.PanelTarget); ok && pt != nil {
		pt.Show()
	}
}

// Hide hides the window without destroying it.
func (w *WindowHandle) Hide() {
	w.mu.Lock()
	win := w.win
	w.mu.Unlock()
	if pt, ok := win.(platform.PanelTarget); ok && pt != nil {
		pt.Hide()
	}
	w.eng.SetVisible(false)
}

// Close closes the window and its engine.
func (w *WindowHandle) Close() {
	w.mu.Lock()
	win := w.win
	w.mu.Unlock()
	if win != nil {
		win.Close()
	}
	w.eng.Close()
}

// SetAppMenu replaces the window's application menu.
func (w *WindowHandle) SetAppMenu(m menu.Menu) {
	w.eng.SetAppMenu(m)
}

// SetAppMenuPreference updates how the window presents its registered AppMenu
// at runtime. [AppMenuCustom] clears the OS global menu bar (macOS NSMenu, KDE
// Global Menu) while keeping the registered menu and its compiled keyboard
// shortcuts active for in-window rendering via [MenuBar] or [MenuButton].
func (w *WindowHandle) SetAppMenuPreference(p AppMenuPreference) {
	w.mu.Lock()
	w.cfg.appMenuPref = p
	w.mu.Unlock()
	SetAppMenuPreference(w.eng, p)
}

// AppMenuPreference returns the window's configured [AppMenuPreference].
func (w *WindowHandle) AppMenuPreference() AppMenuPreference {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.cfg.appMenuPref
}

// AppMenuHosted reports whether an external OS shell (such as macOS global
// NSMenu or KDE Global Menu) is hosting the window's application menu. Before
// the window opens, it returns true on macOS and false elsewhere.
func (w *WindowHandle) AppMenuHosted() bool {
	w.mu.Lock()
	win := w.win
	w.mu.Unlock()
	if win != nil {
		if target, ok := win.(platform.AppMenuTarget); ok {
			return target.HasAppMenuHost()
		}
		return false
	}
	if engine.AppMenuHosted(w.eng) {
		return true
	}
	return w.app.traits().AppMenuHostedByOS
}

// ContextMenuPreference returns the window's configured [ContextMenuPreference].
func (w *WindowHandle) ContextMenuPreference() ContextMenuPreference {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.cfg.ctxMenuPref
}

// SetContextMenuPreference updates the window's preference for presenting
// ephemeral context menus at runtime without affecting AppMenu hosting.
func (w *WindowHandle) SetContextMenuPreference(p ContextMenuPreference) {
	w.mu.Lock()
	w.cfg.ctxMenuPref = p
	win := w.win
	w.mu.Unlock()
	if win == nil {
		return
	}
	w.eng.CloseContextMenu()
	if w.app != nil {
		w.app.pAppMu.Lock()
		popup := w.app.popup
		w.app.pAppMu.Unlock()
		if popup != nil {
			popup.closeAll()
		}
		w.app.wireSurfaceMenuTargets(win, w.eng, p, w.cfg.appMenuPref)
	} else {
		wireWindowMenuTargets(win, w.eng, p, w.cfg.appMenuPref)
	}
}

// ShowContextMenu displays a context menu at logical window coordinates (x, y).
func (w *WindowHandle) ShowContextMenu(m menu.Menu, x, y float32) {
	w.eng.ShowContextMenu(m, x, y)
}

// SetCloseHides configures whether clicking the window's close button hides
// the window instead of closing it.
func (w *WindowHandle) SetCloseHides(v bool) {
	w.closeHides.Store(v)
}

// SetTitleBarStyle switches the window's native chrome between [TitleBarNative]
// and [TitleBarCustom] at runtime, hiding or restoring the native OS titlebar.
// It returns true when the platform applied the change; consumers using
// [UseWindowControls] re-render with the updated custom-titlebar state and
// safe insets.
func (w *WindowHandle) SetTitleBarStyle(s TitleBarStyle) bool {
	w.mu.Lock()
	w.cfg.TitleBarStyle = s
	w.mu.Unlock()
	return engine.SetTitleBarStyle(w.eng, uint8(s))
}

// Theme returns the window's current resolved [Theme].
func (w *WindowHandle) Theme() Theme {
	return w.eng.Theme()
}

// Backdrop returns the window's configured [Backdrop] preference.
func (w *WindowHandle) Backdrop() Backdrop {
	return w.eng.Backdrop()
}

// EffectiveBackdrop returns the window's active native [Backdrop], or
// [BackdropNone] when no translucent backdrop is active.
func (w *WindowHandle) EffectiveBackdrop() Backdrop {
	return w.eng.EffectiveBackdrop()
}

// BackdropActive reports whether a native translucent backdrop is active on the window.
func (w *WindowHandle) BackdropActive() bool {
	return w.eng.BackdropActive()
}

// SetBackdrop switches the window's native backdrop material at runtime (or
// [BackdropNone] for an opaque window) and returns whether a native backdrop is
// active after the change.
func (w *WindowHandle) SetBackdrop(b Backdrop) bool {
	w.mu.Lock()
	w.cfg.Backdrop = b
	w.mu.Unlock()
	return w.eng.SetBackdrop(b)
}

// SetColorSchemePreference updates the window's app-level color-scheme
// override and synchronizes its native chrome.
func (w *WindowHandle) SetColorSchemePreference(pref Preference) {
	w.eng.SetColorSchemePreference(pref)
}

// SetColorSchemePreference updates the app-level color-scheme override across
// every registered window and panel in the application.
func (a *App) SetColorSchemePreference(pref Preference) {
	a.mu.Lock()
	a.cfg.ColorSchemePreference = pref
	wins := append([]*WindowHandle(nil), a.windows...)
	panels := append([]*PanelHandle(nil), a.panels...)
	a.mu.Unlock()
	for _, w := range wins {
		w.eng.SetColorSchemePreference(pref)
	}
	for _, p := range panels {
		p.eng.SetColorSchemePreference(pref)
	}
}

// PanelHandle controls a persistent floating panel registered with
// [App.AddPanel].
type PanelHandle struct {
	app               *App
	cfg               resolvedPanelConfig
	eng               *Engine
	pinned            atomic.Bool
	syncingAutoHeight atomic.Bool

	mu             sync.Mutex
	win            platform.Window
	lastAutoHeight float32
	lastAnchor     geom.Rect
	hasLastAnchor  bool
	explicitHide   bool
	lastBlurHide   time.Time
}

// Engine returns the panel's [Engine].
func (p *PanelHandle) Engine() *Engine {
	return p.eng
}

func (p *PanelHandle) wireEscapeHide() {
	p.eng.Document().AddEventListener(event.EventKeyDown, func(ev event.Event) {
		ke, ok := ev.(*event.KeyEvent)
		if !ok || ke.DefaultPrevented() || !ke.MatchString("escape") {
			return
		}
		if !p.pinned.Load() {
			p.Hide()
			ke.PreventDefault()
		}
	})
}

// Theme returns the panel's current resolved [Theme].
func (p *PanelHandle) Theme() Theme {
	return p.eng.Theme()
}

// Backdrop returns the panel's configured [Backdrop] preference.
func (p *PanelHandle) Backdrop() Backdrop {
	return p.eng.Backdrop()
}

// EffectiveBackdrop returns the panel's active native [Backdrop], or
// [BackdropNone] when no translucent backdrop is active.
func (p *PanelHandle) EffectiveBackdrop() Backdrop {
	return p.eng.EffectiveBackdrop()
}

// BackdropActive reports whether a native translucent backdrop is active on the panel.
func (p *PanelHandle) BackdropActive() bool {
	return p.eng.BackdropActive()
}

// SetBackdrop switches the panel's native backdrop material at runtime (or
// [BackdropNone] for an opaque panel) and returns whether a native backdrop is
// active after the change.
func (p *PanelHandle) SetBackdrop(b Backdrop) bool {
	p.mu.Lock()
	p.cfg.backdrop = b
	p.mu.Unlock()
	return p.eng.SetBackdrop(b)
}

// SetColorSchemePreference updates the panel's app-level color-scheme override
// and synchronizes its native chrome/backdrop tint.
func (p *PanelHandle) SetColorSchemePreference(pref Preference) {
	p.eng.SetColorSchemePreference(pref)
}

func (p *PanelHandle) syncAutoHeight() {
	if !p.cfg.autoHeight {
		return
	}
	if !p.syncingAutoHeight.CompareAndSwap(false, true) {
		return
	}
	defer p.syncingAutoHeight.Store(false)

	measured := engine.MeasureContentHeight(p.eng, p.cfg.width)
	clamped := max(p.cfg.minHeight, measured)
	if p.cfg.maxHeight > 0 {
		clamped = min(clamped, p.cfg.maxHeight)
	}
	rounded := float32(math.Round(float64(clamped)))
	if rounded <= 0 {
		return
	}
	p.mu.Lock()
	changed := rounded != p.lastAutoHeight
	if changed {
		p.lastAutoHeight = rounded
	}
	win := p.win
	p.mu.Unlock()
	if changed {
		if pt, ok := win.(platform.PanelTarget); ok && pt != nil {
			pt.SetSize(p.cfg.width, rounded)
		}
		p.eng.Resize(p.cfg.width, rounded, p.eng.ScaleFactor())
	}
}

// Visible reports whether the panel is currently visible.
func (p *PanelHandle) Visible() bool {
	p.mu.Lock()
	win := p.win
	p.mu.Unlock()
	if pt, ok := win.(platform.PanelTarget); ok && pt != nil {
		return pt.Visible()
	}
	return p.eng.Visible()
}

type trayAnchorProvider interface {
	AnchorRect() (geom.Rect, bool)
}

// Show shows the panel, querying the bound tray icon's live screen anchor when
// supported, falling back to the last known tray anchor or the platform's
// default tray-panel corner.
func (p *PanelHandle) Show() {
	p.eng.SetVisible(true)
	p.syncAutoHeight()
	var liveAnchor geom.Rect
	var hasLive bool
	if tr := p.eng.Tray(); tr != nil {
		if ap, ok := tr.(trayAnchorProvider); ok {
			liveAnchor, hasLive = ap.AnchorRect()
		}
	}
	p.mu.Lock()
	if hasLive {
		p.lastAnchor = liveAnchor
		p.hasLastAnchor = true
	}
	win := p.win
	anchor := p.lastAnchor
	hasAnchor := p.hasLastAnchor
	p.mu.Unlock()
	if pt, ok := win.(platform.PanelTarget); ok && pt != nil {
		pt.ShowAnchored(anchor, hasAnchor)
	}
}

// Hide hides the panel and pauses rendering.
func (p *PanelHandle) Hide() {
	p.mu.Lock()
	p.explicitHide = true
	win := p.win
	p.mu.Unlock()
	if pt, ok := win.(platform.PanelTarget); ok && pt != nil {
		pt.Hide()
	}
	p.eng.SetVisible(false)
}

func (p *PanelHandle) recentlyHiddenByBlur() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.lastBlurHide.IsZero() {
		return false
	}
	return time.Since(p.lastBlurHide) < 250*time.Millisecond
}

// Toggle toggles panel visibility.
func (p *PanelHandle) Toggle() {
	if p.Visible() {
		p.Hide()
	} else {
		p.Show()
	}
}

// ShowAnchored shows the panel positioned relative to anchor when hasAnchor is true.
func (p *PanelHandle) ShowAnchored(anchor geom.Rect, hasAnchor bool) {
	p.eng.SetVisible(true)
	p.syncAutoHeight()
	p.mu.Lock()
	if hasAnchor {
		p.lastAnchor = anchor
		p.hasLastAnchor = true
	}
	win := p.win
	p.mu.Unlock()
	if pt, ok := win.(platform.PanelTarget); ok && pt != nil {
		pt.ShowAnchored(anchor, hasAnchor)
	}
}

// SetPinned controls whether the panel stays open across blur and Escape.
func (p *PanelHandle) SetPinned(v bool) {
	p.pinned.Store(v)
	p.mu.Lock()
	win := p.win
	p.mu.Unlock()
	if pt, ok := win.(platform.PanelTarget); ok && pt != nil {
		pt.SetPinned(v)
	}
}

// TrayHandle manages a system tray item registered with [App.AddTray].
type TrayHandle struct {
	app           *App
	mu            sync.Mutex
	tray          tray.Tray
	exposedTray   tray.Tray
	customBackend bool
	boundPanel    *PanelHandle
	onClick       func(tray.ClickEvent)
	icon          tray.Icon
	hasIcon       bool
	title         string
	hasTitle      bool
	tooltip       string
	hasTooltip    bool
	menu          menu.Menu
	hasMenu       bool
}

type customMenuTray struct {
	tray.Tray
	th *TrayHandle
}

func (c *customMenuTray) SetMenu(m menu.Menu) {
	c.th.SetMenu(m)
}

func (th *TrayHandle) useCustomTrayMenu() bool {
	return th.app != nil && th.app.traits().RendersTrayMenusInApp && th.app.cfg.Platform == nil && !th.customBackend
}

func (th *TrayHandle) open(pApp platform.App) error {
	th.mu.Lock()
	t := th.tray
	th.mu.Unlock()

	if t == nil {
		var err error
		t, err = pApp.OpenTray()
		if err != nil {
			return err
		}
		th.mu.Lock()
		th.tray = t
		th.mu.Unlock()
	}

	exposed := t
	if th.useCustomTrayMenu() {
		exposed = &customMenuTray{Tray: t, th: th}
	}
	th.mu.Lock()
	th.exposedTray = exposed
	hasIcon, icon := th.hasIcon, th.icon
	hasTitle, title := th.hasTitle, th.title
	hasTooltip, tooltip := th.hasTooltip, th.tooltip
	hasMenu, m := th.hasMenu, th.menu.Clone()
	panel := th.boundPanel
	th.mu.Unlock()

	if hasIcon {
		t.SetIcon(icon)
	}
	if hasTitle {
		t.SetTitle(title)
	}
	if hasTooltip {
		t.SetTooltip(tooltip)
	}
	if hasMenu && !th.useCustomTrayMenu() {
		t.SetMenu(th.wrapTrayMenu(m))
	}
	t.OnClick(th.dispatchClick)

	if panel != nil && panel.eng.Tray() == nil {
		panel.eng.SetTray(exposed)
	}
	return nil
}

func (th *TrayHandle) wrapTrayMenu(m menu.Menu) menu.Menu {
	th.mu.Lock()
	panel := th.boundPanel
	th.mu.Unlock()
	if panel != nil {
		return wrapMenuCallbacks(panel.eng, m)
	}
	return m.Clone()
}

func (th *TrayHandle) trayMenuHostEngine() *Engine {
	th.mu.Lock()
	panel := th.boundPanel
	th.mu.Unlock()
	if panel != nil {
		return panel.eng
	}
	if th.app != nil {
		th.app.mu.Lock()
		defer th.app.mu.Unlock()
		if len(th.app.windows) > 0 {
			return th.app.windows[0].eng
		}
	}
	return nil
}

func (th *TrayHandle) dispatchClick(ev tray.ClickEvent) {
	th.mu.Lock()
	panel := th.boundPanel
	onClick := th.onClick
	hasMenu := th.hasMenu
	m := th.menu.Clone()
	th.mu.Unlock()

	if th.useCustomTrayMenu() && hasMenu && (ev.Button == tray.ButtonRight || (panel == nil && ev.Button == tray.ButtonLeft)) {
		if panel != nil && panel.Visible() && !panel.pinned.Load() {
			panel.Hide()
		}
		th.app.pAppMu.Lock()
		popup := th.app.popup
		th.app.pAppMu.Unlock()
		if popup != nil {
			popup.showTrayMenu(th.trayMenuHostEngine(), th.wrapTrayMenu(m), ev.Anchor, ev.HasAnchor)
			return
		}
	}

	if panel != nil {
		switch ev.Button {
		case tray.ButtonLeft:
			if panel.Visible() {
				panel.Hide()
			} else if !panel.recentlyHiddenByBlur() {
				panel.ShowAnchored(ev.Anchor, ev.HasAnchor)
			}
			return
		case tray.ButtonRight:
			if hasMenu {
				if panel.Visible() && !panel.pinned.Load() {
					panel.Hide()
				}
				return
			}
		}
	}
	if onClick != nil {
		onClick(ev)
	}
}

// Tray returns the underlying [tray.Tray], or nil before [App.Run] opens it.
func (th *TrayHandle) Tray() tray.Tray {
	th.mu.Lock()
	defer th.mu.Unlock()
	if th.exposedTray != nil {
		return th.exposedTray
	}
	return th.tray
}

// SetIcon updates the tray icon.
func (th *TrayHandle) SetIcon(ic tray.Icon) {
	th.mu.Lock()
	th.icon = ic
	th.hasIcon = true
	t := th.tray
	th.mu.Unlock()
	if t != nil {
		t.SetIcon(ic)
	}
}

// SetTitle updates the tray title.
func (th *TrayHandle) SetTitle(title string) {
	th.mu.Lock()
	th.title = title
	th.hasTitle = true
	t := th.tray
	th.mu.Unlock()
	if t != nil {
		t.SetTitle(title)
	}
}

// SetTooltip updates the tray tooltip.
func (th *TrayHandle) SetTooltip(tip string) {
	th.mu.Lock()
	th.tooltip = tip
	th.hasTooltip = true
	t := th.tray
	th.mu.Unlock()
	if t != nil {
		t.SetTooltip(tip)
	}
}

// SetMenu updates the tray's context menu.
func (th *TrayHandle) SetMenu(m menu.Menu) {
	cloned := m.Clone()
	th.mu.Lock()
	th.menu = cloned
	th.hasMenu = !cloned.IsEmpty()
	t := th.tray
	th.mu.Unlock()
	if t != nil && !th.useCustomTrayMenu() {
		t.SetMenu(th.wrapTrayMenu(cloned))
	}
}

// OnClick sets the click callback for the tray item.
func (th *TrayHandle) OnClick(fn func(tray.ClickEvent)) {
	th.mu.Lock()
	th.onClick = fn
	t := th.tray
	th.mu.Unlock()
	if t != nil {
		t.OnClick(th.dispatchClick)
	}
}

// BindPanel binds p so left-clicking the tray toggles p anchored to the click
// anchor, and right-clicking shows the tray's menu if set or forwards to the
// user click handler.
func (th *TrayHandle) BindPanel(p *PanelHandle) {
	th.mu.Lock()
	th.boundPanel = p
	t := th.tray
	exposed := th.exposedTray
	th.mu.Unlock()
	if exposed == nil {
		exposed = t
	}
	if t != nil {
		t.OnClick(th.dispatchClick)
		if p != nil && p.eng.Tray() == nil {
			p.eng.SetTray(exposed)
		}
	}
}
