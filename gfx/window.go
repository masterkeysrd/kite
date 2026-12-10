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

// windowConfig is a [WindowConfig] after defaults are applied.
type windowConfig struct {
	platform.WindowOptions
	ctxMenuPref ContextMenuPreference
	appMenuPref AppMenuPreference
}

// TitleBarStyle selects the window chrome around the content area.
// [TitleBarNative] keeps the default OS titlebar; [TitleBarCustom] extends
// content into the titlebar area so apps can render unified headerbars.
type TitleBarStyle = platform.TitleBarStyle

// Supported [TitleBarStyle] values.
const (
	// TitleBarNative keeps the OS titlebar with its native caption buttons
	// and drag and resize frame.
	TitleBarNative = platform.TitleBarNative
	// TitleBarCustom hides the OS titlebar and extends content into its area.
	// The app draws its own headerbar (see [TitleBar]); native caption
	// buttons, snap behaviour and compositor move/resize stay available
	// through [UseWindowControls].
	TitleBarCustom = platform.TitleBarCustom
)

func wireWindowMenuTargets(win platform.Window, eng *Engine, ctxPref ContextMenuPreference, appMenuPref AppMenuPreference) {
	eng.SetCaps(platform.CapsOf(win))
	AttachContextMenuFallback(eng)
	appMenuTarget, isAppMenuTarget := win.(platform.AppMenuTarget)
	hasAppMenuHost := isAppMenuTarget && appMenuTarget.HasAppMenuHost()

	// Suppress OS hosting BEFORE enabling it so opening an AppMenuCustom window
	// never flashes the OS menu bar.
	engine.SetAppMenuCustom(eng, appMenuPref == AppMenuCustom)

	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		if hasAppMenuHost {
			// Register the OS target even under AppMenuCustom so switching
			// back to AppMenuAuto/AppMenuNative at runtime immediately
			// populates the OS bar.
			h.OnAppMenu = func(m menu.Menu) {
				appMenuTarget.SetAppMenu(wrapMenuCallbacks(eng, m))
			}
		} else {
			h.OnAppMenu = nil
		}
		h.OnContextMenu = nil
		if ctxPref != ContextMenuCustom {
			if cm, ok := win.(platform.ContextMenuTarget); ok {
				h.OnContextMenu = func(m menu.Menu, x, y float32) bool {
					return cm.ShowContextMenu(wrapMenuCallbacks(eng, m), x, y)
				}
			}
		}
		h.OnWindowMenu = nil
		if wm, ok := win.(platform.WindowMenuTarget); ok {
			h.OnWindowMenu = wm.ShowWindowMenu
		}
	})

	engine.SetAppMenuHosted(eng, hasAppMenuHost)

	if hasAppMenuHost && engine.AppMenuHosted(eng) {
		if cur := eng.AppMenu(); !cur.IsEmpty() {
			appMenuTarget.SetAppMenu(wrapMenuCallbacks(eng, cur))
		}
	}
}

func clearWindowMenuTargets(eng *Engine) {
	unregisterFloatingDropdown(eng.Document())
	engine.ConfigureMenuHost(eng, func(h *engine.MenuHost) {
		h.OnAppMenu = nil
		h.OnContextMenu = nil
		h.OnWindowMenu = nil
	})
}

// wireWindowControlsTargets binds e's internal window-control host to win's
// native [platform.WindowControlsTarget] (drag, resize, minimize, maximize,
// close, safe insets) and notifies the document so custom titlebars render.
// When onCloseReq is non-nil, the caption close button honors it: the window
// only receives [platform.WindowControlsTarget.Close] when onCloseReq returns
// true (mirroring OnCloseRequested semantics, e.g. SetCloseHides).
func wireWindowControlsTargets(win platform.Window, eng *Engine, titleBarStyle TitleBarStyle, onCloseReq func() bool) {
	ctrl, ok := win.(platform.WindowControlsTarget)
	if !ok {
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
			engine.NotifyWindowControlsChange(eng)
		}
		h.OnClose = func() {
			if onCloseReq == nil || onCloseReq() {
				ctrl.Close()
			}
		}
		h.OnMaximized = ctrl.Maximized
		h.OnSafeInset = ctrl.SafeInset
		h.ControlsOnLeft = ctrl.ControlsOnLeft()
		h.CustomTitleBar = titleBarStyle == TitleBarCustom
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
	engine.NotifyWindowControlsChange(eng)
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
		h.OnMaximized = nil
		h.OnSafeInset = nil
		h.Maximized = false
		h.ControlsOnLeft = false
		h.SafeInset = geom.Edges{}
		h.CustomTitleBar = false
	})
}

// trackWindowControlsChange compares the window's live (maximized, safe inset)
// state against the last observed values and dispatches
// [engine.EventWindowControlsChange] when either changes.
func trackWindowControlsChange(win platform.Window, eng *Engine, lastMaximized *bool, lastInset *geom.Edges) {
	ctrl, ok := win.(platform.WindowControlsTarget)
	if !ok {
		return
	}
	curMax := ctrl.Maximized()
	curInset := ctrl.SafeInset()
	if *lastMaximized != curMax || *lastInset != curInset {
		*lastMaximized = curMax
		*lastInset = curInset
		engine.NotifyWindowControlsChange(eng)
	}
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
