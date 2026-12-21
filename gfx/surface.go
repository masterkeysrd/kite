package gfx

import (
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/style"
	internaldom "github.com/masterkeysrd/kite/internal/dom"
	"github.com/masterkeysrd/kite/internal/gfx/resolve"
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
	popupmenu "github.com/masterkeysrd/kite/internal/gfx/shell/popup"
)

// surface exposes the services shared by window, panel and popup handles.
type surface struct {
	listeners
	app *App
	// Retained document and owning application.
	host *runtime.Window

	destroyed atomic.Bool
	// State shared by the app and document loops.
	pinned          atomic.Bool
	focused         atomic.Bool
	appMenuWarned   atomic.Bool
	appMenuChecking atomic.Bool

	// popups owns the popup windows and the menu stack of the surface. It is
	// set before the surface's host loop starts and used on that loop.
	popups atomic.Pointer[popupmenu.Manager]

	// liveMu orders live setters: a setter records its value and queues its
	// native call while holding it, so native calls run in the order values
	// were recorded and the last setter called is the last one applied.
	liveMu sync.Mutex

	mu sync.Mutex
	// Native binding and requested presentation, protected by mu.
	win        backend.Window
	opts       backend.WindowOptions
	ctxMenu    Presentation
	appMenu    AppMenuForm
	tbControls Presentation
	// tbArea is the requested titlebar area. opts holds the applied one,
	// which a backend that cannot switch chrome at runtime keeps unchanged.
	tbArea     TitleBarArea
	opacity    float32
	opacitySet bool
	last       WindowState

	// maxW and maxH are the requested maximum content size; zero is no limit.
	maxW, maxH float32
	// frame holds the latest platform snapshot and monitor information.
	frame frameCache
	// pending holds operations asked for before the native window exists.
	pending []func()

	window *WindowHandle
	// Exactly one handle owns the surface.
	panel             *PanelHandle
	popup             *PopupHandle
	popupPolicy       popupPolicy
	overlays          []*PopupHandle
	syncingAutoHeight atomic.Bool
	session           *windowEvents
	opening           pendingOpen
}

func newSurface(
	app *App,
	eng *runtime.Window,
	opts backend.WindowOptions,
	cfg WindowConfig,
) *surface {
	s := &surface{
		listeners:  eng,
		app:        app,
		host:       eng,
		opts:       opts,
		appMenu:    cfg.AppMenu,
		ctxMenu:    cfg.ContextMenu.Presentation,
		tbControls: cfg.TitleBar.Controls,
		tbArea:     backend.TitleBarAreaOf(opts),
	}
	internaldom.BindOwner(eng, s.checkRegistration)
	runtime.ConfigureStateNotifier(eng, s.notify)
	runtime.SetOwner(eng, s)
	s.last = s.State()
	return s
}

// NewEventTarget creates a standalone target on the retained window loop.
func (s *surface) NewEventTarget() dom.EventTarget { return s.host.NewEventTarget() }

// NewAbortController creates a controller bound to this surface's loop.
func (s *surface) NewAbortController() dom.AbortController { return s.host.NewAbortController() }

// AbortedSignal creates an already-aborted signal without firing an event.
func (s *surface) AbortedSignal(reason ...error) dom.AbortSignal {
	return s.host.AbortedSignal(reason...)
}

// TimeoutSignal schedules an abort using this surface's clock.
func (s *surface) TimeoutSignal(d time.Duration) dom.AbortSignal {
	return s.host.TimeoutSignal(d)
}

// AnySignal follows the first input that aborts on the surface loop.
func (s *surface) AnySignal(signals ...dom.AbortSignal) dom.AbortSignal {
	return s.host.AnySignal(signals...)
}

// NewCloseWatcher creates a watcher for this surface's close requests.
func (s *surface) NewCloseWatcher(opts dom.CloseWatcherOptions) dom.CloseWatcher {
	return s.host.NewCloseWatcher(opts)
}

// NewResizeObserver creates an observer of element sizes in this surface.
func (s *surface) NewResizeObserver(cb dom.ResizeObserverCallback) dom.ResizeObserver {
	return s.host.NewResizeObserver(cb)
}

// NewIntersectionObserver creates an observer of element visibility in this
// surface.
func (s *surface) NewIntersectionObserver(
	cb dom.IntersectionObserverCallback,
	options dom.IntersectionObserverInit,
) (dom.IntersectionObserver, error) {
	return s.host.NewIntersectionObserver(cb, options)
}

// NewMutationObserver creates an observer of this surface's document.
func (s *surface) NewMutationObserver(cb dom.MutationCallback) dom.MutationObserver {
	return s.host.NewMutationObserver(cb)
}

func (s *surface) checkRegistration() {
	if s.app == nil || !s.app.running.Load() {
		return
	}
	if s.isOpen() {
		runtime.Loop(s.host).AssertInTask()

		return
	}

	s.app.checkRegistration()
}

// SurfaceConfig holds the live settings an app last asked a window, panel or popup
// for. They can differ from [WindowState], which holds what the backend
// actually applied after capability fallbacks.
type SurfaceConfig struct {
	// Title is the requested window title.
	Title string
	// TitleBar is the requested titlebar area and window controls
	// presentation.
	TitleBar TitleBarConfig
	// Size is the requested content size in logical points.
	Size Size
	// MinSize is the requested smallest content size; a zero axis means no
	// limit.
	MinSize Size
	// MaxSize is the requested largest content size; a zero axis means no
	// limit.
	MaxSize Size
	// Resizable is the requested user resizability.
	Resizable bool
	// AlwaysOnTop is the requested floating state.
	AlwaysOnTop bool
	// Opacity is the requested whole-window opacity in [0, 1].
	Opacity float32
	// Backdrop is the requested native backdrop.
	Backdrop Backdrop
	// ColorSchemePreference is the requested appearance override.
	ColorSchemePreference Preference
	// AppMenu is the requested in-window form.
	AppMenu AppMenuForm
	// AppMenuConfig is the requested application menu configuration.
	AppMenuConfig AppMenuConfig
	// ContextMenu is the requested context menu configuration.
	ContextMenu ContextMenuConfig
	// Pinned is the requested panel pin state; always false for windows.
	Pinned bool
}

// Config returns the settings the app last asked for. It is safe to call from
// any goroutine.
func (s *surface) Config() SurfaceConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	opacity := float32(1)
	if s.opacitySet {
		opacity = s.opacity
	}
	return SurfaceConfig{
		Title: s.opts.Title,
		TitleBar: TitleBarConfig{
			Area:     s.tbArea,
			Controls: s.tbControls,
		},
		Size:                  Size{Width: s.opts.Width, Height: s.opts.Height},
		MinSize:               Size{Width: s.opts.MinWidth, Height: s.opts.MinHeight},
		MaxSize:               Size{Width: s.maxW, Height: s.maxH},
		Resizable:             s.opts.Resizable,
		AlwaysOnTop:           s.opts.AlwaysOnTop,
		Opacity:               opacity,
		Backdrop:              s.opts.Backdrop,
		ColorSchemePreference: s.opts.ColorSchemePreference,
		AppMenu:               s.appMenu,
		AppMenuConfig: AppMenuConfig{
			PopupSurface: s.popupPolicy.bar,
		},
		ContextMenu: ContextMenuConfig{
			Presentation: s.ctxMenu, PopupSurface: s.popupPolicy.context,
		},
		Pinned: s.pinned.Load(),
	}
}

// Capabilities returns the latest backend capabilities from any goroutine.
func (s *surface) Capabilities() backend.Caps {
	if s.destroyed.Load() {
		return 0
	}
	return s.host.Caps()
}

// Document returns the surface's DOM document.
func (s *surface) Document() dom.Document {
	if s.destroyed.Load() {
		return nil
	}
	return s.host.Document()
}

// Window is a document-owning GFX surface.
type Window interface {
	dom.Host
	// Body returns the document body during setup or on the window loop.
	// Close keeps the body and its children. Destroy makes Body return nil.
	Body() dom.Element
	// Capabilities reports the latest window capabilities from any goroutine.
	Capabilities() backend.Caps
}

var _ dom.Host = (*WindowHandle)(nil)
var _ dom.Host = (*PanelHandle)(nil)
var _ dom.Host = (*PopupHandle)(nil)
var _ Window = (*WindowHandle)(nil)
var _ Window = (*PanelHandle)(nil)

func (s *surface) ownerWindow() Window {
	if s.window != nil {
		return s.window
	}
	if s.popup != nil {
		return s.popup
	}
	return s.panel
}

// ViewportSize returns the viewport on the host loop, or the zero size after
// destruction.
func (s *surface) ViewportSize() geom.Size {
	if s.destroyed.Load() {
		return geom.Size{}
	}

	return s.host.ViewportSize()
}

// GetComputedStyle returns a copy of n's resolved style, or false if absent.
// Call on the document loop. It may refresh pending style and layout.
func (s *surface) GetComputedStyle(n dom.Node) (style.Computed, bool) {
	if s.destroyed.Load() {
		return style.Computed{}, false
	}
	if s.popup != nil && s.popup.overlay != nil {
		return s.popup.owner.Load().host.GetComputedStyle(n)
	}

	return s.host.GetComputedStyle(n)
}

// Body returns the document body during setup and on the window loop.
// It survives Close and returns nil after Destroy.
func (s *surface) Body() dom.Element {
	if doc := s.Document(); doc != nil {
		return doc.Body()
	}
	return nil
}

// OnReadyToShow is shorthand for AddEventListener(event.EventReadyToShow, ...).
// It fires for the first retained frame of each Open.
func (s *surface) OnReadyToShow(fn event.Listener) {
	s.AddEventListener(event.EventReadyToShow, fn)
}

// OnCloseRequested is shorthand for AddEventListener(event.EventCloseRequest, ...).
// Call PreventDefault to refuse a user or quit request.
func (s *surface) OnCloseRequested(fn event.Listener) {
	s.AddEventListener(event.EventCloseRequest, fn)
}

// OnStateChange is shorthand for AddEventListener(event.EventStateChange, ...).
// The returned function removes the listener.
func (s *surface) OnStateChange(fn func(WindowState, Changed)) (cancel func()) {
	return s.AddEventListener(event.EventStateChange, func(ev event.Event) {
		change := ev.(*WindowStateEvent)
		fn(change.State, change.Changed)
	}).Cancel
}

// OnFrameRendered registers a callback on the document loop after each frame.
func (s *surface) OnFrameRendered(fn func()) {
	if fn != nil && !s.destroyed.Load() {
		s.host.OnFrameRendered(fn)
	}
}

// AriaNotify forwards an announcement to the window host.
func (s *surface) AriaNotify(announcement string, opts dom.AriaNotifyOptions) {
	if s.destroyed.Load() {
		return
	}

	s.host.AriaNotify(announcement, opts)
}

// RequestAnimationFrame queues a one-shot callback and returns its cancellation.
func (s *surface) RequestAnimationFrame(fn func(time.Time)) func() {
	if s.destroyed.Load() {
		return func() {}
	}
	return s.host.RequestAnimationFrame(fn)
}

// Theme returns the surface's current resolved [Theme].
func (s *surface) Theme() Theme {
	return s.host.Theme()
}

// State returns the surface's actual state. It is safe to call from any
// goroutine.
func (s *surface) State() WindowState {
	ctrl := runtime.ReadWindowControls(s.host)
	st, requested, area, opened := s.frameState()
	st.ContextMenu = s.resolveContextMenu(requested, false)
	st.TitleBar = s.titleBarState(ctrl, area, opened)
	st.Visible = s.host.Visible()
	st.Focused = s.focused.Load()
	if s.app == nil && st.Display == DisplayStateUnknown && ctrl.Maximized {
		st.Display = DisplayStateMaximized
	}
	st.Opacity = runtime.Opacity(s.host)
	st.Backdrop = s.host.EffectiveBackdrop()
	st.ColorScheme = s.host.Theme().Scheme
	st.SafeInset = ctrl.SafeInset
	if ctrl.ControlsOnLeft {
		st.ControlsSide = ControlsLeft
	}
	st.AppMenu, st.AppMenuForm = s.menuState()
	st.Pinned = s.pinned.Load()
	return st
}

func (s *surface) frameState() (WindowState, Presentation, TitleBarArea, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, h, scale := runtime.ReportedViewport(s.host)
	st := WindowState{
		Title:       s.opts.Title,
		AlwaysOnTop: s.opts.AlwaysOnTop,
		MinSize:     Size{Width: s.opts.MinWidth, Height: s.opts.MinHeight},
		MaxSize:     Size{Width: s.maxW, Height: s.maxH},
		Resizable:   s.opts.Resizable,
	}
	st.Size = Size{Width: w, Height: h}
	st.Scale = scale
	s.frame.fill(&st)
	return st, s.ctxMenu, backend.TitleBarAreaOf(s.opts), s.win != nil
}

func (s *surface) titleBarState(
	ctrl runtime.WindowControlsState,
	area TitleBarArea,
	opened bool,
) TitleBarConfig {
	if !opened && s.app != nil {
		controls, _ := s.resolveTitleBarControls(area)
		return TitleBarConfig{Area: area, Controls: controls}
	}
	if ctrl.TitleBarArea == TitleBarAreaNative {
		ctrl.TitleBarControls = PresentNative
	}
	return TitleBarConfig{Area: ctrl.TitleBarArea, Controls: ctrl.TitleBarControls}
}

func (s *surface) applyFrame(update runtime.WindowUpdate) {
	f := update.Frame
	runtime.ConfigureWindowControls(s.host, func(h *runtime.WindowControlsDriver) {
		h.Maximized = f.State == backend.DisplayStateMaximized
	})
	s.mu.Lock()
	s.frame.position, s.frame.positionKnown = f.Position, f.PositionKnown
	s.frame.state = f.State
	s.mu.Unlock()
	runtime.ApplyVisibility(s.host, update)
	s.publish(update)
}

func (s *surface) notify() {
	s.publish(runtime.WindowUpdate{})
}

func (s *surface) publish(update runtime.WindowUpdate) {
	if s.destroyed.Load() || s.app != nil && !s.isOpen() {
		return
	}
	next := s.State()
	s.mu.Lock()
	changed := diffState(s.last, next)
	if changed == 0 {
		s.mu.Unlock()
		return
	}
	s.last = next
	s.mu.Unlock()

	runtime.DeliverToHost(s.host, newWindowStateEvent(next, changed, update))
}

// menus returns the popup manager for this surface, or nil while closed.
func (s *surface) menus() *popupmenu.Manager { return s.popups.Load() }

func (s *surface) isOpen() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.win != nil || s.popup != nil && s.popup.owner.Load() != nil
}

func (s *surface) nativeWindow() backend.Window {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.win
}

// mainDo runs fn on the app thread, which owns the native windows. A surface
// with no app runs it at once.
func (s *surface) mainDo(fn func()) {
	if s.app == nil {
		fn()
		return
	}
	s.app.schedule(fn)
}

// native runs fn with the native window on the app thread. It does nothing
// while the surface is not open.
func (s *surface) native(fn func(win backend.Window)) {
	win := s.nativeWindow()
	if win == nil {
		return
	}
	s.mainDo(func() { fn(win) })
}

// notifyHost reports the state on the surface's host loop.
func (s *surface) notifyHost() {
	if s.isOpen() {
		s.host.PostMacro(s.notify)
		return
	}
	s.notify()
}

// recordThenPost runs record and, when it returns true, posts fn like
// [surface.post]. On an open surface both happen under liveMu, so concurrent
// setters apply in the order they recorded their values.
func (s *surface) recordThenPost(record func() bool, fn func()) {
	if s.destroyed.Load() {
		return
	}
	s.liveMu.Lock()
	if s.isOpen() {
		if record() {
			s.host.PostMacro(fn)
		}
		s.liveMu.Unlock()
		return
	}
	s.liveMu.Unlock()
	if record() {
		fn()
	}
}

func (s *surface) warn(field, message string) {
	if s.app != nil && s.app.res != nil {
		s.app.res.Warn(field, message)
	}
}

func (s *surface) liveSpec() resolve.SurfaceSpec {
	s.mu.Lock()
	spec := resolve.SpecFromOptions(s.opts)
	spec.TitleBarControls = s.tbControls
	spec.MaxWidth, spec.MaxHeight = s.maxW, s.maxH
	s.mu.Unlock()
	_, withRenderer := runtime.TitleBarSlots(s.host)
	spec.TitleBarRenderer = withRenderer > 0
	spec.Opacity = runtime.Opacity(s.host)
	return spec
}

// resolveTitleBarControls applies the resolution rules to the requested
// window controls presentation for area. Before the window opens the backend
// capabilities are unknown, so the platform convention stands in for them.
func (s *surface) resolveTitleBarControls(area TitleBarArea) (Presentation, *resolve.Warning) {
	s.mu.Lock()
	requested := s.tbControls
	opened := s.win != nil
	s.mu.Unlock()
	_, withRenderer := runtime.TitleBarSlots(s.host)
	if !opened && s.app != nil {
		nativeKept := area == TitleBarAreaOverlay &&
			s.app.traits().TitleBarChrome == backend.TitleBarChromeMacOS
		if area == TitleBarAreaNative {
			return PresentNative, nil
		}
		return resolve.ResolvePresentation(
			"TitleBar", requested, withRenderer > 0, true, nativeKept,
		)
	}
	caps := s.host.Caps()
	if s.app != nil && s.app.res != nil {
		return s.app.res.ResolveTitleBarControls(area, requested, withRenderer > 0, caps)
	}
	if area == TitleBarAreaNative {
		return PresentNative, nil
	}
	return resolve.ResolvePresentation(
		"TitleBar", requested, withRenderer > 0, true,
		area == TitleBarAreaOverlay && caps.Has(backend.CapOverlayControls),
	)
}

// syncTitleBar resolves the titlebar again, hands it to the engine so mounted
// titlebar slots follow, and records a warning when a requested native
// control fell back to Kite's. It runs when the window opens, when the
// titlebar is set, and when a titlebar slot mounts or unmounts.
func (s *surface) syncTitleBar() {
	s.mu.Lock()
	area := backend.TitleBarAreaOf(s.opts)
	s.mu.Unlock()
	controls, warn := s.resolveTitleBarControls(area)
	if warn != nil {
		s.warn(warn.Field, warn.Message)
	}
	runtime.SetTitleBarResolution(s.host, area, controls)
}

// resolveContextMenu applies the resolution rules to requested for this
// surface's backend capabilities. hasRenderer reports that a renderer was
// found by the renderer lookup.
func (s *surface) resolveContextMenu(requested Presentation, hasRenderer bool) Presentation {
	caps := s.host.Caps()
	if s.app != nil && s.app.res != nil {
		res, _ := s.app.res.ResolveContextMenu(requested, hasRenderer, caps)
		return res
	}
	res, _ := resolve.ResolvePresentation(
		"ContextMenu", requested, hasRenderer, false, caps.Has(backend.CapContextMenu),
	)
	return res
}

// contextMenuResolver returns the function the engine calls to decide, for each
// menu it opens, whether the OS or Kite handles it.
func (s *surface) contextMenuResolver() func(hasRenderer bool) Presentation {
	return func(hasRenderer bool) Presentation {
		return s.resolveContextMenu(s.requestedContextMenu(), hasRenderer)
	}
}

func (s *surface) requestedContextMenu() Presentation {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.ctxMenu
}

func (s *surface) menuState() (Presentation, AppMenuForm) {
	s.mu.Lock()
	form, win := s.appMenu, s.win
	s.mu.Unlock()
	caps := s.host.Caps()
	res := resolve.New(s.Platform().Traits())
	if s.app != nil {
		res = s.app.res
		if win == nil && s.app.traits().AppMenuHostedByOS {
			caps |= backend.CapAppMenu
		}
	}
	pres := PresentManaged
	if caps.Has(backend.CapAppMenu) {
		pres = PresentNative
	}
	return pres, res.ResolveAppMenu(form, caps)
}

func (s *surface) syncAppMenu() {
	if s.window == nil {
		return
	}
	pres, form := s.menuState()
	runtime.SetAppMenuForm(s.host, form)
	runtime.SetAppMenuPresentation(s.host, pres)
}

// checkAppMenuSlot records one warning when the window's application menu is
// registered and managed but no [AppMenu] slot is mounted, because users can
// then reach it only through its shortcuts. It runs after each frame until it
// warns.
func (s *surface) checkAppMenuSlot() {
	if s.appMenuWarned.Load() || !s.appMenuUnreachable() {
		return
	}
	if s.appMenuChecking.Swap(true) {
		return
	}
	time.AfterFunc(appMenuSlotGrace, func() {
		s.host.PostMacro(s.warnMissingMenuSlot)
	})
}

func (s *surface) warnMissingMenuSlot() {
	s.appMenuChecking.Store(false)
	if s.appMenuUnreachable() && s.appMenuWarned.CompareAndSwap(false, true) {
		s.warn("AppMenu", "managed app menu but no AppMenu slot is mounted: "+
			"the menu is reachable only through its shortcuts")
	}
}

// appMenuSlotGrace is how long a window may show a managed app menu without a
// slot before the warning is recorded, so a slot mounted right after the first
// frame does not trigger it.
const appMenuSlotGrace = 150 * time.Millisecond

func (s *surface) appMenuUnreachable() bool {
	if runtime.AppMenuHosted(s.host) || runtime.AppMenuForm(s.host) == AppMenuNone ||
		s.host.AppMenu().IsEmpty() {
		return false
	}
	mounted, _ := runtime.AppMenuSlots(s.host)
	return mounted == 0
}

// resolveLive validates a live change against this surface's own backend
// capabilities. Before the window opens they are unknown, so only validity is
// checked then; [App.warnSurfaceFallbacks] applies the fallbacks on open.
func (s *surface) resolveLive(field string, spec resolve.SurfaceSpec) (resolve.SurfaceSpec, bool) {
	if s.app == nil || s.app.res == nil {
		return spec, true
	}
	if !s.isOpen() {
		return s.app.res.ResolveUnopened(field, spec)
	}
	return s.app.res.ResolveLive(field, spec, s.host.Caps())
}

// Platform provides app-wide OS services. Its methods are safe on any goroutine.
type Platform interface {
	// Clipboard returns the W3C clipboard bound to this surface's host, or
	// nil without a provider.
	Clipboard() Clipboard
	// ClipboardProvider returns the raw clipboard the app shares across its
	// surfaces, or nil without one.
	ClipboardProvider() ClipboardProvider
	// Traits returns the backend's operating system conventions.
	Traits() backend.Traits
	// SupportsTray reports the latest native tray availability after startup.
	SupportsTray() bool
}

var _ Platform = (*runtime.PlatformServices)(nil)

// Host is the GFX form of [dom.Host], the window, panel or popup presenting
// a document. Use [HostOf] during setup or on the document loop to resolve
// the typed host, or [WindowOf] and [PanelOf] for role-specific features.
type Host interface {
	dom.Host
	// GetComputedStyle returns a copy of n's resolved style, or false if absent.
	// Call on the document loop. It may refresh pending style and layout.
	GetComputedStyle(n dom.Node) (style.Computed, bool)
	// App binds app actions to this document loop.
	App() AppBridge
	// State returns the latest snapshot from any goroutine.
	State() WindowState
	// Theme returns the resolved theme on the document loop.
	Theme() Theme
	// ColorScheme returns the effective scheme on the document loop.
	ColorScheme() ColorScheme
	// Platform returns shared OS services from any goroutine.
	Platform() Platform
	// ShowContextMenu opens a menu at logical coordinates on the document loop.
	ShowContextMenu(Menu, Point, ContextMenuOptions)
}

var _ Host = (*WindowHandle)(nil)
var _ Host = (*PanelHandle)(nil)
var _ Host = (*PopupHandle)(nil)

// HostOf returns the window, panel or popup that owns n, or nil outside GFX.
// Call during setup or on the document loop. Use [WindowOf] or [PanelOf]
// when the feature requires a specific kind of handle.
func HostOf(n dom.Node) Host {
	if s := surfaceOf(n); s != nil {
		if s.window != nil {
			return s.window
		}
		if s.panel != nil {
			return s.panel
		}

		return s.popup
	}

	return nil
}

// ColorScheme returns the surface's effective color scheme.
func (s *surface) ColorScheme() ColorScheme { return s.host.ColorScheme() }

// Platform returns the app's shared OS services from any goroutine.
func (s *surface) Platform() Platform { return s.host.Platform() }

func surfaceOf(n dom.Node) *surface {
	if n == nil {
		return nil
	}
	doc, ok := n.(dom.Document)
	if !ok {
		doc = n.OwnerDocument()
	}
	if doc == nil {
		return nil
	}
	eng, ok := runtime.FromDocument(doc)
	if !ok || eng == nil {
		return nil
	}
	if s, ok := runtime.Owner(eng).(*surface); ok {
		if len(s.overlays) != 0 {
			for node := n; node != nil; node = node.Parent() {
				if popup := runtime.OverlayHost(node); popup != nil {
					return runtime.Owner(popup).(*surface)
				}
			}
		}
		return s
	}
	bare := &surface{listeners: eng, host: eng}
	bare.opts.Resizable = true
	bare.window = &WindowHandle{managedSurface: managedSurface{bare}}
	got, _ := runtime.ClaimOwner(eng, bare).(*surface)
	if got == bare {
		runtime.ConfigureStateNotifier(eng, bare.notify)
		bare.last = bare.State()
	}
	return got
}

// WindowOf returns the handle of the window whose document contains n, or nil
// when n is not inside a window: for example inside a panel (see [PanelOf]) or
// in a terminal app. Inside a headless engine it returns a handle with no
// native window behind it.
func WindowOf(n dom.Node) *WindowHandle {
	if s := surfaceOf(n); s != nil {
		return s.window
	}
	return nil
}

// PanelOf returns the handle of the panel whose document contains n, or nil
// when n is not inside a panel.
func PanelOf(n dom.Node) *PanelHandle {
	if s := surfaceOf(n); s != nil {
		return s.panel
	}
	return nil
}

// SetBackdrop requests a native backdrop material, [BackdropTransparent] for a
// see-through surface, or [BackdropOpaque] for an opaque one. The change goes
// through the same validation and fallbacks as the config: where the backend
// has no backdrop support the surface stays opaque and a warning is recorded
// (see [App.ResolvedConfig]), and an unknown value is ignored with a warning.
// The backdrop in effect is [WindowState.Backdrop].
//
// It may be called from any goroutine; the change is applied on the platform
// thread.
func (s *surface) SetBackdrop(b Backdrop) {
	spec := s.liveSpec()
	spec.Backdrop = b
	res, ok := s.resolveLive("Backdrop", spec)
	if !ok {
		return
	}
	s.recordThenPost(func() bool {
		s.mu.Lock()
		s.opts.Backdrop = b
		s.mu.Unlock()
		return true
	}, func() {
		s.host.SetBackdrop(res.Backdrop)
		s.notify()
	})
}

// SetColorSchemePreference overrides the OS appearance for this surface and
// synchronizes its native chrome. An unknown preference is ignored and
// recorded as a warning. It may be called from any goroutine.
func (s *surface) SetColorSchemePreference(pref Preference) {
	spec := s.liveSpec()
	spec.ColorSchemePreference = pref
	if res, ok := s.resolveLive("ColorSchemePreference", spec); ok {
		s.applyColorSchemePreference(res.ColorSchemePreference)
	}
}

func (s *surface) applyColorSchemePreference(pref Preference) {
	s.recordThenPost(func() bool {
		s.mu.Lock()
		s.opts.ColorSchemePreference = pref
		s.mu.Unlock()
		return true
	}, func() {
		s.host.SetColorSchemePreference(pref)
		s.notify()
	})
}

// SetOpacity sets the whole-window opacity, clamped to [0, 1]. The OS applies
// it natively where supported (NSWindow.setAlphaValue:, WS_EX_LAYERED,
// _NET_WINDOW_OPACITY, canvas.style.opacity); otherwise the engine fades the
// rendered scene client-side and records a warning. The value in effect is
// [WindowState.Opacity].
//
// NaN is invalid: it is ignored and recorded as a warning (see
// [App.ResolvedConfig]). It may be called from any goroutine.
func (s *surface) SetOpacity(opacity float32) {
	spec := s.liveSpec()
	spec.Opacity = resolve.ClampOpacity(opacity)
	res, ok := s.resolveLive("Opacity", spec)
	if !ok {
		return
	}
	s.recordThenPost(func() bool {
		s.mu.Lock()
		s.opacity, s.opacitySet = res.Opacity, true
		s.mu.Unlock()
		return true
	}, func() {
		runtime.SetOpacity(s.host, res.Opacity)
		s.notify()
	})
}

// wireWindowOpacityTarget binds native opacity when supported. The window
// dispatches the fade and returns its answer to the engine's loop.
func wireWindowOpacityTarget(win backend.Window, eng *runtime.Window) {
	if win.Capabilities().Has(backend.CapOpacity) {
		runtime.ConfigureOpacityDriver(eng, &runtime.OpacityDriver{
			OnSetTransparency: win.SetTransparency,
		})
	} else {
		runtime.ConfigureOpacityDriver(eng, nil)
	}
}

// clearWindowOpacityTarget detaches eng's native opacity target bindings and
// restores fully opaque state.
func clearWindowOpacityTarget(eng *runtime.Window) {
	runtime.ConfigureOpacityDriver(eng, nil)
	runtime.ResetOpacity(eng)
}

// frameCache holds what the native window last reported about its frame:
// where it is, which monitor it is on, and whether it is minimized or
// fullscreen. surface.mu guards it.
type frameCache struct {
	position      Point
	positionKnown bool
	display       DisplayInfo
	displayKnown  bool
	state         backend.DisplayState
}

func (c *frameCache) fill(st *WindowState) {
	st.Position, st.PositionKnown = c.position, c.positionKnown
	st.Monitor, st.MonitorKnown = c.display, c.displayKnown
	st.Display = c.state
}

// refreshFrame reads the frame state from the native window into the cache.
// It must run on the platform thread and does not notify.
func (s *surface) refreshFrame() {
	win := s.nativeWindow()
	if win == nil {
		return
	}
	f := readNativeFrame(win, s.host.Caps())
	if t, ok := win.(backend.Reporter); ok {
		inset := t.SafeInset()
		runtime.ConfigureWindowControls(s.host, func(h *runtime.WindowControlsDriver) {
			if h.OnSafeInset == nil {
				h.SafeInset = inset
			}
		})
	}
	s.mu.Lock()
	f.state = s.frame.state
	s.frame = f
	s.mu.Unlock()
}

func readNativeFrame(win backend.Window, caps backend.Caps) frameCache {
	var f frameCache
	if t, ok := win.(backend.Positioner); ok && caps.Has(backend.CapWindowPosition) {
		if p, known := t.Position(); known {
			f.position, f.positionKnown = p, true
		}
	}
	if t, ok := win.(backend.Reporter); ok && caps.Has(backend.CapDisplay) {
		if d, known := t.Display(); known {
			f.display, f.displayKnown = d, true
		}
	}
	return f
}

// postNative runs fn on the app thread, which owns the native window. Before
// the native window exists the call waits and runs once the window opens; a
// surface with no app never opens, so there the call is dropped. fn must leave
// the document to the host loop: it reports through [surface.notifyHost].
func (s *surface) postNative(fn func()) {
	if s.destroyed.Load() {
		return
	}
	s.mu.Lock()
	if s.win == nil {
		if s.app != nil {
			s.pending = append(s.pending, fn)
		}
		s.mu.Unlock()
		return
	}
	s.mu.Unlock()
	s.app.schedule(fn)
}

// flushPending runs the operations asked for before the window opened. It
// runs on the platform thread right after the window is wired.
func (s *surface) flushPending() {
	s.mu.Lock()
	fns := s.pending
	s.pending = nil
	s.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// supports reports whether the native window has every capability in need.
// An unsupported operation is recorded as a warning on field.
func (s *surface) supports(field string, need backend.Caps, what string) bool {
	caps := s.host.Caps()
	if s.app != nil && s.app.res != nil {
		return s.app.res.RequireCaps(field, caps, need, what)
	}
	if caps.Has(need) {
		return true
	}
	s.warn(field, what+" is not supported by this backend → ignored")
	return false
}

// liveChange describes one live setter: the requested value to record, how
// to take it back, and the native call that applies it.
type liveChange struct {
	field string
	// need is the capability the backend must report.
	need backend.Caps
	// what names the operation in the unsupported warning.
	what string
	// commit records the requested value; it may be nil.
	commit func()
	// undo restores the previous value when the backend turns out not to
	// support the change; it may be nil.
	undo func()
	// apply performs the change on the native window.
	apply func(win backend.Window)
}

// applyLive records a requested change and applies it on the platform thread.
// On an open window an unsupported change is ignored with a warning and
// nothing is recorded. Before the window opens the value is recorded and the
// change waits for it; if the backend then lacks support the record is undone.
// The outcome shows in State and in one state change event.
func (s *surface) applyLive(c liveChange) {
	if s.destroyed.Load() {
		return
	}
	opened := s.isOpen()
	if opened && !s.supports(c.field, c.need, c.what) {
		return
	}
	s.liveMu.Lock()
	defer func() {
		s.liveMu.Unlock()
		if !opened {
			s.notify()
		}
	}()
	if c.commit != nil {
		c.commit()
	}
	s.postNative(func() { s.applyNativeChange(c) })
}

func (s *surface) applyNativeChange(c liveChange) {
	win := s.nativeWindow()
	if win == nil {
		return
	}
	if !s.supports(c.field, c.need, c.what) {
		if c.undo != nil {
			c.undo()
		}
		s.notifyHost()
		return
	}
	c.apply(win)
	s.refreshAfterCommand()
}

// refreshAfterCommand reads the frame state once the native window has run
// the command just issued, and reports it on the host loop. Commands accepted
// before a PollEvents call have run when it returns ([backend.Backend]), so
// the read happens right after the next poll. It runs on the app thread.
func (s *surface) refreshAfterCommand() {
	refresh := func() {
		s.refreshFrame()
		s.notifyHost()
	}
	if s.app == nil || !s.app.running.Load() {
		refresh()
		return
	}
	s.app.afterNextPoll(refresh)
}

func (s *surface) sizeLimits() (minW, minH, maxW, maxH float32) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.opts.MinWidth, s.opts.MinHeight, s.maxW, s.maxH
}

// SetSize resizes the content area to size, in logical points. A size that
// is not finite and positive is ignored and recorded as a warning (see
// [App.ResolvedConfig]), and so is a resize on a backend without window
// sizing. The backend reports the size it applied as [WindowState.Size], which
// may arrive after the call returns. It may be called from any goroutine.
func (s *surface) SetSize(size Size) {
	spec := s.liveSpec()
	spec.Width, spec.Height = size.Width, size.Height
	if _, ok := s.resolveLive("Size", spec); !ok {
		return
	}
	if size.Width == 0 || size.Height == 0 {
		s.warn("Size", "invalid value ignored: size must be positive")
		return
	}
	if p := s.popup; p != nil && p.menu == nil {
		s.mu.Lock()
		s.opts.Width, s.opts.Height = size.Width, size.Height
		s.mu.Unlock()
		p.Post(p.syncPopupSize)
		return
	}
	var prev Size
	s.applyLive(liveChange{
		field: "Size",
		need:  backend.CapWindowSize,
		what:  "resizing the window",
		commit: func() {
			s.mu.Lock()
			prev = Size{Width: s.opts.Width, Height: s.opts.Height}
			s.opts.Width, s.opts.Height = size.Width, size.Height
			s.mu.Unlock()
		},
		undo: func() {
			s.mu.Lock()
			s.opts.Width, s.opts.Height = prev.Width, prev.Height
			s.mu.Unlock()
		},
		apply: func(win backend.Window) {
			win.SetContentSize(size.Width, size.Height)
		},
	})
}

// SetMinSize sets the smallest content size the user can resize to. A zero
// axis means no limit. A negative or non-finite value, or a minimum larger
// than the maximum, is ignored and recorded as a warning. The limit in effect
// is [WindowState.MinSize]. It may be called from any goroutine.
func (s *surface) SetMinSize(size Size) {
	spec := s.liveSpec()
	spec.MinWidth, spec.MinHeight = size.Width, size.Height
	if _, ok := s.resolveLive("MinSize", spec); !ok {
		return
	}
	var prev Size
	s.applyLive(liveChange{
		field: "MinSize",
		need:  backend.CapWindowSize,
		what:  "limiting the window size",
		commit: func() {
			s.mu.Lock()
			prev = Size{Width: s.opts.MinWidth, Height: s.opts.MinHeight}
			s.opts.MinWidth, s.opts.MinHeight = size.Width, size.Height
			s.mu.Unlock()
		},
		undo: func() {
			s.mu.Lock()
			s.opts.MinWidth, s.opts.MinHeight = prev.Width, prev.Height
			s.mu.Unlock()
		},
		apply: s.applySizeLimits,
	})
}

// SetMaxSize sets the largest content size the user can resize to. A zero
// axis means no limit. A negative or non-finite value, or a maximum smaller
// than the minimum, is ignored and recorded as a warning. The limit in effect
// is [WindowState.MaxSize]. It may be called from any goroutine.
func (s *surface) SetMaxSize(size Size) {
	spec := s.liveSpec()
	spec.MaxWidth, spec.MaxHeight = size.Width, size.Height
	if _, ok := s.resolveLive("MaxSize", spec); !ok {
		return
	}
	var prev Size
	s.applyLive(liveChange{
		field: "MaxSize",
		need:  backend.CapWindowSize,
		what:  "limiting the window size",
		commit: func() {
			s.mu.Lock()
			prev = Size{Width: s.maxW, Height: s.maxH}
			s.maxW, s.maxH = size.Width, size.Height
			s.mu.Unlock()
		},
		undo: func() {
			s.mu.Lock()
			s.maxW, s.maxH = prev.Width, prev.Height
			s.mu.Unlock()
		},
		apply: s.applySizeLimits,
	})
}

func (s *surface) applySizeLimits(win backend.Window) {
	if t, ok := win.(backend.Resizer); ok {
		minW, minH, maxW, maxH := s.sizeLimits()
		t.SetSizeLimits(minW, minH, maxW, maxH)
	}
}

// SetResizable allows or forbids the user to resize the window. The value in
// effect is [WindowState.Resizable]. It may be called from any goroutine.
func (s *surface) SetResizable(resizable bool) {
	var prev bool
	s.applyLive(liveChange{
		field: "Resizable",
		need:  backend.CapWindowSize,
		what:  "changing whether the window is resizable",
		commit: func() {
			s.mu.Lock()
			prev, s.opts.Resizable = s.opts.Resizable, resizable
			s.mu.Unlock()
		},
		undo: func() {
			s.mu.Lock()
			s.opts.Resizable = prev
			s.mu.Unlock()
		},
		apply: func(win backend.Window) {
			if t, ok := win.(backend.Resizer); ok {
				t.SetResizable(resizable)
			}
		},
	})
}

// SetPosition moves the window's top-left corner to at, in logical screen
// points. Coordinates may be negative on multi-monitor desktops. A non-finite
// value is ignored and recorded as a warning. Backends that cannot place
// windows, such as Wayland, record a warning and leave the window alone. The
// position in effect is [WindowState.Position]. It may be called from any
// goroutine.
func (s *surface) SetPosition(at Point) {
	spec := s.liveSpec()
	spec.X, spec.Y = at.X, at.Y
	if _, ok := s.resolveLive("Position", spec); !ok {
		return
	}
	s.applyLive(liveChange{
		field: "Position",
		need:  backend.CapWindowPosition,
		what:  "moving the window",
		apply: func(win backend.Window) {
			if t, ok := win.(backend.Positioner); ok {
				t.SetPosition(at.X, at.Y)
			}
		},
	})
}

// Center moves the window to the middle of the work area of the monitor it is
// on. Backends that cannot place windows record a warning, as for
// [WindowHandle.SetPosition]. It may be called from any goroutine.
func (s *surface) Center() {
	s.applyLive(liveChange{
		field: "Position",
		need:  backend.CapWindowPosition,
		what:  "centering the window",
		apply: func(win backend.Window) {
			if t, ok := win.(backend.Positioner); ok {
				t.Center()
			}
		},
	})
}

// SetAlwaysOnTop floats the window above other windows, or stops it from
// doing so. The value in effect is [WindowState.AlwaysOnTop]. It may be called
// from any goroutine.
func (s *surface) SetAlwaysOnTop(onTop bool) {
	var prev bool
	s.applyLive(liveChange{
		field: "AlwaysOnTop",
		need:  backend.CapAlwaysOnTop,
		what:  "floating the window above others",
		commit: func() {
			s.mu.Lock()
			prev, s.opts.AlwaysOnTop = s.opts.AlwaysOnTop, onTop
			s.mu.Unlock()
		},
		undo: func() {
			s.mu.Lock()
			s.opts.AlwaysOnTop = prev
			s.mu.Unlock()
		},
		apply: func(win backend.Window) {
			if t, ok := win.(backend.Floater); ok {
				t.SetAlwaysOnTop(onTop)
			}
		},
	})
}

type managedSurface struct{ *surface }

// SetFullscreen enters or leaves fullscreen. The state in effect is
// [WindowState.Display]; the content size follows through
// [WindowState.Size]. It may be called from any goroutine.
func (s *managedSurface) SetFullscreen(fullscreen bool) {
	s.applyLive(liveChange{
		field: "Fullscreen",
		need:  backend.CapFullscreen,
		what:  "changing fullscreen",
		apply: func(win backend.Window) {
			win.SetFullscreen(fullscreen, ignoreAnswer)
		},
	})
}

// Focus raises the window and gives it keyboard focus, as far as the OS lets
// a program do so: some desktops only flash the window instead. The result
// shows in [WindowState.Focused]. It may be called from any goroutine.
func (s *managedSurface) Focus() {
	s.applyLive(liveChange{
		field: "Focus",
		need:  backend.CapActivation,
		what:  "focusing the window",
		apply: func(win backend.Window) {
			if t, ok := win.(backend.Activator); ok {
				t.Focus()
			}
		},
	})
}

// RequestAttention asks the OS to flash or bounce the window's taskbar or Dock
// entry until the user brings the window forward. It may be called from any
// goroutine.
func (s *managedSurface) RequestAttention() {
	s.applyLive(liveChange{
		field: "Attention",
		need:  backend.CapActivation,
		what:  "requesting attention",
		apply: func(win backend.Window) {
			if t, ok := win.(backend.Activator); ok {
				t.RequestAttention()
			}
		},
	})
}

// Maximize maximizes the window. Backends without window management record a
// warning and leave the window unchanged. The result shows in
// [WindowState.Display]. It may be called from any goroutine.
func (s *managedSurface) Maximize() {
	s.windowState("Maximized", windowOp{
		state: backend.Window.Maximize,
		host: func() {
			if !runtime.ReadWindowControls(s.host).Maximized {
				runtime.ToggleMaximizeWindow(s.host)
			}
		},
	})
}

// Restore returns a maximized or minimized window to its normal size. The
// result shows in [WindowState.Display]. It may
// be called from any goroutine.
func (s *managedSurface) Restore() {
	s.windowState("Maximized", windowOp{
		state: backend.Window.Restore,
		host: func() {
			if runtime.ReadWindowControls(s.host).Maximized {
				runtime.ToggleMaximizeWindow(s.host)
			}
		},
	})
}

// ToggleMaximize maximizes the window when it is restored and restores it when
// it is maximized. Backends without window management record a warning and
// leave the window unchanged. The result shows in [WindowState.Display]. It
// may be called from any goroutine.
func (s *managedSurface) ToggleMaximize() {
	s.windowState("Maximized", windowOp{
		state: func(w backend.Window, done func(bool)) {
			if s.State().Display == DisplayStateMaximized {
				w.Restore(done)
				return
			}
			w.Maximize(done)
		},
		host: func() {
			runtime.ToggleMaximizeWindow(s.host)
		},
	})
}

// Minimize iconifies the window. Backends without window management record a
// warning and leave the window unchanged. The result shows in
// [WindowState.Display]. It may be called from any goroutine.
func (s *managedSurface) Minimize() {
	s.windowState("Minimized", windowOp{
		state: backend.Window.Minimize,
		host: func() {
			runtime.MinimizeWindow(s.host)
		},
	})
}

const windowManagementUnsupported = "window management is not supported by this backend"

type windowOp struct {
	state func(backend.Window, func(bool))
	host  func()
}

func (s *surface) windowState(field string, op windowOp) {
	if s.app == nil {
		op.host()
		return
	}
	if s.isOpen() && !s.host.Caps().Has(backend.CapWindowState) {
		s.warn(field, windowManagementUnsupported)
		return
	}
	s.postNative(func() {
		win := s.nativeWindow()
		if win == nil {
			return
		}
		if !win.Capabilities().Has(backend.CapWindowState) {
			s.warn(field, windowManagementUnsupported)
			return
		}
		op.state(win, ignoreAnswer)
	})
}
