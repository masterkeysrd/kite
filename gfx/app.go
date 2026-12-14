package gfx

import (
	"context"
	"errors"
	"io"
	"os"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/internal/gfx/paint"
	"github.com/masterkeysrd/kite/internal/gfx/resolve"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
	popupmenu "github.com/masterkeysrd/kite/internal/gfx/shell/popup"
	"github.com/masterkeysrd/kite/platform/clipboard"
)

// App coordinates multiple native windows, floating tray panels, and system
// tray items on one shared OS event loop. It is the only way to run a GFX
// application; build one with [New] and a backend.
type App struct {
	cfg      AppConfig
	be       backend.Backend
	res      *resolve.Resolver
	resolved ResolvedConfig
	mu       sync.Mutex
	fonts    *FontRegistry
	rasters  paint.RasterCache
	windows  []*WindowHandle
	panels   []*PanelHandle
	trays    []*TrayHandle

	life      lifecycle
	callbacks appLoop
	running   atomic.Bool
	quit      atomic.Bool
	pAppMu    sync.Mutex
	poller    eventPoller
	runErr    error

	evMu          sync.Mutex
	openWins      map[backend.WindowID]struct{}
	trayCount     int
	traySupported atomic.Bool

	polling   atomic.Bool
	schedMu   sync.Mutex
	scheduled []func()
	afterPoll []func()

	hosts  []*windowEvents
	active atomic.Int64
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

// popupParent describes surface s to its popup host: what the host builds
// popup engines from, and the two calls it makes to the app thread.
func (a *App) popupParent(s *surface, win backend.Window) popupmenu.Parent {
	return popupmenu.Parent{
		Engine:  s.eng,
		Window:  win,
		Traits:  a.traits(),
		Fonts:   a.sharedFonts(),
		Rasters: &a.rasters,
		Main:    a.schedule,
		Open:    a.openPopupWindow,
	}
}

// openPopupWindow starts the host loop of a popup window and creates its
// native window on the app thread, the way every window opens, without
// waiting for the app thread. The engine binds to the window, and takes its
// theme from it, on its own loop once the window exists.
func (a *App) openPopupWindow(req popupmenu.OpenRequest) {
	eng := req.Engine
	loop := host.Loop(eng)
	var popup backend.Window
	loop.Dispatch = func(raw backend.RawEvent) {
		if _, changed := raw.(*backend.RawCapsChangeEvent); changed {
			refreshBackdrop(popup, eng)
		}
		req.Handle(raw)
	}
	a.startHost(eng)
	a.schedule(func() {
		if a.life.phase >= stopping || a.life.forced || a.life.ctx.Err() != nil {
			req.Ready(nil, errors.New("gfx: app stopping"))
			return
		}
		opts := req.Options
		if req.ParentWindow != nil {
			if opts.Parent = req.ParentWindow(); opts.Parent == nil {
				req.Ready(nil, errors.New("gfx: popup has no parent window"))
				return
			}
		}
		win, err := a.be.CreateWindow(opts, loop)
		if err != nil {
			req.Ready(nil, err)
			return
		}
		caps := win.Capabilities()
		_, _, scale := win.Size()
		themeState := readWindowTheme(win)
		eng.PostMacro(func() {
			host.BindWindow(eng, &windowEvents{win: win, eng: eng, main: a.schedule})
			eng.SetCaps(caps)
			w, h, _ := host.ViewportSize(eng)
			eng.Resize(w, h, scale)
			themeState.bind(eng, a.schedule)
			popup = win
			refreshBackdrop(win, eng)
		})
		req.Ready(win, nil)
	})
}

// ResolvedConfig returns the app-level configuration after merging the
// explicit [AppConfig] fields, the KITE_* environment variables and
// auto-detection, with the source of each value and any warnings recorded so
// far.
func (a *App) ResolvedConfig() ResolvedConfig {
	r := a.resolved
	r.Warnings = append(slices.Clone(r.Warnings), a.res.Warnings()...)
	return r
}

// New constructs a multi-surface application that runs on b, such as a
// skyglow or web backend. It resolves cfg against the KITE_GFX_RASTERIZER and
// KITE_GFX_DEBUG environment variables and returns an error for an invalid
// explicit setting before any window exists. Nothing opens until [App.Run],
// which starts b and closes it when the app ends.
func New(b backend.Backend, cfg AppConfig) (*App, error) {
	if b == nil {
		return nil, errors.New("gfx: New needs a backend")
	}
	if cfg.QuitPolicy > QuitExplicitly {
		return nil, errors.New("gfx: invalid QuitPolicy")
	}
	if cfg.QuitDeadline < 0 {
		return nil, errors.New("gfx: negative QuitDeadline")
	}
	resolved, err := resolveAppConfig(cfg, captureAppEnvironment())
	if err != nil {
		return nil, err
	}
	applyRasterizer(resolved.Rasterizer.Value)
	res := resolve.New(b.Traits())
	if resolved.Debug.Value {
		_, _ = io.WriteString(os.Stderr, resolved.String())
		res.SetDebugOutput(os.Stderr)
	}
	return &App{cfg: cfg, be: b, res: res, resolved: resolved}, nil
}

// traits returns the platform conventions of the app's backend.
func (a *App) traits() backend.Traits {
	if a == nil || a.res == nil {
		return defaultTraits()
	}
	return a.res.Traits()
}

// defaultTraits returns the conventions used where no backend is known, such
// as a document that does not belong to an app.
func defaultTraits() backend.Traits {
	return backend.Traits{ShortcutOS: "unknown"}
}

// AddWindow registers a top-level window on the application and creates its
// [Engine] immediately so UI trees can be mounted before [App.Run].
func (a *App) AddWindow(cfg WindowConfig) *WindowHandle {
	spec := cfg.spec()
	spec.inheritPreference(a.cfg.ColorSchemePreference)
	engOpts := host.Options{
		Width:                 spec.width,
		Height:                spec.height,
		ScaleFactor:           1,
		Backdrop:              spec.backdrop,
		ColorSchemePreference: spec.colorSchemePreference,
		Fonts:                 a.sharedFonts(),
		Rasters:               &a.rasters,
		Clipboard:             a.clipboard(),
		Hidden:                spec.hidden,
		Traits:                a.traits(),
	}
	if spec.appMenu != nil {
		engOpts.AppMenu = spec.appMenu.Clone()
	}
	eng := host.New(engOpts)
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
	engOpts := host.Options{
		Width:                 resolved.spec.width,
		Height:                resolved.spec.height,
		ScaleFactor:           1,
		Backdrop:              resolved.spec.backdrop,
		ColorSchemePreference: resolved.spec.colorSchemePreference,
		Fonts:                 a.sharedFonts(),
		Rasters:               &a.rasters,
		Clipboard:             a.clipboard(),
		Hidden:                resolved.spec.hidden,
		Traits:                a.traits(),
	}
	eng := host.New(engOpts)
	return a.attachPanelEngine(eng, resolved)
}

func (a *App) attachPanelEngine(eng *Engine, cfg panelConfig) *PanelHandle {
	if cfg.autoHeight {
		host.SetAutoHeight(eng, true)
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
	a.quit.Store(true)
	a.wake()
}

func (a *App) setErr(err error) {
	if err == nil {
		return
	}
	a.mu.Lock()
	a.runErr = errors.Join(a.runErr, err)
	a.mu.Unlock()
}

// Run starts the backend and registered surfaces on the main OS thread.
// It returns after shutdown, including any error from OnStart. Context
// cancellation and display loss cannot be refused. Run may be called once.
func (a *App) Run(ctx context.Context) error {
	if !a.running.CompareAndSwap(false, true) {
		return errors.New("gfx: app is already running or has run")
	}
	if ctx.Err() != nil {
		return nil
	}

	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if err := a.be.Start(backend.StartOptions{Accessory: a.cfg.Accessory}); err != nil {
		_ = a.be.Close()
		return err
	}
	a.life.ctx, a.life.cancel = context.WithCancel(ctx)
	defer a.life.cancel()
	stop := context.AfterFunc(ctx, a.wake)
	defer stop()
	var openedTrays []tray.Tray
	err := a.openRegistered(&openedTrays)
	for _, w := range a.hosts {
		a.startHost(w.eng)
	}
	if err == nil && a.life.start != nil {
		err = a.life.start(a.life.ctx)
	}
	if err != nil {
		a.setErr(err)
		a.life.forced = true
	}
	a.loop(a.be)
	for _, t := range openedTrays {
		_ = t.Close()
	}
	err = a.be.Close()
	a.mu.Lock()
	defer a.mu.Unlock()
	return errors.Join(err, a.runErr)
}

func (a *App) openRegistered(openedTrays *[]tray.Tray) error {
	pApp := a.be
	a.mu.Lock()
	trays := slices.Clone(a.trays)
	windows := slices.Clone(a.windows)
	panels := slices.Clone(a.panels)
	a.mu.Unlock()
	a.evMu.Lock()
	a.trayCount = len(trays)
	a.evMu.Unlock()
	for _, th := range trays {
		if err := th.open(pApp); err != nil {
			return err
		}
		*openedTrays = append(*openedTrays, th.Tray())
	}

	for _, wh := range windows {
		_, err := a.openSurfaceWindow(pApp, wh.surface, wh.closeRequested)
		if err != nil {
			return err
		}
	}

	for _, ph := range panels {
		win, err := a.openSurfaceWindow(pApp, ph.surface, nil)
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
				ph.mu.Unlock()
				ph.native(func(w backend.Window) { w.Hide() })
			}
		})
		if pt, ok := win.(backend.Anchorer); ok {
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
	}

	return nil
}

func (a *App) openSurfaceWindow(
	app backend.Backend,
	s *surface,
	onCloseReq func() bool,
) (backend.Window, error) {
	eng := s.eng
	s.mu.Lock()
	winOpts := s.opts
	s.mu.Unlock()
	if winOpts.AppMenu != nil {
		wrapped := wrapMenuCallbacks(eng, *winOpts.AppMenu)
		winOpts.AppMenu = &wrapped
	}

	if err := a.res.CheckWindow(winOpts); err != nil {
		return nil, err
	}
	events := &windowEvents{app: a, s: s, eng: eng, onClose: onCloseReq, main: a.schedule}
	loop := host.Loop(eng)
	loop.Dispatch = events.handle
	win, err := app.CreateWindow(winOpts, loop)
	if err != nil {
		return nil, err
	}
	events.win, events.id = win, win.ID()
	events.listens = host.CloseInterest(eng)
	events.ime, _ = win.(backend.IMECaretSetter)
	a.trackWindow(events.id)
	s.setWindow(win)

	host.BindWindow(eng, events)

	w, ht, scale := win.Size()
	syncWindowTheme(win, eng, a.schedule)
	wireWindowOpacityTarget(win, eng)
	eng.Resize(w, ht, scale)
	s.popups.Store(popupmenu.New(a.popupParent(s, win)))
	a.wireSurfaceMenuTargets(s, win, eng)
	a.warnSurfaceFallbacks(s)
	a.warnContextMenuFallback(s)
	a.warnAppMenuFallback(s)
	wireWindowControlsTargets(win, eng, onCloseReq, s.syncTitleBar, a.schedule)
	s.refreshFrame()
	s.flushPending()
	s.notify()
	if eng.Visible() {
		win.Show()
	}
	eng.OnFrameRendered(events.frame)
	eng.OnStop(events.stopped)
	a.hosts = append(a.hosts, events)
	return win, nil
}

func (a *App) startHost(eng *Engine) {
	a.active.Add(1)
	host.Start(eng, func(err error) {
		a.schedule(func() {
			a.active.Add(-1)
			if err != nil {
				a.setErr(err)
				a.life.forced = true
			}
		})
	})
}

// detachEngine unbinds the native window on its host loop.
func (a *App) detachEngine(eng *Engine) {
	eng.SetWaker(nil)
	host.ConfigureThemeHost(eng, nil)
	host.ConfigureBackdropHost(eng, nil)
	clearWindowMenuTargets(eng)
	clearWindowControlsTargets(eng)
	clearWindowOpacityTarget(eng)
}

// warnSurfaceFallbacks records the capability fallbacks of a surface that just
// opened (backdrop, transparency), judged by that surface's own capabilities.
func (a *App) warnSurfaceFallbacks(s *surface) {
	_, warns, err := a.res.ResolveFor(s.liveSpec(), s.eng.Caps())
	if err != nil {
		return
	}
	for _, w := range warns {
		a.res.Warn(w.Field, w.Message)
	}
}

// warnContextMenuFallback records the warning for a requested native context
// menu on a backend without one, once the backend capabilities are known.
func (a *App) warnContextMenuFallback(s *surface) {
	_, warn := a.res.ResolveContextMenu(s.requestedContextMenu(), false, s.eng.Caps())
	if warn != nil {
		a.res.Warn(warn.Field, warn.Message)
	}
}

// warnAppMenuFallback records the warning for a requested native app menu on a
// backend without an OS menu bar, once the backend capabilities are known.
func (a *App) warnAppMenuFallback(s *surface) {
	_, warn := a.res.ResolveAppMenu(s.requestedAppMenu(), false, s.eng.Caps())
	if warn != nil {
		a.res.Warn(warn.Field, warn.Message)
	}
}

// wireSurfaceMenuTargets binds the menu host of eng to the native menu targets
// of win and to the popup host of s, which shows managed menus in popup
// windows when the window can place them. It runs on the app thread; the
// bindings run on eng's loop.
func (a *App) wireSurfaceMenuTargets(s *surface, win backend.Window, eng *Engine) {
	wireWindowMenuTargets(win, eng, s.menuWiring(), a.schedule)
	popup := s.menus()
	if popup == nil {
		return
	}
	caps := eng.Caps()
	canFloat := caps.Has(backend.CapScreenCoords) || caps.Has(backend.CapChildPopupWindow)
	if !canFloat {
		return
	}
	host.ConfigureMenuHost(eng, func(h *host.MenuHost) {
		h.OnContextMenuManaged = func(m menu.Menu, x, y float32, opts shell.Options) bool {
			return popup.Show(m, x, y, opts)
		}
		h.OnContextMenuManagedClose = popup.CloseAll
	})
}

// resolveLive sends an app-wide change through the resolver so it gets the
// same validity checks as creation-time settings. It reports false when the
// change was invalid and must be ignored. Capability fallbacks are per
// surface; see [surface.resolveLive].
func (a *App) resolveLive(
	field string,
	spec resolve.SurfaceSpec,
) (resolve.SurfaceSpec, bool) {
	if a == nil || a.res == nil {
		return spec, true
	}
	return a.res.ResolveUnopened(field, spec)
}

// SetColorSchemePreference updates the app-level color-scheme override across
// every registered window and panel in the application. An unknown preference
// is ignored and recorded as a warning.
func (a *App) SetColorSchemePreference(pref Preference) {
	spec := resolve.SurfaceSpec{ColorSchemePreference: pref}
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
