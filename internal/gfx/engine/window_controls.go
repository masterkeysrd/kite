package engine

import (
	"github.com/masterkeysrd/kite/core/geom"
)

// WindowControlsHost holds the internal host-side callbacks and cached state
// that wire an [Engine] to native window-management targets for custom
// titlebars.
type WindowControlsHost struct {
	OnStartDrag        func()
	OnStartResize      func(edge uint8)
	OnMinimize         func()
	OnToggleMaximize   func()
	OnClose            func()
	OnShowWindowMenu   func(x, y float32) bool
	OnSetTitleBarStyle func(style uint8) bool
	OnMaximized        func() bool
	OnSafeInset        func() geom.Edges
	Maximized          bool
	ControlsOnLeft     bool
	SafeInset          geom.Edges
	CustomTitleBar     bool
}

// WindowControlsState is a point-in-time snapshot of an engine's window
// control state, read via [ReadWindowControls].
type WindowControlsState struct {
	Maximized      bool
	ControlsOnLeft bool
	SafeInset      geom.Edges
	CustomTitleBar bool
}

// ConfigureWindowControls atomically updates e's internal [WindowControlsHost]
// callbacks and cached state.
func ConfigureWindowControls(e *Engine, fn func(*WindowControlsHost)) {
	if e == nil || fn == nil {
		return
	}
	e.winCtrlMu.Lock()
	fn(&e.winCtrl)
	e.winCtrlMu.Unlock()
}

// ReadWindowControls returns the window-control state cached on e. The cache
// is safe to read from any goroutine; [RefreshWindowControls] updates it.
func ReadWindowControls(e *Engine) WindowControlsState {
	if e == nil {
		return WindowControlsState{}
	}
	e.winCtrlMu.RLock()
	defer e.winCtrlMu.RUnlock()
	return WindowControlsState{
		Maximized:      e.winCtrl.Maximized,
		ControlsOnLeft: e.winCtrl.ControlsOnLeft,
		SafeInset:      e.winCtrl.SafeInset,
		CustomTitleBar: e.winCtrl.CustomTitleBar,
	}
}

// RefreshWindowControls queries the native window through
// [WindowControlsHost.OnMaximized] and [WindowControlsHost.OnSafeInset],
// stores the result in the cache and reports whether it changed. It must run
// on the platform thread.
func RefreshWindowControls(e *Engine) bool {
	if e == nil {
		return false
	}
	e.winCtrlMu.RLock()
	onMaximized := e.winCtrl.OnMaximized
	onSafeInset := e.winCtrl.OnSafeInset
	maximized := e.winCtrl.Maximized
	inset := e.winCtrl.SafeInset
	e.winCtrlMu.RUnlock()

	nextMax, nextInset := maximized, inset
	if onMaximized != nil {
		nextMax = onMaximized()
	}
	if onSafeInset != nil {
		nextInset = onSafeInset()
	}
	if nextMax == maximized && nextInset == inset {
		return false
	}
	e.winCtrlMu.Lock()
	e.winCtrl.Maximized = nextMax
	e.winCtrl.SafeInset = nextInset
	e.winCtrlMu.Unlock()
	return true
}

// StartWindowDrag begins an OS-driven window move if a host handler is bound.
func StartWindowDrag(e *Engine) {
	if e == nil {
		return
	}
	e.winCtrlMu.RLock()
	fn := e.winCtrl.OnStartDrag
	e.winCtrlMu.RUnlock()
	if fn != nil {
		fn()
	}
}

// StartWindowResize begins an OS-driven window resize along the given edge
// (a [platform.ResizeEdge] value passed as uint8 to keep this package free of
// platform imports) if a host handler is bound.
func StartWindowResize(e *Engine, edge uint8) {
	if e == nil {
		return
	}
	e.winCtrlMu.RLock()
	fn := e.winCtrl.OnStartResize
	e.winCtrlMu.RUnlock()
	if fn != nil {
		fn(edge)
	}
}

// MinimizeWindow iconifies the window if a host handler is bound.
func MinimizeWindow(e *Engine) {
	if e == nil {
		return
	}
	e.winCtrlMu.RLock()
	fn := e.winCtrl.OnMinimize
	e.winCtrlMu.RUnlock()
	if fn != nil {
		fn()
	}
}

// ToggleMaximizeWindow maximizes or restores the window if a host handler is
// bound.
func ToggleMaximizeWindow(e *Engine) {
	if e == nil {
		return
	}
	e.winCtrlMu.RLock()
	fn := e.winCtrl.OnToggleMaximize
	e.winCtrlMu.RUnlock()
	if fn != nil {
		fn()
	}
}

// CloseWindow closes the window if a host handler is bound.
func CloseWindow(e *Engine) {
	if e == nil {
		return
	}
	e.winCtrlMu.RLock()
	fn := e.winCtrl.OnClose
	e.winCtrlMu.RUnlock()
	if fn != nil {
		fn()
	}
}

// ShowWindowMenuAt invokes the window system menu at (x, y), preferring the
// window-controls host handler and falling back to the engine's menu host.
func ShowWindowMenuAt(e *Engine, x, y float32) bool {
	if e == nil {
		return false
	}
	e.winCtrlMu.RLock()
	fn := e.winCtrl.OnShowWindowMenu
	e.winCtrlMu.RUnlock()
	if fn != nil {
		return fn(x, y)
	}
	return e.ShowWindowMenu(x, y)
}

// SetTitleBarStyle switches the window's native chrome between native
// (style 0) and custom (style 1) titlebars via the host handler (a
// [platform.TitleBarStyle] value passed as uint8 to keep this package free of
// platform imports). It updates the cached custom-titlebar state and notifies
// the document so [gfx.UseWindowControls] consumers re-render, returning
// whether the host applied the change.
func SetTitleBarStyle(e *Engine, style uint8) bool {
	if e == nil {
		return false
	}
	e.winCtrlMu.RLock()
	fn := e.winCtrl.OnSetTitleBarStyle
	e.winCtrlMu.RUnlock()
	if fn == nil {
		return false
	}
	applied := fn(style)
	if !applied {
		return false
	}
	e.winCtrlMu.Lock()
	e.winCtrl.CustomTitleBar = style == 1
	e.winCtrlMu.Unlock()
	NotifyStateChange(e)
	return true
}
