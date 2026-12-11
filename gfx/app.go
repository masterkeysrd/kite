package gfx

import (
	"context"
	"errors"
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
	"github.com/masterkeysrd/kite/internal/gfx/shell"
	popupmenu "github.com/masterkeysrd/kite/internal/gfx/shell/popup"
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
	gpuDrv   host.SurfaceDriver
	popup    *popupmenu.Host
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

// Run opens one window described by cfg and blocks until ctx is cancelled, the
// window closes, or an error occurs. It is a thin wrapper over [NewApp],
// [App.AddWindow] and [App.Run]; use those directly to run several surfaces.
//
// mount is called once, before the window opens, with the window's handle so
// the caller can mount a UI tree: for an imperative tree call
// h.Engine().Mount, for a Kitex tree call [CreateRoot] with h.Engine(). A nil
// mount opens an empty window. On macOS, call Run on the main OS thread.
func Run(ctx context.Context, cfg WindowConfig, mount func(*WindowHandle)) error {
	app, err := NewApp(AppConfig{})
	if err != nil {
		return err
	}
	h := app.AddWindow(cfg)
	if mount != nil {
		mount(h)
	}
	return app.Run(ctx)
}

// RunTray runs a tray-panel-only application: an accessory [App] with one
// system tray item from tray and one floating panel from panel. A left click on
// the tray toggles the panel, anchored to the tray icon. It blocks until ctx is
// cancelled, the panel's engine stops, [PanelHandle.Engine] closes, or an error
// occurs.
//
// mount is called once, before the app runs, with the panel's handle so the
// caller can mount a UI tree (see [Run]). A nil mount opens an empty panel.
func RunTray(
	ctx context.Context,
	tray TrayConfig,
	panel PanelConfig,
	mount func(*PanelHandle),
) error {
	app, err := NewApp(AppConfig{Accessory: true})
	if err != nil {
		return err
	}
	return runTrayOn(ctx, app, tray, panel, mount)
}

func runTrayOn(
	ctx context.Context,
	app *App,
	tray TrayConfig,
	panel PanelConfig,
	mount func(*PanelHandle),
) error {
	if app == nil {
		return errors.New("gfx: nil app")
	}
	p := app.AddPanel(panel)
	th := app.AddTray(tray)
	th.BindPanel(p)
	if mount != nil {
		mount(p)
	}

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-p.Engine().Stopping():
			app.Quit()
		case <-done:
		}
	}()
	return app.Run(ctx)
}

// popupServices gives the popup menu host access to the shared resources of
// the app that owns it.
type popupServices struct{ app *App }

var _ popupmenu.Services = popupServices{}

func (s popupServices) Traits() platform.Traits { return s.app.traits() }

func (s popupServices) Fonts() *FontRegistry { return s.app.sharedFonts() }

func (s popupServices) Atlas() *gpu.Atlas { return s.app.sharedAtlas() }

func (s popupServices) OpenSurface(win platform.Window) (Driver, Surface, error) {
	return s.app.openSurface(win)
}

func (s popupServices) SyncTheme(win platform.Window, eng *Engine, surf Surface) {
	syncWindowTheme(win, eng, surf, false)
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

	s := newSurface(
		a, eng, spec.options(), cfg.AppMenuConfig.Presentation, cfg.ContextMenu.Presentation,
		cfg.TitleBar.Controls,
	)
	s.maxW, s.maxH = spec.maxWidth, spec.maxHeight
	s.last = s.State()
	h := &WindowHandle{surface: s, defaultClose: cfg.CloseAction}
	s.window = h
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

	s := newSurface(a, eng, cfg.spec.options(), PresentAuto, PresentAuto, PresentAuto)
	p := &PanelHandle{surface: s, cfg: cfg}
	s.panel = p
	p.pinned.Store(cfg.pinned)
	s.last = s.State()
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
		drv, err := host.NewDriver(win, host.DriverSettingsOf(a.host))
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
	a.popup = popupmenu.New(popupServices{a}, pApp)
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
			popup.Cleanup()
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
		win, surf, err := a.openSurfaceWindow(pApp, wh.surface, wh.closeRequested)
		if err != nil {
			return err
		}
		openedWins = append(openedWins, win)
		openedSurfaces = append(openedSurfaces, surf)
	}

	for _, ph := range panels {
		win, surf, err := a.openSurfaceWindow(pApp, ph.surface, nil)
		if err != nil {
			return err
		}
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
	s *surface,
	onCloseReq func() bool,
) (platform.Window, Surface, error) {
	eng := s.eng
	s.mu.Lock()
	winOpts := s.opts
	s.mu.Unlock()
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

	handler := platform.Handler{
		OnInput: eng.HandleInput,
		OnResize: func(w, ht, scale float32) {
			s.refreshFrame()
			eng.Resize(w, ht, scale)
			engine.RefreshWindowControls(eng)
			s.notify()
		},
		OnVisibilityChange: eng.SetVisible,
		OnCloseRequested:   onCloseReq,
		OnFocusChange: func(focused bool) {
			s.focused.Store(focused)
			engine.SetWindowFocused(eng, focused)
			s.refreshFrame()
			s.notify()
			if focused {
				a.pAppMu.Lock()
				popup := a.popup
				a.pAppMu.Unlock()
				if popup != nil {
					popup.CloseIfParent(eng)
				}
				eng.CloseContextMenu()
			} else {
				eng.CloseContextMenu()
				a.pAppMu.Lock()
				popup := a.popup
				a.pAppMu.Unlock()
				if popup != nil {
					popup.CloseNonActivatingIfParent(eng)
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
			s.checkAppMenuSlot()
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
	s.setWindow(win)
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
	a.wireSurfaceMenuTargets(win, eng, s.menuWiring())
	a.warnSurfaceFallbacks(s)
	a.warnContextMenuFallback(s)
	a.warnAppMenuFallback(s)
	wireWindowControlsTargets(win, eng, onCloseReq, s.syncTitleBar)
	s.refreshFrame()
	s.flushPending()
	s.notify()
	return win, surf, nil
}

// warnSurfaceFallbacks records the capability fallbacks of a surface that just
// opened (backdrop, transparency), judged by that surface's own capabilities.
func (a *App) warnSurfaceFallbacks(s *surface) {
	if a.host == nil {
		return
	}
	_, warns, err := a.host.ResolveFor(s.liveSpec(), s.eng.Caps())
	if err != nil {
		return
	}
	for _, w := range warns {
		a.host.Warn(w.Field, w.Message)
	}
}

// warnContextMenuFallback records the warning for a requested native context
// menu on a backend without one, once the backend capabilities are known.
func (a *App) warnContextMenuFallback(s *surface) {
	if a.host == nil {
		return
	}
	_, warn := a.host.ResolveContextMenu(s.requestedContextMenu(), false, s.eng.Caps())
	if warn != nil {
		a.host.Warn(warn.Field, warn.Message)
	}
}

// warnAppMenuFallback records the warning for a requested native app menu on a
// backend without an OS menu bar, once the backend capabilities are known.
func (a *App) warnAppMenuFallback(s *surface) {
	if a.host == nil {
		return
	}
	_, warn := a.host.ResolveAppMenu(s.requestedAppMenu(), false, s.eng.Caps())
	if warn != nil {
		a.host.Warn(warn.Field, warn.Message)
	}
}

func (a *App) wireSurfaceMenuTargets(win platform.Window, eng *Engine, wiring menuWiring) {
	wireWindowMenuTargets(win, eng, wiring)
	a.pAppMu.Lock()
	popup := a.popup
	a.pAppMu.Unlock()
	if popup == nil {
		return
	}

	caps := eng.Caps()
	canFloat := caps.Has(platform.CapScreenCoords) || caps.Has(platform.CapChildPopups)
	if !canFloat {
		return
	}
	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		h.OnContextMenuManaged = func(m menu.Menu, x, y float32, opts shell.Options) bool {
			return popup.Show(win, eng, m, x, y, opts)
		}
		h.OnContextMenuManagedClose = popup.CloseAll
	})
}

// resolveLive sends an app-wide change through the host so it gets the same
// validity checks as creation-time settings. It reports false when the change
// was invalid and must be ignored. Capability fallbacks are per surface; see
// [surface.resolveLive].
func (a *App) resolveLive(field string, spec host.SurfaceSpec) (host.SurfaceSpec, bool) {
	if a == nil || a.host == nil {
		return spec, true
	}
	return a.host.ResolveUnopened(field, spec)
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
