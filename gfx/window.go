package gfx

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gfx/platform/host"
)

// ErrUnsupportedPlatform is returned by [App.Run] when the host cannot open a
// window on the current operating system.
var ErrUnsupportedPlatform = host.ErrUnsupportedPlatform

// TitleBarArea says who owns the titlebar area of a window. The zero value
// is the OS titlebar.
type TitleBarArea = platform.TitleBarArea

// Supported [TitleBarArea] values.
const (
	// TitleBarAreaNative keeps the OS titlebar with its native controls and
	// frame. It is the zero value.
	TitleBarAreaNative = platform.TitleBarAreaNative
	// TitleBarAreaOverlay extends content under the titlebar. Native controls
	// stay where the OS keeps them where it can (the macOS traffic lights).
	// Mount a [TitleBar] to draw the bar.
	TitleBarAreaOverlay = platform.TitleBarAreaOverlay
	// TitleBarAreaNone removes the OS frame entirely. Kite resizes the window
	// from its edges and the [TitleBar] draws the window controls.
	TitleBarAreaNone = platform.TitleBarAreaNone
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
type ControlRegion = platform.ControlRegion

// EventWindowStateChange is dispatched on the window's document, as a
// [*WindowStateEvent], each time [WindowState] changes.
const EventWindowStateChange = engine.EventWindowStateChange

// menuWiring is what a surface hands the window menu wiring: how to resolve
// the context menu presentation for each menu, and how to resolve the app menu
// presentation again when its inputs change.
type menuWiring struct {
	resolveContext func(hasRenderer bool) Presentation
	syncAppMenu    func()
}

func (s *surface) menuWiring() menuWiring {
	return menuWiring{resolveContext: s.contextMenuResolver(), syncAppMenu: s.syncAppMenu}
}

func wireWindowMenuTargets(win platform.Window, eng *Engine, wiring menuWiring) {
	caps := platform.CapsOf(win)
	appMenuTarget, isAppMenuTarget := win.(platform.AppMenuTarget)
	hasAppMenuHost := isAppMenuTarget && appMenuTarget.HasAppMenuHost()
	if !hasAppMenuHost {
		caps &^= platform.CapAppMenu
	}
	eng.SetCaps(caps)
	AttachContextMenuFallback(eng)

	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		if hasAppMenuHost {
			h.OnAppMenu = func(m menu.Menu) {
				appMenuTarget.SetAppMenu(wrapMenuCallbacks(eng, m))
			}
		} else {
			h.OnAppMenu = nil
		}
		h.OnAppMenuSlots = wiring.syncAppMenu
		h.OnContextMenu = nil
		h.ResolveContextMenu = wiring.resolveContext
		if cm, ok := win.(platform.ContextMenuTarget); ok {
			h.OnContextMenu = func(m menu.Menu, x, y float32) bool {
				return cm.ShowContextMenu(wrapMenuCallbacks(eng, m), x, y)
			}
		}
		h.OnWindowMenu = nil
		if wm, ok := win.(platform.WindowMenuTarget); ok {
			h.OnWindowMenu = wm.ShowWindowMenu
		}
	})

	wiring.syncAppMenu()

	if hasAppMenuHost && engine.AppMenuHosted(eng) {
		if cur := eng.AppMenu(); !cur.IsEmpty() {
			appMenuTarget.SetAppMenu(wrapMenuCallbacks(eng, cur))
		}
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

// wireWindowControlsTargets binds e's internal window-control host to win's
// native [platform.WindowControlsTarget] (drag, resize, minimize, maximize,
// close, safe insets), publishes the capabilities of the titlebar, and
// resolves the titlebar through resolveTitleBar. When onCloseReq is non-nil,
// the close control honors it: the window only receives
// [platform.WindowControlsTarget.Close] when onCloseReq returns true
// (mirroring OnCloseRequested semantics, e.g. [CloseHide]).
func wireWindowControlsTargets(
	win platform.Window,
	eng *Engine,
	onCloseReq func() bool,
	resolveTitleBar func(),
) {
	wireTitleBarCaps(win, eng)
	engine.ConfigureWindowControls(eng, func(h *engine.WindowControlsHost) {
		h.OnTitleBarSlots = resolveTitleBar
		h.OnSetControlRegions = nil
		if rt, ok := win.(platform.ControlRegionsTarget); ok {
			h.OnSetControlRegions = rt.SetControlRegions
		}
	})
	ctrl, ok := win.(platform.WindowControlsTarget)
	if !ok {
		resolveTitleBar()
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
			if engine.RefreshWindowControls(eng) {
				engine.NotifyStateChange(eng)
			}
		}
		h.OnClose = func() {
			if onCloseReq == nil || onCloseReq() {
				ctrl.Close()
			}
		}
		h.OnMaximized = ctrl.Maximized
		h.OnSafeInset = ctrl.SafeInset
		h.ControlsOnLeft = ctrl.ControlsOnLeft()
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
	engine.RefreshWindowControls(eng)
	resolveTitleBar()
	engine.NotifyStateChange(eng)
}

// wireTitleBarCaps drops the overlay-controls capability from windows that
// implement it but have no native controls to keep, such as frameless ones.
func wireTitleBarCaps(win platform.Window, eng *Engine) {
	oc, ok := win.(platform.OverlayControlsTarget)
	if !ok || oc.HasOverlayControls() {
		return
	}
	eng.SetCaps(eng.Caps() &^ platform.CapOverlayControls)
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
