package gfx

import (
	"context"
	"errors"
	"io"
	"os"
	goruntime "runtime"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/backend"
	internalclip "github.com/masterkeysrd/kite/internal/clipboard"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/gfx/paint"
	"github.com/masterkeysrd/kite/internal/gfx/resolve"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	popupmenu "github.com/masterkeysrd/kite/internal/gfx/shell/popup"
	"github.com/masterkeysrd/kite/platform/clipboard"
)

// App coordinates multiple native windows, floating tray panels, and system
// tray items on one shared OS event loop. It is the only way to run a GFX
// application; build one with [New] and a backend.
type App struct {
	listeners
	// Configuration and backend shared by all windows.
	cfg      AppConfig
	menu     menu.Menu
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
	observer  *runtime.LoopObserver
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
	platform      *runtime.PlatformServices
	traySupported atomic.Bool

	// Work queued for the app thread.
	polling   atomic.Bool
	schedMu   sync.Mutex
	scheduled []func()
	afterPoll []func()

	// Popup order and parentage belong to the platform thread.
	visiblePopups []*PopupHandle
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

// clipboard returns the app's clipboard provider, defaulting to the OS
// clipboard.
func (a *App) clipboard() ClipboardProvider {
	if a.cfg.Clipboard != nil {
		return a.cfg.Clipboard
	}
	return clipboard.New()
}

// popupParent describes surface s to its popup manager: what the host builds
// popup engines from, and the two calls it makes to the app thread.
func (a *App) popupParent(s *surface, win backend.Window) popupmenu.Parent {
	return popupmenu.Parent{
		Engine:  s.host,
		Window:  win,
		Fonts:   a.sharedFonts(),
		Rasters: &a.rasters,
		Main:    a.schedule,
		Open: func(req popupmenu.OpenRequest) {
			s.host.InspectPopup(req.Engine)
			a.startPopup(req, s.ownerWindow())
		},
	}
}

// ObserveLoops binds a headless harness observer before Run. Notifications
// describe queue state only and never transfer ownership of a document.
func (a *App) ObserveLoops(observer *runtime.LoopObserver) {
	a.observer = observer
	a.callbacks.activity = observer.Callbacks
}

func (a *App) startPopup(req popupmenu.OpenRequest, owner Window) {
	parent := popupParentSurface(owner)
	if req.ParentEngine != nil {
		parent, _ = runtime.Owner(req.ParentEngine).(*surface)
	}
	p := a.attachPopup(parent, req.Engine, req.Options, DismissLight)
	p.menu = &req
	if req.Bind != nil {
		req.Bind(p.placePopup, p.hideMapped, p.releaseMenu)
	}
	a.schedule(func() {
		err := p.openNative()
		req.Ready(p.nativeWindow(), err)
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
	a := &App{
		menu:     cfg.Menu.Clone(),
		cfg:      cfg,
		be:       b,
		res:      res,
		resolved: resolved,
	}
	a.platform = runtime.NewPlatformServices(a.clipboard(), a.traits(), &a.traySupported)
	a.platform.SetClipboardPolicy(internalclip.Policy{Strict: cfg.StrictClipboard})
	storage := new(internaldom.Target)
	internaldom.BindOwner(storage, a.checkRegistration)
	a.listeners = storage

	return a, nil
}

func (a *App) checkRegistration() {
	if a.running.Load() {
		a.callbacks.AssertInTask()
	}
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
	eng := a.newWindowEngine(spec)
	s := newSurface(a, eng, spec.options(), cfg)
	s.popupPolicy = popupPolicy{
		window:  cfg.PopupSurface,
		context: cfg.ContextMenu.PopupSurface,
		bar:     cfg.AppMenuConfig.PopupSurface,
	}
	s.maxW, s.maxH = spec.maxWidth, spec.maxHeight
	s.last = s.State()
	h := &WindowHandle{
		managedSurface: managedSurface{s},
		defaultClose:   cfg.CloseAction,
		hidden:         spec.hidden,
	}
	eng.OnFrameRendered(h.frameRendered)
	s.window = h
	runtime.BindHost(s.host, h)
	a.mu.Lock()
	a.windows = append(a.windows, h)
	if spec.appMenu == nil && !a.menu.IsEmpty() {
		h.Post(h.applyMenu)
	}
	a.mu.Unlock()
	return h
}

func (a *App) newWindowEngine(spec surfaceSpec) *runtime.Window {
	engOpts := runtime.Options{
		Width:                 spec.width,
		Height:                spec.height,
		ScaleFactor:           1,
		Backdrop:              spec.backdrop,
		ColorSchemePreference: spec.colorSchemePreference,
		Dormant:               true,
		Rasters:               &a.rasters,
		Platform:              a.platform,
		Hidden:                true,
	}
	if spec.appMenu != nil {
		engOpts.AppMenu = spec.appMenu.Clone()
	}
	eng := runtime.NewForHandle(engOpts)
	popupmenu.AttachContextMenuFallback(eng)
	return eng
}

func (s *surface) frameRendered() {
	if d := s.currentSession(); d != nil {
		d.frame()
	}
}

// CreatePanel creates a closed, frameless floating document from any goroutine.
// Call Open to start its loop. Set Hidden for a tray panel.
func (a *App) CreatePanel(config PanelConfig) *PanelHandle {
	cfg := resolvePanelConfig(config)
	cfg.spec.inheritPreference(a.cfg.ColorSchemePreference)
	eng := a.newWindowEngine(cfg.spec)
	runtime.SetAutoHeight(eng, cfg.autoHeight)
	s := newSurface(a, eng, cfg.spec.options(), WindowConfig{})
	p := &PanelHandle{managedSurface: managedSurface{s}, cfg: cfg}
	s.panel = p
	runtime.BindHost(s.host, p)
	p.pinned.Store(cfg.pinned)
	s.last = s.State()
	p.wireEscapeHide()
	eng.OnBeforePresent(p.syncAutoHeight)
	eng.OnFrameRendered(s.frameRendered)

	a.mu.Lock()
	a.panels = append(a.panels, p)
	a.mu.Unlock()
	return p
}

// CreateTray registers a system tray item on the application. On js/wasm the
// item is backed by an in-memory tray.
func (a *App) CreateTray(cfg TrayConfig) *TrayHandle {
	th := &TrayHandle{
		app:     a,
		icon:    cfg.Icon,
		title:   cfg.Title,
		tooltip: cfg.Tooltip,
		onClick: cfg.OnClick,
	}
	th.SetMenu(cfg.Menu)
	a.mu.Lock()
	a.trays = append(a.trays, th)
	a.mu.Unlock()
	if a.running.Load() {
		a.callbacks.post(func() { a.emit(event.EventTrayChange) })
	}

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

	goruntime.LockOSThread()
	defer goruntime.UnlockOSThread()

	if err := a.be.Start(backend.StartOptions{Accessory: a.cfg.Accessory}); err != nil {
		_ = a.be.Close()
		return &backend.BackendError{Err: err}
	}

	a.traySupported.Store(a.be.SupportsTray())
	a.life.ctx, a.life.cancel = context.WithCancel(scheduler.WithScheduler(ctx, &a.callbacks))
	a.callbacks.taskCtx = scheduler.WithTask(a.life.ctx, &a.callbacks)
	defer a.life.cancel()

	woken := make(chan struct{})
	stop := context.AfterFunc(a.life.ctx, func() {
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
	panels := slices.Clone(a.panels)
	a.mu.Unlock()

	for _, p := range panels {
		p.host.CancelWorkers()
	}
	for _, w := range windows {
		w.host.CancelWorkers()
	}
	for _, w := range windows {
		w.host.WaitWorkers()
	}
	for _, p := range panels {
		p.host.WaitWorkers()
	}

	a.jobs.Wait()
}

func (a *App) startRegistered() []tray.Tray {
	var openedTrays []tray.Tray
	a.accepting.Store(true)
	err := a.openRegistered(&openedTrays)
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
	a.mu.Unlock()
	if err := a.openTrays(trays, opened); err != nil {
		return err
	}
	if a.life.start != nil {
		a.callbacks.post(a.startUser)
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

func (a *App) openSurfaceWindow(
	app backend.Backend,
	s *surface,
	onCloseReq func() bool,
) (backend.Window, error) {
	opts := s.nativeOptions()
	if s.popup != nil {
		if err := s.popup.prepare(&opts); err != nil || s.popup.owner.Load() != nil {
			return nil, err
		}
	}
	if err := a.res.CheckWindow(opts); err != nil {
		return nil, err
	}
	d := &windowEvents{app: a, s: s, eng: s.host, onClose: onCloseReq, main: a.schedule}
	if err := d.createNative(app, opts); err != nil {
		return nil, err
	}
	if s.popup == nil {
		a.trackWindow(d.id)
	}
	d.startWindow()
	return d.win, nil
}

func (s *surface) nativeOptions() backend.WindowOptions {
	s.mu.Lock()
	winOpts := s.opts
	s.mu.Unlock()
	if w := s.window; w != nil {
		value := w.effectiveMenu()
		winOpts.AppMenu = nil
		focused := s.app.FocusedWindow()
		if !value.IsEmpty() && (focused == nil || focused == w) {
			wrapped := wrapMenuCallbacks(s.host, value)
			winOpts.AppMenu = &wrapped
		}
	}
	return winOpts
}

func (d *windowEvents) createNative(app backend.Backend, opts backend.WindowOptions) error {
	loop := runtime.Loop(d.eng)
	runtime.SetSessionInput(d.eng, d.handle)
	d.input = loop
	win, err := app.CreateWindow(opts, d)
	if err != nil {
		d.disconnect()
		loop.ResetInput()
		runtime.SetSessionInput(d.eng, nil)
		return err
	}
	d.win, d.id = win, win.ID()

	return d.attachSession()
}

func (d *windowEvents) attachSession() error {
	s := d.s
	s.mu.Lock()
	if s.destroyed.Load() {
		s.mu.Unlock()
		d.disconnect()
		d.win.Close()
		return ErrDestroyed
	}
	d.ctx, d.cancel = context.WithCancel(context.Background())
	s.session, s.win = d, d.win
	s.mu.Unlock()
	return nil
}

func (d *windowEvents) startWindow() {
	if o := d.app.observer; o != nil {
		runtime.Loop(d.eng).ObserveActivity(o.Started(d.id, d.eng))
	}
	d.app.hosts = append(d.app.hosts, d)
	d.app.active.Add(1)
	d.eng.SetCaps(d.win.Capabilities())
	d.s.refreshFrame()
	width, height, scale := d.win.Size()
	appearance := readWindowTheme(d.win)
	d.app.jobs.Go(func() { d.runWindow(appearance, width, height, scale) })
}

func (d *windowEvents) runWindow(appearance windowTheme, width, height, scale float32) {
	runtime.Loop(d.eng).RunLifecycle(func() {
		runtime.Activate(d.eng, d.app.sharedFonts())
		runtime.BindWindow(d.eng, d)
		appearance.bind(d.eng, d.main)
		wireWindowOpacityTarget(d.win, d.eng)
		runtime.BindOutboundDrag(d.eng, d.win)
		runtime.BindAccessibility(d.eng, d.win)
		d.eng.Resize(width, height, scale)
		d.wireShell()
		if p := d.s.panel; p != nil {
			p.startSession(d.win)
		}
		d.main(d.s.flushPending)
		d.eng.PostMacro(d.s.notify)
		if d.s.window != nil && !d.s.window.hidden {
			runtime.OnReady(d.eng, d.showReadyWindow)
		}
	})
	if err := runtime.RunSession(d.eng, d.ctx.Done()); err != nil {
		d.app.reportFailure(d.s.ownerWindow(), err)
	}
	d.cancel()
	runtime.Loop(d.eng).RunLifecycle(d.stopped)
}

func (d *windowEvents) showReadyWindow() {
	d.s.window.showPending.Store(false)
	if !d.s.destroyed.Load() {
		d.win.Show()
	}
}

func (d *windowEvents) wireShell() {
	a, s := d.app, d.s
	s.popups.Store(popupmenu.New(a.popupParent(s, d.win)))
	a.wireSurfaceMenuTargets(s, d.win, d.eng)
	a.warnSurfaceFallbacks(s)
	a.warnContextMenuFallback(s)
	wireWindowControlsTargets(d, s.syncTitleBar)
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
func (a *App) detachEngine(eng *runtime.Window) {
	eng.SetWaker(nil)
	runtime.ConfigureThemeDriver(eng, nil)
	runtime.ConfigureBackdropDriver(eng, nil)
	clearWindowMenuTargets(eng)
	clearWindowControlsTargets(eng)
	clearWindowOpacityTarget(eng)
}

// warnSurfaceFallbacks records the capability fallbacks of a surface that just
// opened (backdrop, transparency), judged by that surface's own capabilities.
func (a *App) warnSurfaceFallbacks(s *surface) {
	_, warns, err := a.res.ResolveFor(s.liveSpec(), s.host.Caps())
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
	_, warn := a.res.ResolveContextMenu(s.requestedContextMenu(), false, s.host.Caps())
	if warn != nil {
		a.res.Warn(warn.Field, warn.Message)
	}
}

// wireSurfaceMenuTargets binds the engine's menu driver to native menu targets
// and the surface's popup manager, which shows managed menus in popup
// windows when the window can place them. It runs on the app thread; the
// bindings run on eng's loop.
func (a *App) wireSurfaceMenuTargets(s *surface, win backend.Window, eng *runtime.Window) {
	wireWindowMenuTargets(win, eng, s.menuWiring())
	popup := s.menus()
	if popup == nil {
		return
	}
	policy := s.popupPolicy.resolve(a, eng.Caps())
	runtime.ConfigureMenuDriver(eng, func(h *runtime.MenuDriver) {
		if a.observer != nil {
			h.Observer = a.observer.DocumentObserver
		}
		h.OnContextMenuManaged = policy.presenter(popup)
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
