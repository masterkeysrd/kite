package gfx

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/promise"
	"github.com/masterkeysrd/kite/core/scheduler"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/chrome"
	"github.com/masterkeysrd/kite/internal/gfx/host"
	"github.com/masterkeysrd/kite/internal/gfx/resolve"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
	popupmenu "github.com/masterkeysrd/kite/internal/gfx/shell/popup"
)

// WindowHandle controls a window registered with [App.CreateWindow]. Its state,
// configuration, theme and change notifications are shared with [PanelHandle]
// and documented on the methods below. Every setter may be called from any
// goroutine and takes effect on the platform thread; read the outcome with
// State or OnStateChange.
type WindowHandle struct {
	managedSurface

	// Creation policy retained across sessions.
	defaultClose CloseAction
	hidden       bool

	// Current native session and deferred visibility request.
	showPending atomic.Bool
}

// ErrDestroyed reports an operation on a permanently destroyed window.
var ErrDestroyed = errors.New("gfx: window destroyed")

var errNotRunning = errors.New("gfx: app not running")

type pendingOpen = atomic.Pointer[promise.Promise[promise.None]]

type openRequest struct {
	window   *surface
	complete func(promise.None, error)
}

// Open starts native creation without waiting. The result belongs to the app loop.
func (w *WindowHandle) Open() *promise.Promise[promise.None] { return w.open() }

func (s *surface) open() *promise.Promise[promise.None] {
	ctx := context.Background()
	if s.app != nil {
		ctx = scheduler.WithScheduler(ctx, &s.app.callbacks)
	}
	p, done := promise.Deferred[promise.None](ctx)
	if s.destroyed.Load() {
		done(promise.None{}, ErrDestroyed)
		return p
	}
	if s.isOpen() {
		done(promise.None{}, nil)
		return p
	}
	for !s.opening.CompareAndSwap(nil, p) {
		if pending := s.opening.Load(); pending != nil {
			return pending
		}
	}
	complete := func(value promise.None, err error) {
		s.opening.Store(nil)
		done(value, err)
	}
	req := &openRequest{window: s, complete: complete}
	if err := req.submit(); err != nil {
		complete(promise.None{}, err)
	}
	return p
}

func (r *openRequest) submit() error {
	w := r.window
	a := w.app
	if a == nil || !a.accepting.Load() || a.life.ctx.Err() != nil {
		return errNotRunning
	}
	w.mu.Lock()
	opts := w.opts
	w.mu.Unlock()
	if _, _, err := a.res.Resolve(resolve.SpecFromOptions(opts)); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if !a.accepting.Load() {
		return errNotRunning
	}
	if a.opening == nil {
		a.opening = make(map[*openRequest]struct{})
	}
	a.opening[r] = struct{}{}
	a.schedule(r.create)
	return nil
}

func (r *openRequest) reject() { r.complete(promise.None{}, errNotRunning) }

func (r *openRequest) create() {
	w := r.window
	a := w.app
	a.mu.Lock()
	_, pending := a.opening[r]
	delete(a.opening, r)
	a.mu.Unlock()
	if !pending {
		return
	}
	err := w.openNative()
	if err != nil && err != ErrDestroyed && err != errNotRunning {
		a.jobs.Go(func() { r.fail(err) })
		return
	}
	r.complete(promise.None{}, err)
}

func (r *openRequest) fail(err error) {
	host.OpenError(r.window.host)
	r.complete(promise.None{}, err)
}

func (s *surface) openNative() error {
	a := s.app
	if s.destroyed.Load() {
		return ErrDestroyed
	}
	if !a.accepting.Load() || a.life.ctx.Err() != nil || a.life.forced {
		return errNotRunning
	}
	if s.isOpen() {
		return nil
	}
	var closeRequest func() bool
	if s.window != nil {
		closeRequest = s.window.closeRequested
	} else if s.popup != nil {
		closeRequest = s.popup.closeRequested
	}
	_, err := a.openSurfaceWindow(a.be, s, closeRequest)
	if _, fatal := errors.AsType[*backend.BackendError](err); fatal {
		a.setErr(err)
		a.forceStop()
	}
	return err
}

// Show requests visibility after the first retained frame.
func (w *WindowHandle) Show() {
	if w.app == nil {
		w.host.SetVisible(true)
		return
	}
	w.Post(w.showWhenReady)
}

func (w *WindowHandle) showWhenReady() {
	d := w.currentSession()
	if d == nil {
		return
	}
	if host.Ready(w.host) {
		d.win.Show()
	} else {
		w.showPending.Store(true)
	}
}

// Hide hides the window without destroying it.
func (w *WindowHandle) Hide() {
	if w.app == nil {
		w.host.SetVisible(false)
		return
	}
	w.Post(w.hideNative)
}

func (w *WindowHandle) hideNative() {
	w.showPending.Store(false)
	host.OnReady(w.host, nil)
	if d := w.currentSession(); d != nil {
		d.win.Hide()
	}
}

// SetTitle changes the window title.
func (w *WindowHandle) SetTitle(title string) {
	w.recordThenPost(func() bool {
		w.mu.Lock()
		w.opts.Title = title
		w.mu.Unlock()
		return true
	}, func() { w.applyTitle(title) })
}

func (w *WindowHandle) applyTitle(title string) {
	w.native(func(win backend.Window) { win.SetTitle(title) })
	w.notify()
}

func (s *surface) currentSession() *windowEvents {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.session
}

// Close requests a cancellable close on the document loop. It keeps the
// document and its tree available for a later Open.
func (w *WindowHandle) Close() {
	if d := w.currentSession(); d != nil && !w.destroyed.Load() {
		w.Post(func() {
			if w.currentSession() == d {
				d.request()
			}
		})
	}
}

// Destroy permanently releases the window and its tree without a close vote.
func (w *WindowHandle) Destroy() {
	if w.destroyed.Swap(true) {
		return
	}
	if a := w.app; a != nil {
		a.mu.Lock()
		w.host.CancelWorkers()
		if a.running.Load() && !a.joining {
			a.jobs.Go(w.host.WaitWorkers)
		}
		a.windows = slices.DeleteFunc(a.windows, func(x *WindowHandle) bool { return w == x })
		a.mu.Unlock()
		a.focused.CompareAndSwap(w, nil)
	}
	if d := w.currentSession(); d != nil {
		d.closeWindow()
	} else {
		w.host.Close()
	}
}

// Update queues fn in order with Post and returns a caller-owned result.
func (s *surface) Update(ctx context.Context, fn func()) *promise.Promise[promise.None] {
	p, done := promise.Deferred[promise.None](ctx)
	if s.destroyed.Load() {
		done(promise.None{}, ErrDestroyed)
		return p
	}
	if s.host.Scheduler().IsStopped() {
		done(promise.None{}, errNotRunning)
		return p
	}
	cancel := func() { done(promise.None{}, context.Canceled) }
	stop := context.AfterFunc(s.host.WorkerContext(), cancel)
	run := updateTask(ctx, fn, done)
	s.host.PostMacro(func() {
		if stop() {
			run()
		}
	})
	return p
}

// Post queues fn as a macrotask on the window loop, from any goroutine.
func (s *surface) Post(fn func()) {
	if fn != nil && !s.destroyed.Load() {
		s.host.PostMacro(fn)
	}
}

// Focused reports whether this window owns application focus.
func (w *WindowHandle) Focused() bool {
	return !w.destroyed.Load() && w.app != nil && w.app.FocusedWindow() == w
}

// FocusedWindow returns the focused top-level window, or nil.
func (a *App) FocusedWindow() *WindowHandle { return a.focused.Load() }

// Pause suspends tasks and frames until Resume.
func (s *surface) Pause() {
	if !s.destroyed.Load() {
		s.host.Pause()
	}
}

// Resume wakes the document loop and requests a repaint.
func (s *surface) Resume() {
	if !s.destroyed.Load() {
		s.Post(s.host.Repaint)
		s.host.Resume()
	}
}

// OnReadyToShow adds a listener for the first retained frame of each Open.
func (s *surface) OnReadyToShow(fn event.Listener) {
	if fn != nil {
		s.post(func() {
			s.host.Document().AddEventListener(event.EventReadyToShow, fn)
		})
	}
}

// SetTitleBar changes who owns the titlebar area and who draws the window
// controls. It goes through the same validation and fallbacks as
// [WindowConfig.TitleBar]: where the backend keeps no native controls,
// [PresentNative] resolves to [PresentManaged] and a warning is recorded (see
// [App.ResolvedConfig]); an unknown value is ignored with a warning. A window
// cannot gain or lose its OS frame once open, so switching to or from
// [TitleBarAreaNone] on an open window is ignored with a warning. The titlebar
// in effect is [WindowState.TitleBar].
func (w *WindowHandle) SetTitleBar(cfg TitleBarConfig) {
	spec := w.liveSpec()
	spec.TitleBarArea = cfg.Area
	spec.TitleBarControls = cfg.Controls
	if _, ok := w.resolveLive("TitleBar", spec); !ok {
		return
	}
	change := titleBarChange{window: w, cfg: cfg}
	w.recordThenPost(change.record, change.apply)
}

type titleBarChange struct {
	window   *WindowHandle
	cfg      TitleBarConfig
	previous backend.TitleBarStyle
}

func (c *titleBarChange) record() bool {
	w, cfg := c.window, c.cfg
	style, frameless := cfg.Area.WindowChrome()
	w.mu.Lock()
	if w.win != nil && frameless != w.opts.Frameless {
		w.mu.Unlock()
		w.warn("TitleBar", "an open window cannot gain or lose its frame")
		return false
	}
	c.previous = w.opts.TitleBarStyle
	w.opts.TitleBarStyle = style
	w.opts.Frameless = frameless
	w.tbControls = cfg.Controls
	w.tbArea = cfg.Area
	w.mu.Unlock()
	return true
}

func (c *titleBarChange) apply() {
	w := c.window
	style, _ := c.cfg.Area.WindowChrome()
	if !host.SetTitleBarStyle(w.host, uint8(style), c.refused) && w.isOpen() {
		c.restore()
		return
	}
	w.syncTitleBar()
	w.notify()
}

func (c *titleBarChange) refused() {
	c.window.host.PostMacro(c.restore)
}

func (c *titleBarChange) restore() {
	w := c.window
	w.mu.Lock()
	w.opts.TitleBarStyle = c.previous
	w.mu.Unlock()
	if c.cfg.Area != TitleBarAreaNone {
		w.warn("TitleBar", "runtime titlebar changes are not supported by this backend")
	}
	w.syncTitleBar()
	w.notify()
}

// StartDrag begins an OS-driven window move, as when the user drags the
// titlebar. Call it from a press handler. Backends without window management
// ignore it.
func (w *WindowHandle) StartDrag() {
	host.StartWindowDrag(w.host)
}

// StartResize begins an OS-driven resize along edge. Call it from a press
// handler on a custom resize strip. Backends without window management ignore
// it.
func (w *WindowHandle) StartResize(edge ResizeEdge) {
	host.StartWindowResize(w.host, uint8(edge))
}

// RequestClose requests the same cancellable close as the OS close button.
func (w *WindowHandle) RequestClose() {
	if w.app == nil {
		host.CloseWindow(w.host)
		return
	}
	w.Close()
}

// ShowWindowMenu requests the system menu at window coordinates.
func (w *WindowHandle) ShowWindowMenu(x, y float32) { host.ShowWindowMenuAt(w.host, x, y) }

// SetAppMenu replaces the window's application menu.
func (w *WindowHandle) SetAppMenu(m menu.Menu) {
	w.post(func() {
		w.host.SetAppMenu(m)
	})
}

// SetAppMenuPresentation changes who shows the window's application menu. It
// goes through the same resolution as [AppMenuConfig]: where the backend has
// no OS global menu bar, [PresentNative] resolves to [PresentManaged] and a
// warning is recorded (see [App.ResolvedConfig]); an unknown value is ignored
// with a warning. Switching clears or fills the OS menu bar while the
// registered menu and its keyboard shortcuts stay active. The presentation in
// effect is [WindowState.AppMenu].
func (w *WindowHandle) SetAppMenuPresentation(p Presentation) {
	if !p.Valid() {
		w.warn("AppMenu", "invalid value ignored: unknown presentation")
		return
	}
	w.recordThenPost(func() bool {
		w.mu.Lock()
		w.appMenu = p
		w.mu.Unlock()
		return true
	}, func() {
		if w.app != nil && w.app.res != nil {
			_, warn := w.app.res.ResolveAppMenu(p, false, w.host.Caps())
			if warn != nil {
				w.warn(warn.Field, warn.Message)
			}
		}
		w.syncAppMenu()
		w.notify()
	})
}

// SetContextMenuPresentation changes who handles the window's context menus
// without affecting application menu hosting. It goes through the same
// validation and fallbacks as [ContextMenuConfig]: where the backend has no
// native context menu, [PresentNative] resolves to [PresentManaged] and a
// warning is recorded (see [App.ResolvedConfig]); an unknown value is
// ignored with a warning. The presentation in effect is
// [WindowState.ContextMenu].
func (w *WindowHandle) SetContextMenuPresentation(p Presentation) {
	spec := w.liveSpec()
	spec.ContextMenu = p
	if _, ok := w.resolveLive("ContextMenu", spec); !ok {
		return
	}
	w.recordThenPost(func() bool {
		w.mu.Lock()
		w.ctxMenu = p
		w.mu.Unlock()
		return true
	}, func() {
		w.host.CloseContextMenu()
		w.menus().CloseAll()
		w.mainDo(w.refreshContextMenus)
	})
}

func (w *WindowHandle) refreshContextMenus() {
	w.rewireContextMenus()
	w.host.PostMacro(w.notify)
}

func (w *WindowHandle) rewireContextMenus() {
	win := w.nativeWindow()
	if win == nil {
		return
	}
	if w.app == nil {
		wireWindowMenuTargets(win, w.host, w.menuWiring(), runInline)
		return
	}
	w.app.wireSurfaceMenuTargets(w.surface, win, w.host)
}

// ContextMenuOptions configure how a context menu opens and looks. It is
// [chrome.ContextMenuOptions].
type ContextMenuOptions = chrome.ContextMenuOptions

// AttachContextMenuFallback installs the built-in overlay menu on a headless
// window. App windows and panels already have this fallback.
func AttachContextMenuFallback(w Window) {
	if w == nil || w.Body() == nil {
		return
	}
	if eng, ok := dom.HostAs[*host.Window](w.Body().OwnerDocument()); ok {
		popupmenu.AttachContextMenuFallback(eng)
	}
}

// ShowContextMenu displays a context menu at the logical window coordinates
// at. It is the low-level form of [chrome.AttachContextMenu] and takes the same
// options. It runs immediately, so call it from the document loop, for
// example from an event handler.
func (s *surface) ShowContextMenu(m menu.Menu, at Point, opts ContextMenuOptions) {
	if s.destroyed.Load() {
		return
	}
	s.host.ShowContextMenuWith(m, at.X, at.Y, shell.Options{
		Renderer:  opts.Renderer,
		Placement: opts.Placement,
	})
}

// OnCloseRequested adds a document listener for user and quit requests.
// Call PreventDefault on the event to refuse the request.
func (s *surface) OnCloseRequested(fn event.Listener) {
	if fn != nil {
		s.post(func() {
			s.host.Document().AddEventListener(event.EventCloseRequest, fn)
		})
	}
}

func (w *WindowHandle) closeRequested() bool {
	ev := event.NewCloseRequestEvent(event.CloseReasonUser)
	host.DeliverToDocument(w.host, ev)
	if ev.DefaultPrevented() || w.destroyed.Load() {
		return false
	}
	switch w.defaultClose {
	case CloseHide:
		w.Hide()
		return false
	case ClosePrevent:
		return false
	}
	return true
}

// ResizeEdge identifies a window border or corner used for programmatic resize
// interactions on frameless or custom-titlebar windows.
type ResizeEdge = backend.ResizeEdge

// Supported [ResizeEdge] values.
const (
	// ResizeEdgeNone means no edge; the pointer is not over a resize area.
	ResizeEdgeNone = backend.ResizeEdgeNone
	// ResizeEdgeTop resizes from the top border.
	ResizeEdgeTop = backend.ResizeEdgeTop
	// ResizeEdgeBottom resizes from the bottom border.
	ResizeEdgeBottom = backend.ResizeEdgeBottom
	// ResizeEdgeLeft resizes from the left border.
	ResizeEdgeLeft = backend.ResizeEdgeLeft
	// ResizeEdgeRight resizes from the right border.
	ResizeEdgeRight = backend.ResizeEdgeRight
	// ResizeEdgeTopLeft resizes from the top-left corner.
	ResizeEdgeTopLeft = backend.ResizeEdgeTopLeft
	// ResizeEdgeTopRight resizes from the top-right corner.
	ResizeEdgeTopRight = backend.ResizeEdgeTopRight
	// ResizeEdgeBottomLeft resizes from the bottom-left corner.
	ResizeEdgeBottomLeft = backend.ResizeEdgeBottomLeft
	// ResizeEdgeBottomRight resizes from the bottom-right corner.
	ResizeEdgeBottomRight = backend.ResizeEdgeBottomRight
)

// TitleBarArea says who owns the titlebar area of a window. The zero value
// is the OS titlebar.
type TitleBarArea = backend.TitleBarArea

// Supported [TitleBarArea] values.
const (
	// TitleBarAreaNative keeps the OS titlebar with its native controls and
	// frame. It is the zero value.
	TitleBarAreaNative = backend.TitleBarAreaNative
	// TitleBarAreaOverlay extends content under the titlebar. Native controls
	// stay where the OS keeps them where it can (the macOS traffic lights).
	// Mount a [TitleBar] to draw the bar.
	TitleBarAreaOverlay = backend.TitleBarAreaOverlay
	// TitleBarAreaNone removes the OS frame entirely. Kite resizes the window
	// from its edges and the [TitleBar] draws the window controls.
	TitleBarAreaNone = backend.TitleBarAreaNone
)

// TitleBarConfig says who owns the titlebar area of a window and who draws
// its window controls. It is plain data: renderers never live here.
type TitleBarConfig struct {
	// Area is who owns the titlebar area. The zero value keeps the OS
	// titlebar.
	Area TitleBarArea
	// Controls is who draws the minimize, maximize and close controls when
	// the area is not native: the OS where it keeps them (macOS traffic
	// lights with an overlaid titlebar), or Kite. Auto picks from the
	// platform and from a mounted controls renderer.
	Controls Presentation
}

// ControlRegion is the rectangle of an app-drawn window control as the backend
// receives it for OS hit testing, in logical points from the window's
// top-left corner. See [chrome.TitleBarRegions.BindControl].
type ControlRegion = backend.ControlRegion

// EventWindowStateChange is dispatched on the window's document, as a
// [*WindowStateEvent], each time [WindowState] changes.
const EventWindowStateChange = host.EventWindowStateChange

// menuWiring is what a surface hands the window menu wiring: how to resolve
// the context menu presentation for each menu, and how to resolve the app menu
// presentation again when its inputs change.
type menuWiring struct {
	resolveContext func(hasRenderer bool) Presentation
	syncAppMenu    func()
	// warnAppMenu records the fallback warning for a requested native app
	// menu the backend cannot host, once its capabilities are known.
	warnAppMenu func()
}

func (s *surface) menuWiring() menuWiring {
	return menuWiring{
		resolveContext: s.contextMenuResolver(),
		syncAppMenu:    s.syncAppMenu,
		warnAppMenu:    s.warnAppMenuFallback,
	}
}

func (s *surface) warnAppMenuFallback() {
	if s.app != nil {
		s.app.warnAppMenuFallback(s)
	}
}

// wireWindowMenuTargets binds eng's menu host to the native menu targets of
// win. It runs on the app thread; the bindings run later on the engine's host
// loop and hand their native calls to main without waiting.
func wireWindowMenuTargets(
	win backend.Window,
	eng *host.Window,
	wiring menuWiring,
	main mainRunner,
) {
	caps := win.Capabilities()
	appMenuTarget, isAppMenuTarget := win.(backend.AppMenuHoster)
	hasAppMenuHost := isAppMenuTarget && appMenuTarget.HasAppMenuHost()
	if !hasAppMenuHost {
		caps &^= backend.CapAppMenu
	}
	eng.SetCaps(caps)
	popupmenu.AttachContextMenuFallback(eng)

	bindings := nativeMenus{win: win, eng: eng, main: main, target: appMenuTarget}
	host.ConfigureMenuHost(eng, func(h *host.MenuHost) {
		bindings.install(h, wiring, caps)
	})
	wiring.syncAppMenu()

	if hasAppMenuHost && host.AppMenuHosted(eng) {
		if cur := eng.AppMenu(); !cur.IsEmpty() {
			appMenuTarget.SetAppMenu(wrapMenuCallbacks(eng, cur))
		}
	}
}

type nativeMenus struct {
	win    backend.Window
	eng    *host.Window
	main   mainRunner
	target backend.AppMenuHoster
}

func (m nativeMenus) install(h *host.MenuHost, wiring menuWiring, caps backend.Caps) {
	h.OnAppMenu = nil
	if m.target != nil {
		h.OnAppMenu = m.setAppMenu
	}
	h.OnAppMenuSlots = wiring.syncAppMenu
	h.ResolveContextMenu = wiring.resolveContext
	h.OnContextMenu = nil
	if caps.Has(backend.CapContextMenu) {
		h.OnContextMenu = m.showContextMenu
	}
	h.OnWindowMenu = nil
	if caps.Has(backend.CapWindowMenu) {
		h.OnWindowMenu = m.showWindowMenu
	}
}

func (m nativeMenus) setAppMenu(value menu.Menu) {
	wrapped := wrapMenuCallbacks(m.eng, value)
	m.main(func() { m.target.SetAppMenu(wrapped) })
}

func (m nativeMenus) showContextMenu(value menu.Menu, x, y float32, done func(bool)) {
	m.win.ShowContextMenu(wrapMenuCallbacks(m.eng, value), geom.Point{X: x, Y: y}, done)
}

func (m nativeMenus) showWindowMenu(x, y float32) {
	m.win.ShowWindowMenu(geom.Point{X: x, Y: y}, ignoreAnswer)
}

// applyAppMenuHost records whether the OS hosts the window's application menu
// and resolves the menu presentation again when that changed.
func applyAppMenuHost(eng *host.Window, hosted bool, wiring menuWiring) {
	if eng.IsClosed() {
		return
	}
	caps := eng.Caps()
	next := caps &^ backend.CapAppMenu
	if hosted {
		next |= backend.CapAppMenu
	}
	if next == caps {
		return
	}
	eng.SetCaps(next)
	wiring.syncAppMenu()
	if wiring.warnAppMenu != nil {
		wiring.warnAppMenu()
	}
}

func clearWindowMenuTargets(eng *host.Window) {
	host.ConfigureMenuHost(eng, func(h *host.MenuHost) {
		h.OnAppMenu = nil
		h.OnAppMenuSlots = nil
		h.OnContextMenu = nil
		h.OnContextMenuManaged = nil
		h.OnContextMenuManagedClose = nil
		h.ResolveContextMenu = nil
		h.OnWindowMenu = nil
	})
}

func wrapMenuCallbacks(eng *host.Window, m menu.Menu) menu.Menu {
	out := m.Clone()
	wrapMenuItems(eng, out.Items)
	return out
}

func wrapMenuItems(eng *host.Window, items []menu.Item) {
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

func wireWindowControlsTargets(d *windowEvents, resolveTitleBar func()) {
	wireTitleBarCaps(d.win, d.eng)
	host.ConfigureWindowControls(d.eng, func(h *host.WindowControlsHost) {
		h.OnTitleBarSlots = resolveTitleBar
		d.bindDragControls(h)
		d.bindWindowActions(h)
		d.bindTitleBar(h)
	})
	host.RefreshWindowControls(d.eng)
	resolveTitleBar()
	host.NotifyStateChange(d.eng)
}

func (d *windowEvents) bindDragControls(h *host.WindowControlsHost) {
	h.OnSetControlRegions = nil
	if target, ok := d.win.(backend.ControlRegionSetter); ok {
		h.OnSetControlRegions = func(regions []backend.ControlRegion) {
			d.setControlRegions(target, regions)
		}
	}
	if drag, ok := d.win.(backend.Dragger); ok {
		h.OnStartDrag = func() { d.main(drag.StartDrag) }
		h.OnStartResize = func(edge uint8) { d.startResize(drag, edge) }
	}
}

func (d *windowEvents) setControlRegions(
	target backend.ControlRegionSetter,
	regions []backend.ControlRegion,
) {
	regions = slices.Clone(regions)
	d.main(func() { target.SetControlRegions(regions) })
}

func (d *windowEvents) startResize(drag backend.Dragger, edge uint8) {
	d.main(func() { drag.StartResize(backend.ResizeEdge(edge)) })
}

func (d *windowEvents) bindWindowActions(h *host.WindowControlsHost) {
	h.OnClose = d.request
	if d.win.Capabilities().Has(backend.CapWindowState) {
		h.OnMinimize = func() { d.win.Minimize(ignoreAnswer) }
		h.OnToggleMaximize = d.toggleMaximize
	}
	if d.eng.Caps().Has(backend.CapWindowMenu) {
		h.OnShowWindowMenu = func(x, y float32) {
			d.win.ShowWindowMenu(geom.Point{X: x, Y: y}, ignoreAnswer)
		}
	}
}

func (d *windowEvents) toggleMaximize() {
	if host.ReadWindowControls(d.eng).Maximized {
		d.win.Restore(ignoreAnswer)
	} else {
		d.win.Maximize(ignoreAnswer)
	}
}

func (d *windowEvents) bindTitleBar(h *host.WindowControlsHost) {
	if rp, ok := d.win.(backend.Reporter); ok {
		h.SafeInset = rp.SafeInset()
		h.ControlsOnLeft = rp.ControlsOnLeft()
	}
	if d.eng.Caps().Has(backend.CapTitleBar) {
		h.OnSetTitleBarStyle = d.setTitleBarStyle
	}
}

func (d *windowEvents) setTitleBarStyle(style uint8, refused func()) {
	d.win.SetTitleBarStyle(backend.TitleBarStyle(style), func(applied bool) {
		if !applied && refused != nil {
			refused()
		}
	})
}

// wireTitleBarCaps drops the overlay-controls capability from windows that
// implement it but have no native controls to keep, such as frameless ones.
func wireTitleBarCaps(win backend.Window, eng *host.Window) {
	oc, ok := win.(backend.Reporter)
	if !ok || oc.HasOverlayControls() {
		return
	}
	eng.SetCaps(eng.Caps() &^ backend.CapOverlayControls)
}

// clearWindowControlsTargets detaches e's window-control host bindings.
func clearWindowControlsTargets(eng *host.Window) {
	host.ConfigureWindowControls(eng, func(h *host.WindowControlsHost) {
		h.OnStartDrag = nil
		h.OnStartResize = nil
		h.OnMinimize = nil
		h.OnToggleMaximize = nil
		h.OnClose = nil
		h.OnShowWindowMenu = nil
		h.OnSetTitleBarStyle = nil
		h.OnSetControlRegions = nil
		h.OnTitleBarSlots = nil
		h.OnMaximized = nil
		h.OnSafeInset = nil
		h.Maximized = false
		h.ControlsOnLeft = false
		h.SafeInset = geom.Edges{}
	})
}

func refreshBackdrop(win backend.Window, eng *host.Window) {
	if eng.IsClosed() {
		return
	}
	var caps backend.Caps
	if win != nil {
		caps = win.Capabilities()
	}
	eng.SetCaps(eng.Caps()&^backend.CapBackdrop | caps&backend.CapBackdrop)
	if !caps.Has(backend.CapBackdrop) {
		eng.SetBackdropActive(false)
	}
}

func ignoreAnswer(bool) {}

type nativeBackdrop struct {
	window backend.Window
	eng    *host.Window
}

func (h nativeBackdrop) SetBackdrop(b theme.Backdrop) {
	h.window.SetBackdrop(b, h.backdropApplied)
}

func (h nativeBackdrop) backdropApplied(active bool) {
	h.eng.PostMacro(func() {
		if !h.eng.IsClosed() {
			h.eng.SetBackdropActive(active)
		}
	})
}

// mainThemer applies color-scheme preferences to the native window on the app
// thread.
type mainThemer struct {
	target backend.Themer
	main   mainRunner
}

func (h mainThemer) SetColorSchemePreference(pref theme.Preference) {
	h.main(func() { h.target.SetColorSchemePreference(pref) })
}

// windowTheme is what the app thread read from a native window to bring an
// engine's theme and backdrop in line with it.
type windowTheme struct {
	win    backend.Window
	theme  Theme
	themer backend.Themer
}

func readWindowTheme(win backend.Window) windowTheme {
	st := windowTheme{win: win}
	if rp, ok := win.(backend.Reporter); ok {
		st.theme = rp.Theme()
		st.themer, _ = win.(backend.Themer)
	} else {
		st.theme = Theme{SystemScheme: win.ColorScheme()}.Normalized()
	}
	return st
}

func (st windowTheme) bind(eng *host.Window, main mainRunner) {
	if st.themer != nil {
		host.ConfigureThemeHost(eng, mainThemer{target: st.themer, main: main})
	}
	host.ConfigureBackdropHost(eng, nativeBackdrop{window: st.win, eng: eng})
	active := eng.Backdrop() != theme.BackdropOpaque &&
		st.win.Capabilities().Has(backend.CapBackdrop)
	host.SyncInitialTheme(eng, st.theme, active)
}

// syncWindowTheme reads the theme and backdrop of win, which must be done on
// the app thread, and binds eng's theme and backdrop hosts to it before eng's
// loop runs.
func syncWindowTheme(win backend.Window, eng *host.Window, main mainRunner) {
	readWindowTheme(win).bind(eng, main)
}
