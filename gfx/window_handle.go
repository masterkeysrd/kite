package gfx

import (
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
	"github.com/masterkeysrd/kite/internal/gfx/shell"
)

// WindowHandle controls a window registered with [App.AddWindow]. Its state,
// configuration, theme and change notifications are shared with [PanelHandle]
// and documented on the methods below. Every setter may be called from any
// goroutine and takes effect on the platform thread; read the outcome with
// State or OnStateChange.
type WindowHandle struct {
	*surface

	defaultClose CloseAction
	onClose      atomic.Pointer[func() CloseAction]
}

// Show displays the window.
func (w *WindowHandle) Show() {
	w.post(func() {
		w.eng.SetVisible(true)
		if win := w.nativeWindow(); win != nil {
			win.Show()
		}
	})
}

// Hide hides the window without destroying it.
func (w *WindowHandle) Hide() {
	w.post(func() {
		if win := w.nativeWindow(); win != nil {
			win.Hide()
		}
		w.eng.SetVisible(false)
	})
}

// SetTitle changes the window title.
func (w *WindowHandle) SetTitle(title string) {
	w.recordThenPost(func() bool {
		w.mu.Lock()
		w.opts.Title = title
		w.mu.Unlock()
		return true
	}, func() {
		if win := w.nativeWindow(); win != nil {
			win.SetTitle(title)
		}
		w.notify()
	})
}

// Close closes the window and its engine, regardless of any close handler.
func (w *WindowHandle) Close() {
	if win := w.nativeWindow(); win != nil {
		win.Close()
	}
	w.eng.Close()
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
	style, frameless := cfg.Area.WindowChrome()
	var prevStyle backend.TitleBarStyle
	w.recordThenPost(func() bool {
		w.mu.Lock()
		if w.win != nil && frameless != w.opts.Frameless {
			w.mu.Unlock()
			w.warn("TitleBar", "an open window cannot gain or lose its frame")
			return false
		}
		prevStyle = w.opts.TitleBarStyle
		w.opts.TitleBarStyle = style
		w.opts.Frameless = frameless
		w.tbControls = cfg.Controls
		w.tbArea = cfg.Area
		w.mu.Unlock()
		return true
	}, func() {
		applied := engine.SetTitleBarStyle(w.eng, uint8(style))
		if !applied && w.isOpen() {
			w.mu.Lock()
			w.opts.TitleBarStyle = prevStyle
			w.mu.Unlock()
			if cfg.Area != TitleBarAreaNone {
				w.warn("TitleBar", "runtime titlebar changes are not supported by this backend")
			}
		}
		w.syncTitleBar()
		w.notify()
	})
}

// StartDrag begins an OS-driven window move, as when the user drags the
// titlebar. Call it from a press handler. Backends without window management
// ignore it.
func (w *WindowHandle) StartDrag() {
	engine.StartWindowDrag(w.eng)
}

// StartResize begins an OS-driven resize along edge. Call it from a press
// handler on a custom resize strip. Backends without window management ignore
// it.
func (w *WindowHandle) StartResize(edge ResizeEdge) {
	engine.StartWindowResize(w.eng, uint8(edge))
}

// RequestClose asks the window to close the way the OS close button does: it
// follows [WindowConfig.CloseAction] or the [WindowHandle.OnCloseRequested]
// handler, which may hide the window or keep it open. [WindowHandle.Close]
// closes the window without asking. It may be called from any goroutine.
func (w *WindowHandle) RequestClose() {
	w.post(func() {
		engine.CloseWindow(w.eng)
	})
}

// ShowWindowMenu opens the window's system menu at the window point (x, y) and
// reports whether the platform handled it.
func (w *WindowHandle) ShowWindowMenu(x, y float32) bool {
	return engine.ShowWindowMenuAt(w.eng, x, y)
}

// SetAppMenu replaces the window's application menu.
func (w *WindowHandle) SetAppMenu(m menu.Menu) {
	w.post(func() {
		w.eng.SetAppMenu(m)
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
		if w.app != nil && w.app.host != nil {
			_, warn := w.app.host.ResolveAppMenu(p, false, w.eng.Caps())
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
		w.rewireContextMenus()
		w.notify()
	})
}

func (w *WindowHandle) rewireContextMenus() {
	win := w.nativeWindow()
	if win == nil {
		return
	}
	w.eng.CloseContextMenu()
	if w.app == nil {
		wireWindowMenuTargets(win, w.eng, w.menuWiring())
		return
	}
	w.app.pAppMu.Lock()
	popup := w.app.popup
	w.app.pAppMu.Unlock()
	if popup != nil {
		popup.CloseAll()
	}
	w.app.wireSurfaceMenuTargets(win, w.eng, w.menuWiring())
}

// ShowContextMenu displays a context menu at the logical window coordinates
// at. It is the low-level form of [chrome.AttachContextMenu] and takes the same
// options. It runs immediately, so call it from the platform thread, for
// example from an event handler.
func (w *WindowHandle) ShowContextMenu(m menu.Menu, at Point, opts ContextMenuOptions) {
	w.eng.ShowContextMenuWith(m, at.X, at.Y, shell.Options{
		Renderer:  opts.Renderer,
		Placement: opts.Placement,
	})
}

// OnCloseRequested registers fn to decide what happens when the user asks to
// close the window, through the OS close button or the caption buttons of a
// custom titlebar. It replaces [WindowConfig.CloseAction] and runs on the
// platform thread. A nil fn restores the configured action. [WindowHandle.Close]
// closes the window without asking.
func (w *WindowHandle) OnCloseRequested(fn func() CloseAction) {
	if fn == nil {
		w.onClose.Store(nil)
		return
	}
	w.onClose.Store(&fn)
}

// closeRequested reports whether the OS may close the window.
func (w *WindowHandle) closeRequested() bool {
	action := w.defaultClose
	if fn := w.onClose.Load(); fn != nil {
		action = (*fn)()
	}
	switch action {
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

// ErrUnsupportedPlatform is returned by [App.Run] when the host cannot open a
// window on the current operating system.
var ErrUnsupportedPlatform = host.ErrUnsupportedPlatform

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
const EventWindowStateChange = engine.EventWindowStateChange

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

func wireWindowMenuTargets(win backend.Window, eng *Engine, wiring menuWiring) {
	caps := backend.CapsOf(win)
	appMenuTarget, isAppMenuTarget := win.(backend.AppMenuHoster)
	hasAppMenuHost := isAppMenuTarget && appMenuTarget.HasAppMenuHost()
	if !hasAppMenuHost {
		caps &^= backend.CapAppMenu
	}
	eng.SetCaps(caps)
	AttachContextMenuFallback(eng)

	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		if isAppMenuTarget {
			h.OnAppMenu = func(m menu.Menu) {
				appMenuTarget.SetAppMenu(wrapMenuCallbacks(eng, m))
			}
		} else {
			h.OnAppMenu = nil
		}
		h.OnAppMenuSlots = wiring.syncAppMenu
		h.OnContextMenu = nil
		h.ResolveContextMenu = wiring.resolveContext
		if cm, ok := win.(backend.ContextMenuShower); ok {
			h.OnContextMenu = func(m menu.Menu, x, y float32) bool {
				return cm.ShowContextMenu(wrapMenuCallbacks(eng, m), x, y)
			}
		}
		h.OnWindowMenu = nil
		if wm, ok := win.(backend.WindowMenuShower); ok {
			h.OnWindowMenu = wm.ShowWindowMenu
		}
	})

	wiring.syncAppMenu()

	if hasAppMenuHost && engine.AppMenuHosted(eng) {
		if cur := eng.AppMenu(); !cur.IsEmpty() {
			appMenuTarget.SetAppMenu(wrapMenuCallbacks(eng, cur))
		}
	}

	if cc, ok := win.(backend.CapsChangeTarget); ok {
		cc.OnCapsChanged(func() {
			eng.PostMacro(func() { refreshAppMenuHost(win, eng, wiring) })
		})
	}
}

// refreshAppMenuHost reads again whether the OS can host the window's
// application menu, after the backend reported that its capabilities changed.
// The engine's capabilities follow, the menu presentation is resolved again,
// and the window reports one state change when the presentation differs. A
// menu the OS now hosts is handed over; one it stopped hosting is cleared
// from the OS menu bar and stays in the window.
func refreshAppMenuHost(win backend.Window, eng *Engine, wiring menuWiring) {
	target, ok := win.(backend.AppMenuHoster)
	if !ok || eng.IsClosed() {
		return
	}
	caps := eng.Caps()
	next := caps &^ backend.CapAppMenu
	if target.HasAppMenuHost() {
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

func clearWindowMenuTargets(eng *Engine) {
	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		h.OnAppMenu = nil
		h.OnAppMenuSlots = nil
		h.OnContextMenu = nil
		h.OnContextMenuManaged = nil
		h.OnContextMenuManagedClose = nil
		h.ResolveContextMenu = nil
		h.OnWindowMenu = nil
	})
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

// wireWindowControlsTargets binds e's internal window-control host to win's
// native [backend.Dragger], [backend.Maximizer] and [backend.Reporter] (drag,
// resize, minimize, maximize, close, safe insets), publishes the capabilities
// of the titlebar, and resolves the titlebar through resolveTitleBar. When
// onCloseReq is non-nil, the close control honors it: the window only receives
// [backend.Window.Close] when onCloseReq returns true
// (mirroring OnCloseRequested semantics, e.g. [CloseHide]).
func wireWindowControlsTargets(
	win backend.Window,
	eng *Engine,
	onCloseReq func() bool,
	resolveTitleBar func(),
) {
	wireTitleBarCaps(win, eng)
	engine.ConfigureWindowControls(eng, func(h *engine.WindowControlsHost) {
		h.OnTitleBarSlots = resolveTitleBar
		h.OnSetControlRegions = nil
		if rt, ok := win.(backend.ControlRegionSetter); ok {
			h.OnSetControlRegions = rt.SetControlRegions
		}
	})
	drag, ok := win.(backend.Dragger)
	if !ok {
		resolveTitleBar()
		return
	}
	engine.ConfigureWindowControls(eng, func(h *engine.WindowControlsHost) {
		h.OnStartDrag = drag.StartDrag
		h.OnStartResize = func(edge uint8) {
			drag.StartResize(backend.ResizeEdge(edge))
		}
		if mx, ok := win.(backend.Maximizer); ok {
			h.OnMinimize = mx.Minimize
			h.OnToggleMaximize = func() {
				if mx.Maximized() {
					mx.Restore()
				} else {
					mx.Maximize()
				}
				if engine.RefreshWindowControls(eng) {
					engine.NotifyStateChange(eng)
				}
			}
			h.OnMaximized = mx.Maximized
		}
		h.OnClose = func() {
			if onCloseReq == nil || onCloseReq() {
				win.Close()
			}
		}
		if rp, ok := win.(backend.Reporter); ok {
			h.OnSafeInset = rp.SafeInset
			h.ControlsOnLeft = rp.ControlsOnLeft()
		}
	})
	if wm, ok := win.(backend.WindowMenuShower); ok {
		engine.ConfigureWindowControls(eng, func(h *engine.WindowControlsHost) {
			h.OnShowWindowMenu = wm.ShowWindowMenu
		})
	}
	if tb, ok := win.(backend.TitleBarStyler); ok {
		engine.ConfigureWindowControls(eng, func(h *engine.WindowControlsHost) {
			h.OnSetTitleBarStyle = func(s uint8) bool {
				return tb.SetTitleBarStyle(backend.TitleBarStyle(s))
			}
		})
	}
	engine.RefreshWindowControls(eng)
	resolveTitleBar()
	engine.NotifyStateChange(eng)
}

// wireTitleBarCaps drops the overlay-controls capability from windows that
// implement it but have no native controls to keep, such as frameless ones.
func wireTitleBarCaps(win backend.Window, eng *Engine) {
	oc, ok := win.(backend.Reporter)
	if !ok || oc.HasOverlayControls() {
		return
	}
	eng.SetCaps(eng.Caps() &^ backend.CapOverlayControls)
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
		h.OnSetControlRegions = nil
		h.OnTitleBarSlots = nil
		h.OnMaximized = nil
		h.OnSafeInset = nil
		h.Maximized = false
		h.ControlsOnLeft = false
		h.SafeInset = geom.Edges{}
	})
}

type transparentSurface interface {
	SetTransparent(transparent bool)
	SupportsTransparent() bool
}

type surfaceBackdropHost struct {
	win     backend.Window
	target  backend.Backdropper
	surface transparentSurface
}

func (h surfaceBackdropHost) SetBackdrop(b theme.Backdrop) bool {
	if b != theme.BackdropOpaque && h.surface != nil && !h.surface.SupportsTransparent() {
		_ = h.target.SetBackdrop(theme.BackdropOpaque)
		h.surface.SetTransparent(false)
		return false
	}
	active := h.target.SetBackdrop(b)
	if h.surface != nil {
		h.surface.SetTransparent(host.WindowHasAlpha(h.win) && h.surface.SupportsTransparent())
	}
	return active
}

func syncWindowTheme(win backend.Window, eng *Engine) {
	var t Theme
	if rp, ok := win.(backend.Reporter); ok {
		t = rp.Theme()
		if th, ok := win.(backend.Themer); ok {
			engine.ConfigureThemeHost(eng, th)
		}
	} else {
		t = Theme{SystemScheme: win.ColorScheme()}.Normalized()
	}
	ts, _ := win.(transparentSurface)
	backdropActive := false
	if bt, ok := win.(backend.Backdropper); ok {
		backdropActive = bt.BackdropActive()
		wantAlpha := backdropActive || host.WindowHasAlpha(win)
		if wantAlpha && ts != nil && !ts.SupportsTransparent() {
			if backdropActive {
				_ = bt.SetBackdrop(theme.BackdropOpaque)
				backdropActive = false
			}
			ts.SetTransparent(false)
		} else if ts != nil {
			ts.SetTransparent(wantAlpha)
		}
		if ts != nil {
			engine.ConfigureBackdropHost(eng, surfaceBackdropHost{win: win, target: bt, surface: ts})
		} else {
			engine.ConfigureBackdropHost(eng, bt)
		}
	} else if ts != nil {
		ts.SetTransparent(host.WindowHasAlpha(win) && ts.SupportsTransparent())
	}
	if ts != nil {
		eng.Document().AddEventListener(event.EventBackdropChange, func(ev event.Event) {
			if be, ok := ev.(*theme.BackdropEvent); ok {
				if be.Active && !ts.SupportsTransparent() {
					ts.SetTransparent(false)
					eng.SetBackdropActive(false)
					return
				}
				ts.SetTransparent((be.Active || host.WindowHasAlpha(win)) && ts.SupportsTransparent())
			}
		})
	}
	engine.SyncInitialTheme(eng, t, backdropActive)
}
