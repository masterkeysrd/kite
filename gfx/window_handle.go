package gfx

import (
	"sync/atomic"

	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/internal/gfx/engine"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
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
		if pt, ok := w.panelTarget("Visible"); ok {
			pt.Show()
		}
	})
}

// Hide hides the window without destroying it.
func (w *WindowHandle) Hide() {
	w.post(func() {
		if pt, ok := w.panelTarget("Visible"); ok {
			pt.Hide()
		}
		w.eng.SetVisible(false)
	})
}

func (w *WindowHandle) panelTarget(field string) (platform.PanelTarget, bool) {
	win := w.nativeWindow()
	if win == nil {
		return nil, false
	}
	pt, ok := win.(platform.PanelTarget)
	if !ok || pt == nil {
		w.warn(field, "showing and hiding is not supported by this backend")
		return nil, false
	}
	return pt, true
}

// SetTitle changes the window title.
func (w *WindowHandle) SetTitle(title string) {
	w.mu.Lock()
	w.opts.Title = title
	w.mu.Unlock()
	w.post(func() {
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

// Maximize maximizes the window. Backends without window management record a
// warning and leave the window unchanged.
func (w *WindowHandle) Maximize() {
	w.withControls("Maximized", func(c platform.WindowControlsTarget) {
		if !c.Maximized() {
			c.ToggleMaximize()
		}
	})
}

// Restore returns a maximized window to its normal size.
func (w *WindowHandle) Restore() {
	w.withControls("Maximized", func(c platform.WindowControlsTarget) {
		if c.Maximized() {
			c.ToggleMaximize()
		}
	})
}

// Minimize iconifies the window. Backends without window management record a
// warning and leave the window unchanged.
func (w *WindowHandle) Minimize() {
	w.withControls("Minimized", func(c platform.WindowControlsTarget) {
		c.Minimize()
	})
}

func (w *WindowHandle) withControls(field string, fn func(platform.WindowControlsTarget)) {
	ctrl, ok := w.nativeWindow().(platform.WindowControlsTarget)
	if !ok || !w.eng.Caps().Has(platform.CapWindowControls) {
		w.warn(field, "window management is not supported by this backend")
		return
	}
	w.post(func() {
		fn(ctrl)
		if engine.RefreshWindowControls(w.eng) {
			w.notify()
		}
	})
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
	w.mu.Lock()
	if w.win != nil && frameless != w.opts.Frameless {
		w.mu.Unlock()
		w.warn("TitleBar", "an open window cannot gain or lose its frame")
		return
	}
	prevStyle := w.opts.TitleBarStyle
	w.opts.TitleBarStyle = style
	w.opts.Frameless = frameless
	w.tbControls = cfg.Controls
	w.mu.Unlock()
	w.post(func() {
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

// ToggleMaximize maximizes the window when it is restored and restores it when
// it is maximized.
func (w *WindowHandle) ToggleMaximize() {
	engine.ToggleMaximizeWindow(w.eng)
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
	w.mu.Lock()
	w.appMenu = p
	w.mu.Unlock()
	w.post(func() {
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
	w.mu.Lock()
	w.ctxMenu = p
	w.mu.Unlock()
	w.post(func() {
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
		popup.closeAll()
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
