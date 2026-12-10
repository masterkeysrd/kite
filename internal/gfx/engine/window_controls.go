package engine

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
)

// EventWindowControlsChange is dispatched on the document when window-control
// state (maximized, safe inset, caption-button placement, or custom titlebar)
// changes so [gfx.UseWindowControls]-backed UI re-renders.
const EventWindowControlsChange event.EventType = "windowcontrolschange"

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

// NotifyWindowControlsChange dispatches [EventWindowControlsChange] on e's
// document and requests a frame so window-control consumers re-render.
func NotifyWindowControlsChange(e *Engine) {
	if e == nil || e.IsClosed() {
		return
	}
	e.deliver(e.doc, event.NewBaseEvent(EventWindowControlsChange, e.doc, false))
	e.RequestFrame()
}

// ReadWindowControls snapshots e's current window-control state. Live queries
// ([WindowControlsHost.OnMaximized] and [WindowControlsHost.OnSafeInset]) are
// invoked after the host lock is released to avoid lock inversions.
func ReadWindowControls(e *Engine) WindowControlsState {
	if e == nil {
		return WindowControlsState{}
	}
	e.winCtrlMu.RLock()
	state := WindowControlsState{
		Maximized:      e.winCtrl.Maximized,
		ControlsOnLeft: e.winCtrl.ControlsOnLeft,
		SafeInset:      e.winCtrl.SafeInset,
		CustomTitleBar: e.winCtrl.CustomTitleBar,
	}
	onMaximized := e.winCtrl.OnMaximized
	onSafeInset := e.winCtrl.OnSafeInset
	e.winCtrlMu.RUnlock()

	if onMaximized != nil {
		state.Maximized = onMaximized()
	}
	if onSafeInset != nil {
		state.SafeInset = onSafeInset()
	}
	return state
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
	NotifyWindowControlsChange(e)
	return true
}
