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
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
	"github.com/masterkeysrd/kite/internal/gpu"
	"github.com/masterkeysrd/kite/platform/clipboard"
)

// App coordinates multiple native windows, floating tray panels, and system
// tray items on one shared OS event loop. It is the only way to run a GFX
// application: [Run] and [RunTray] are thin wrappers over it.
type App struct {
	cfg     AppConfig
	host    *host.Host
	backend *host.Backend
	mu      sync.Mutex
	fonts   *FontRegistry
	atlas   *gpu.Atlas
	windows []*WindowHandle
	panels  []*PanelHandle
	trays   []*TrayHandle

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

// clipboard returns the app's clipboard, defaulting to the OS clipboard.
func (a *App) clipboard() Clipboard {
	if a.cfg.Clipboard != nil {
		return a.cfg.Clipboard
	}
	return clipboard.New()
}

// sharedAtlas returns the single *gpu.Atlas shared across windows, panels,
// and floating popups when using a shared GPU driver.
func (a *App) sharedAtlas() *gpu.Atlas {
	if a.backend != nil && a.backend.OpenSurface != nil && a.backend.Driver == nil {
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

// NewApp constructs a multi-surface application. It validates cfg against the
// KITE_* environment and the platform, and returns an error for an invalid
// explicit setting before any window exists. Nothing opens until [App.Run].
func NewApp(cfg AppConfig) (*App, error) {
	h, err := openHost(cfg, nil)
	if err != nil {
		return nil, err
	}
	return newApp(cfg, h), nil
}

// NewAppOnBackend constructs an [App] whose windows, panels and trays come
// from b instead of the operating system. It exists for test backends and is
// used by [gfxtest]; applications use [NewApp]. host.Backend lives in an
// internal package, so only code inside this module can build one; it is the
// single typed entry through which test platforms reach the app.
func NewAppOnBackend(cfg AppConfig, b *host.Backend) (*App, error) {
	h, err := openHost(cfg, b)
	if err != nil {
		return nil, err
	}
	return newApp(cfg, h), nil
}

func newApp(cfg AppConfig, h *host.Host) *App {
	return &App{
		cfg:     cfg,
		host:    h,
		backend: h.Backend(),
		quitReq: make(chan struct{}),
	}
}

// traits returns the app's resolved platform conventions, falling back to the
// running environment's defaults for zero-valued apps.
func (a *App) traits() platform.Traits {
	if a == nil || a.host == nil || a.host.Traits().ShortcutOS == "" {
		return defaultTraits()
	}
	return a.host.Traits()
}

// defaultTraits returns the running environment's platform conventions. It is
// the single place gfx asks host for them, so internal/gfx/engine never links
// native backends.
func defaultTraits() platform.Traits {
	return host.DefaultTraits()
}

// AddWindow registers a top-level window on the application and creates its
// [Engine] immediately so UI trees can be mounted before [App.Run].
func (a *App) AddWindow(cfg WindowConfig) *WindowHandle {
	spec := cfg.spec()
	spec.inheritPreference(a.cfg.ColorSchemePreference)
	engOpts := engine.Options{
		Width:                 spec.width,
		Height:                spec.height,
		ScaleFactor:           1,
		ClearColor:            cfg.ClearColor,
		Backdrop:              spec.backdrop,
		ColorSchemePreference: spec.colorSchemePreference,
		Fonts:                 a.sharedFonts(),
		Atlas:                 a.sharedAtlas(),
		Clipboard:             a.clipboard(),
		Hidden:                spec.hidden,
		Traits:                a.traits(),
	}
	if spec.appMenu != nil {
		engOpts.AppMenu = spec.appMenu.Clone()
	}
	eng := engine.New(nil, nil, engOpts)
	AttachContextMenuFallback(eng)

	h := &WindowHandle{
		app: a,
		cfg: windowConfig{
			WindowOptions: spec.options(),
			ctxMenuPref:   cfg.ContextMenuPreference,
			appMenuPref:   cfg.AppMenuPreference,
		},
		eng: eng,
	}
	a.mu.Lock()
	a.windows = append(a.windows, h)
	a.mu.Unlock()
	return h
}

// AddPanel registers a persistent floating tray panel on the application and
// creates its [Engine] immediately. Panels are frameless, always-on-top,
// skip-taskbar, and hidden until shown unless [PanelConfig.StartVisible] is
// set.
func (a *App) AddPanel(cfg PanelConfig) *PanelHandle {
	resolved := resolvePanelConfig(cfg)
	resolved.spec.inheritPreference(a.cfg.ColorSchemePreference)
	engOpts := engine.Options{
		Width:                 resolved.spec.width,
		Height:                resolved.spec.height,
		ScaleFactor:           1,
		ClearColor:            cfg.ClearColor,
		Backdrop:              resolved.spec.backdrop,
		ColorSchemePreference: resolved.spec.colorSchemePreference,
		Fonts:                 a.sharedFonts(),
		Atlas:                 a.sharedAtlas(),
		Clipboard:             a.clipboard(),
		Hidden:                resolved.spec.hidden,
		Traits:                a.traits(),
	}
	eng := engine.New(nil, nil, engOpts)
	return a.attachPanelEngine(eng, resolved)
}

func (a *App) attachPanelEngine(eng *Engine, cfg panelConfig) *PanelHandle {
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

// AddTray registers a system tray item on the application. On js/wasm the
// item is backed by an in-memory tray.
func (a *App) AddTray(cfg TrayConfig) *TrayHandle {
	th := &TrayHandle{
		app:        a,
		hasMenu:    !cfg.Menu.IsEmpty(),
		onClick:    cfg.OnClick,
		icon:       cfg.Icon,
		hasIcon:    !cfg.Icon.IsZero(),
		title:      cfg.Title,
		hasTitle:   cfg.Title != "",
		tooltip:    cfg.Tooltip,
		hasTooltip: cfg.Tooltip != "",
		menu:       cfg.Menu.Clone(),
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
	if b := a.backend; b != nil {
		drv := b.Driver
		if drv == nil {
			drv = gpu.NopDriver{}
		}
		if b.OpenSurface == nil {
			return drv, gpu.NopSurface{}, nil
		}
		surf, err := b.OpenSurface(win)
		if err != nil {
			return nil, nil, err
		}
		if surf == nil {
			surf = gpu.NopSurface{}
		}
		return drv, surf, nil
	}
	a.drvMu.Lock()
	defer a.drvMu.Unlock()
	if a.gpuDrv == nil {
		drv, err := newDriver(win, rendererSettingsOf(a.host))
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
	if !a.running.CompareAndSwap(false, true) {
		return errors.New("gfx: app is already running or has run")
	}

	if a.backend == nil {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
	}

	pApp, err := a.host.OpenApp(platform.AppOptions{Accessory: a.cfg.Accessory})
	if err != nil {
		return err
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
		} else if a.backend != nil && a.backend.Driver != nil {
			if cerr := a.backend.Driver.Close(); cerr != nil {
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
		winOpts := ph.cfg.spec.options()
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
			if !ph.cfg.spec.hidden {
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
	wireWindowOpacityTarget(win, eng)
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

// SetTitle changes the window title.
func (w *WindowHandle) SetTitle(title string) {
	w.mu.Lock()
	w.cfg.Title = title
	win := w.win
	w.mu.Unlock()
	if win != nil {
		win.SetTitle(title)
	}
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
//
// An unknown style is ignored and recorded as a warning (see
// [App.ResolvedConfig]); the call then returns false.
func (w *WindowHandle) SetTitleBarStyle(s TitleBarStyle) bool {
	spec := w.liveSpec()
	spec.TitleBarStyle = s
	res, ok := w.app.resolveLive("TitleBarStyle", spec)
	if !ok {
		return false
	}
	w.mu.Lock()
	w.cfg.TitleBarStyle = res.TitleBarStyle
	w.mu.Unlock()
	return engine.SetTitleBarStyle(w.eng, uint8(res.TitleBarStyle))
}

// liveSpec returns the window's current settings for [host.Host.ResolveLive].
func (w *WindowHandle) liveSpec() host.SurfaceSpec {
	w.mu.Lock()
	spec := host.SpecFromOptions(w.cfg.WindowOptions)
	w.mu.Unlock()
	spec.Opacity = engine.Opacity(w.eng)
	return spec
}

func (w *WindowHandle) applyColorSchemePreference(pref Preference) {
	w.mu.Lock()
	w.cfg.ColorSchemePreference = pref
	w.mu.Unlock()
	w.eng.SetColorSchemePreference(pref)
}

// resolveLive sends a live change through the host so it gets the same
// checks and fallbacks as creation-time settings. It reports false when the
// change was invalid and must be ignored.
func (a *App) resolveLive(field string, spec host.SurfaceSpec) (host.SurfaceSpec, bool) {
	if a == nil || a.host == nil {
		return spec, true
	}
	return a.host.ResolveLive(field, spec)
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
//
// The change goes through the same validation and fallbacks as
// [WindowConfig.Backdrop]: where the backend has no backdrop support the
// window stays opaque and a warning is recorded (see [App.ResolvedConfig]),
// and an unknown value is ignored with a warning.
func (w *WindowHandle) SetBackdrop(b Backdrop) bool {
	spec := w.liveSpec()
	spec.Backdrop = b
	res, ok := w.app.resolveLive("Backdrop", spec)
	if !ok {
		return w.eng.BackdropActive()
	}
	w.mu.Lock()
	w.cfg.Backdrop = res.Backdrop
	w.mu.Unlock()
	return w.eng.SetBackdrop(res.Backdrop)
}

// SetColorSchemePreference updates the window's app-level color-scheme
// override and synchronizes its native chrome. An unknown preference is
// ignored and recorded as a warning.
func (w *WindowHandle) SetColorSchemePreference(pref Preference) {
	spec := w.liveSpec()
	spec.ColorSchemePreference = pref
	if res, ok := w.app.resolveLive("ColorSchemePreference", spec); ok {
		w.applyColorSchemePreference(res.ColorSchemePreference)
	}
}

// SetColorSchemePreference updates the app-level color-scheme override across
// every registered window and panel in the application. An unknown preference
// is ignored and recorded as a warning.
func (a *App) SetColorSchemePreference(pref Preference) {
	spec := host.SurfaceSpec{ColorSchemePreference: pref}
	res, ok := a.resolveLive("ColorSchemePreference", spec)
	if !ok {
		return
	}
	pref = res.ColorSchemePreference
	a.mu.Lock()
	a.cfg.ColorSchemePreference = pref
	wins := append([]*WindowHandle(nil), a.windows...)
	panels := append([]*PanelHandle(nil), a.panels...)
	a.mu.Unlock()
	for _, w := range wins {
		w.applyColorSchemePreference(pref)
	}
	for _, p := range panels {
		p.applyColorSchemePreference(pref)
	}
}

// PanelHandle controls a persistent floating panel registered with
// [App.AddPanel].
type PanelHandle struct {
	app               *App
	cfg               panelConfig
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
//
// The change goes through the same validation and fallbacks as
// [PanelConfig.Backdrop]: where the backend has no backdrop support the panel
// stays opaque and a warning is recorded (see [App.ResolvedConfig]), and an
// unknown value is ignored with a warning.
func (p *PanelHandle) SetBackdrop(b Backdrop) bool {
	spec := p.liveSpec()
	spec.Backdrop = b
	res, ok := p.app.resolveLive("Backdrop", spec)
	if !ok {
		return p.eng.BackdropActive()
	}
	p.mu.Lock()
	p.cfg.spec.backdrop = res.Backdrop
	p.mu.Unlock()
	return p.eng.SetBackdrop(res.Backdrop)
}

// SetColorSchemePreference updates the panel's app-level color-scheme override
// and synchronizes its native chrome/backdrop tint. An unknown preference is
// ignored and recorded as a warning.
func (p *PanelHandle) SetColorSchemePreference(pref Preference) {
	spec := p.liveSpec()
	spec.ColorSchemePreference = pref
	if res, ok := p.app.resolveLive("ColorSchemePreference", spec); ok {
		p.applyColorSchemePreference(res.ColorSchemePreference)
	}
}

// liveSpec returns the panel's current settings for [host.Host.ResolveLive].
func (p *PanelHandle) liveSpec() host.SurfaceSpec {
	p.mu.Lock()
	spec := host.SpecFromOptions(p.cfg.spec.options())
	p.mu.Unlock()
	spec.Opacity = engine.Opacity(p.eng)
	return spec
}

func (p *PanelHandle) applyColorSchemePreference(pref Preference) {
	p.mu.Lock()
	p.cfg.spec.colorSchemePreference = pref
	p.mu.Unlock()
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

	measured := engine.MeasureContentHeight(p.eng, p.cfg.spec.width)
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
			pt.SetSize(p.cfg.spec.width, rounded)
		}
		p.eng.Resize(p.cfg.spec.width, rounded, p.eng.ScaleFactor())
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
	app         *App
	mu          sync.Mutex
	tray        tray.Tray
	exposedTray tray.Tray
	boundPanel  *PanelHandle
	onClick     func(tray.ClickEvent)
	icon        tray.Icon
	hasIcon     bool
	title       string
	hasTitle    bool
	tooltip     string
	hasTooltip  bool
	menu        menu.Menu
	hasMenu     bool
}

type customMenuTray struct {
	tray.Tray
	th *TrayHandle
}

func (c *customMenuTray) SetMenu(m menu.Menu) {
	c.th.SetMenu(m)
}

func (th *TrayHandle) useCustomTrayMenu() bool {
	return th.app != nil && th.app.traits().RendersTrayMenusInApp && th.app.backend == nil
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
