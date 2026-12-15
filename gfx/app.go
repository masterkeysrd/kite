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
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/internal/gfx/paint"
	"github.com/masterkeysrd/kite/internal/gfx/resolve"
	popupmenu "github.com/masterkeysrd/kite/internal/gfx/shell/popup"
	"github.com/masterkeysrd/kite/platform/clipboard"
)

// App coordinates multiple native windows, floating tray panels, and system
// tray items on one shared OS event loop. It is the only way to run a GFX
// application; build one with [New] and a backend.
type App struct {
	// Configuration and backend shared by all windows.
	cfg      AppConfig
	be       backend.Backend
	res      *resolve.Resolver
	resolved ResolvedConfig
	// Registration and pending opens, protected by mu.
	mu      sync.Mutex
	fonts   *FontRegistry
	rasters paint.RasterCache
	windows []*WindowHandle
	opening map[*openRequest]struct{}
	panels  []*PanelHandle
	trays   []*TrayHandle

	// App lifecycle and cross-loop signals.
	life      lifecycle
	callbacks appLoop
	jobs      sync.WaitGroup
	joining   bool
	running   atomic.Bool
	accepting atomic.Bool
	focused   atomic.Pointer[WindowHandle]
	quit      atomic.Bool
	pAppMu    sync.Mutex
	poller    eventPoller
	runErr    error
	onError   func(Window, error)

	// Native window and tray counts.
	evMu          sync.Mutex
	openWins      map[backend.WindowID]struct{}
	trayCount     int
	traySupported atomic.Bool

	// Work queued for the app thread.
	polling   atomic.Bool
	schedMu   sync.Mutex
	scheduled []func()
	afterPoll []func()

	// Sessions tracked until native teardown.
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
		Open: func(req popupmenu.OpenRequest) {
			s.eng.InspectPopup(req.Engine)
			a.startPopup(req, s.ownerWindow())
		},
	}
}

func (a *App) startPopup(req popupmenu.OpenRequest, owner Window) {
	popup := &popupSession{app: a, req: req, owner: owner}
	host.Loop(req.Engine).Dispatch = popup.dispatch
	a.startHost(req.Engine, owner)
	a.schedule(popup.open)
}

type popupSession struct {
	owner Window
	app   *App
	req   popupmenu.OpenRequest
	win   backend.Window
}

func (p *popupSession) dispatch(raw backend.RawEvent) {
	switch err := raw.(type) {
	case *backend.BackendError:
		p.app.reportFailure(nil, err)
		return
	case *backend.WindowError:
		p.app.reportFailure(p.owner, err)
		p.req.Engine.Close()
		return
	}
	if _, changed := raw.(*backend.RawCapsChangeEvent); changed {
		refreshBackdrop(p.win, p.req.Engine)
	}
	p.req.Handle(raw)
}

func (p *popupSession) open() {
	a, req := p.app, p.req
	loop := host.Loop(req.Engine)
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
	req.Engine.PostMacro(func() {
		p.bind(win, caps, scale, themeState)
	})
	req.Ready(win, nil)
}

func (p *popupSession) bind(
	win backend.Window,
	caps backend.Caps,
	scale float32,
	appearance windowTheme,
) {
	eng := p.req.Engine
	host.BindWindow(eng, &windowEvents{win: win, eng: eng, main: p.app.schedule})
	eng.SetCaps(caps)
	width, height, _ := host.ViewportSize(eng)
	eng.Resize(width, height, scale)
	appearance.bind(eng, p.app.schedule)
	p.win = win
	refreshBackdrop(win, eng)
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

// CreateWindow creates a closed window and its document on the caller's
// goroutine. Open starts its native window and document loop.
func (a *App) CreateWindow(cfg WindowConfig) *WindowHandle {
	spec := cfg.spec()
	spec.inheritPreference(a.cfg.ColorSchemePreference)
	eng := a.newWindowHost(spec)
	s := newSurface(
		a,
		eng,
		spec.options(),
		cfg.AppMenuConfig.Presentation,
		cfg.ContextMenu.Presentation,
		cfg.TitleBar.Controls,
	)
	s.maxW, s.maxH = spec.maxWidth, spec.maxHeight
	s.last = s.State()
	h := &WindowHandle{surface: s, defaultClose: cfg.CloseAction, hidden: spec.hidden}
	eng.OnFrameRendered(h.frameRendered)
	s.window = h
	a.mu.Lock()
	a.windows = append(a.windows, h)
	a.mu.Unlock()
	return h
}

func (a *App) newWindowHost(spec surfaceSpec) *host.Window {
	engOpts := host.Options{
		Width:                 spec.width,
		Height:                spec.height,
		ScaleFactor:           1,
		Backdrop:              spec.backdrop,
		ColorSchemePreference: spec.colorSchemePreference,
		Dormant:               true,
		Rasters:               &a.rasters,
		Clipboard:             a.clipboard(),
		Hidden:                true,
		Traits:                a.traits(),
	}
	if spec.appMenu != nil {
		engOpts.AppMenu = spec.appMenu.Clone()
	}
	eng := host.New(engOpts)
	popupmenu.AttachContextMenuFallback(eng)
	return eng
}

func (w *WindowHandle) frameRendered() {
	if d := w.currentSession(); d != nil {
		d.frame()
	}
}

// AddPanel registers a persistent floating tray panel on the application and
// creates its document immediately. Panels are frameless, always-on-top,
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

func (a *App) attachPanelEngine(eng *host.Window, cfg panelConfig) *PanelHandle {
	if cfg.autoHeight {
		host.SetAutoHeight(eng, true)
	}
	popupmenu.AttachContextMenuFallback(eng)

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
		return &backend.BackendError{Err: err}
	}
	a.life.ctx, a.life.cancel = context.WithCancel(scheduler.WithScheduler(ctx, &a.callbacks))
	defer a.life.cancel()
	woken := make(chan struct{})
	stop := context.AfterFunc(ctx, func() {
		a.wake()
		close(woken)
	})
	defer func() {
		if !stop() {
			<-woken
		}
	}()
	opened := a.startRegistered()
	a.loop(a.be)
	a.joinWorkers()
	return a.closeBackend(opened)
}

func (a *App) joinWorkers() {
	<-a.callbacks.done
	a.mu.Lock()
	a.joining = true
	windows := slices.Clone(a.windows)
	a.mu.Unlock()
	for _, w := range windows {
		w.eng.CancelWorkers()
	}
	for _, w := range windows {
		w.eng.WaitWorkers()
	}
	a.jobs.Wait()
}

func (a *App) startRegistered() []tray.Tray {
	var openedTrays []tray.Tray
	a.accepting.Store(true)
	err := a.openRegistered(&openedTrays)
	for _, w := range a.hosts {
		if w.done == nil {
			a.startHost(w.eng, w.s.ownerWindow())
		}
	}
	if err != nil {
		a.setErr(err)
		a.life.forced = true
	}
	return openedTrays
}

func (a *App) closeBackend(openedTrays []tray.Tray) error {
	for _, t := range openedTrays {
		_ = t.Close()
	}
	err := a.be.Close()
	if err != nil {
		err = &backend.BackendError{Err: err}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return errors.Join(err, a.runErr)
}

func (a *App) forceStop() {
	a.life.forced = true
}

func (a *App) openRegistered(opened *[]tray.Tray) error {
	a.mu.Lock()
	trays := slices.Clone(a.trays)
	panels := slices.Clone(a.panels)
	a.mu.Unlock()

	if err := a.openTrays(trays, opened); err != nil {
		return err
	}
	if a.life.start != nil {
		a.callbacks.post(a.startUser)
		return nil
	}

	for _, panel := range panels {
		if err := a.openPanel(panel, trays); err != nil {
			return err
		}
	}
	return nil
}

func (a *App) openTrays(trays []*TrayHandle, opened *[]tray.Tray) error {
	a.evMu.Lock()
	a.trayCount = len(trays)
	a.evMu.Unlock()
	for _, th := range trays {
		if err := th.open(a.be); err != nil {
			return err
		}
		*opened = append(*opened, th.Tray())
	}
	return nil
}

func (a *App) openPanel(ph *PanelHandle, trays []*TrayHandle) error {
	win, err := a.openSurfaceWindow(a.be, ph.surface, nil)
	if err != nil {
		return err
	}
	ph.eng.Document().AddEventListener(event.EventVisibilityChange, ph.onVisibilityChange)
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
	return nil
}

func (p *PanelHandle) onVisibilityChange(ev event.Event) {
	visibility, ok := ev.(*event.VisibilityEvent)
	if !ok || visibility.Visible {
		return
	}
	p.mu.Lock()
	explicit := p.explicitHide
	p.explicitHide = false
	if !explicit {
		p.lastBlurHide = time.Now()
	}
	p.mu.Unlock()
	p.native(func(w backend.Window) { w.Hide() })
}

func (a *App) openSurfaceWindow(
	app backend.Backend,
	s *surface,
	onCloseReq func() bool,
) (backend.Window, error) {
	opts := s.nativeOptions()
	if err := a.res.CheckWindow(opts); err != nil {
		return nil, err
	}
	d := &windowEvents{app: a, s: s, eng: s.eng, onClose: onCloseReq, main: a.schedule}
	if err := d.createNative(app, opts); err != nil {
		return nil, err
	}
	a.trackWindow(d.id)
	if s.window == nil {
		d.bindPanel()
	} else {
		d.startWindow()
	}
	return d.win, nil
}

func (s *surface) nativeOptions() backend.WindowOptions {
	s.mu.Lock()
	winOpts := s.opts
	s.mu.Unlock()
	if winOpts.AppMenu != nil {
		wrapped := wrapMenuCallbacks(s.eng, *winOpts.AppMenu)
		winOpts.AppMenu = &wrapped
	}
	return winOpts
}

func (d *windowEvents) createNative(app backend.Backend, opts backend.WindowOptions) error {
	loop := host.Loop(d.eng)
	loop.Dispatch = d.handle
	d.input = loop
	win, err := app.CreateWindow(opts, d)
	if err != nil {
		d.disconnect()
		loop.ResetInput()
		loop.Dispatch = d.eng.HandleBackendInput
		return err
	}
	d.win, d.id = win, win.ID()
	d.listens = host.CloseInterest(d.eng)
	d.ime, _ = win.(backend.IMECaretSetter)
	if d.s.window != nil {
		return d.attachSession()
	}
	return nil
}

func (d *windowEvents) attachSession() error {
	d.done = make(chan struct{})
	s := d.s
	s.mu.Lock()
	if s.destroyed.Load() {
		s.mu.Unlock()
		d.disconnect()
		d.win.Close()
		return ErrDestroyed
	}
	s.window.session, s.win = d, d.win
	s.mu.Unlock()
	return nil
}

func (d *windowEvents) startWindow() {
	d.app.hosts = append(d.app.hosts, d)
	d.app.active.Add(1)
	d.eng.SetCaps(d.win.Capabilities())
	d.s.refreshFrame()
	width, height, scale := d.win.Size()
	appearance := readWindowTheme(d.win)
	d.app.jobs.Go(func() { d.runWindow(appearance, width, height, scale) })
}

func (d *windowEvents) runWindow(appearance windowTheme, width, height, scale float32) {
	host.Loop(d.eng).RunLifecycle(func() {
		host.Activate(d.eng, d.app.sharedFonts())
		host.BindWindow(d.eng, d)
		appearance.bind(d.eng, d.main)
		wireWindowOpacityTarget(d.win, d.eng)
		d.eng.Resize(width, height, scale)
		d.wireShell()
		d.main(d.s.flushPending)
		d.eng.PostMacro(d.s.notify)
		if !d.s.window.hidden {
			host.OnReady(d.eng, d.showReadyWindow)
		}
	})
	if err := host.RunSession(d.eng, d.done); err != nil {
		d.app.reportFailure(d.s.window, err)
	}
	host.Loop(d.eng).RunLifecycle(d.stopped)
}

func (d *windowEvents) showReadyWindow() {
	d.s.window.showPending.Store(false)
	if !d.s.destroyed.Load() {
		d.win.Show()
	}
}

func (d *windowEvents) bindPanel() {
	s, win, eng := d.s, d.win, d.eng
	s.setWindow(win)
	host.BindWindow(eng, d)
	width, height, scale := win.Size()
	syncWindowTheme(win, eng, d.main)
	wireWindowOpacityTarget(win, eng)
	eng.Resize(width, height, scale)
	d.wireShell()
	s.refreshFrame()
	s.flushPending()
	s.notify()
	if eng.Visible() {
		host.OnReady(eng, win.Show)
	}
	eng.OnFrameRendered(d.frame)
	eng.OnStop(d.stopped)
	d.app.hosts = append(d.app.hosts, d)
}

func (d *windowEvents) wireShell() {
	a, s := d.app, d.s
	s.popups.Store(popupmenu.New(a.popupParent(s, d.win)))
	a.wireSurfaceMenuTargets(s, d.win, d.eng)
	a.warnSurfaceFallbacks(s)
	a.warnContextMenuFallback(s)
	a.warnAppMenuFallback(s)
	wireWindowControlsTargets(d, s.syncTitleBar)
}

func (a *App) startHost(eng *host.Window, owner Window) {
	a.active.Add(1)
	host.Start(eng, func(err error) {
		if err != nil {
			a.reportFailure(owner, err)
		}
		a.schedule(func() { a.active.Add(-1) })
	})
}

var errDisplayLost = errors.New("gfx: display connection lost")

// OnError registers the app-loop handler for window failures before Run.
// Backend failures stop the app and are returned by Run instead.
func (a *App) OnError(fn func(Window, error)) { a.onError = fn }

func (a *App) reportFailure(owner Window, err error) {
	if _, fatal := errors.AsType[*backend.BackendError](err); fatal {
		a.setErr(err)
		a.schedule(a.forceStop)
		return
	}
	if fn := a.onError; fn != nil {
		if _, local := errors.AsType[*backend.WindowError](err); !local {
			err = &backend.WindowError{Err: err}
		}
		a.callbacks.post(func() { fn(owner, err) })
	}
}

// detachEngine unbinds the native window on its host loop.
func (a *App) detachEngine(eng *host.Window) {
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
func (a *App) wireSurfaceMenuTargets(s *surface, win backend.Window, eng *host.Window) {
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
		h.OnContextMenuManaged = popup.Show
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
