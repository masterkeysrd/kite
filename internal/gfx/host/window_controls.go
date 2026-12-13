package host

import (
	"sync"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	input "github.com/masterkeysrd/kite/internal/event"
)

// EventWindowStateChange is dispatched on a window's document each time its
// window state changes. Titlebar slots listen for it to follow focus,
// maximize state and the resolved titlebar.
const EventWindowStateChange event.EventType = input.EventWindowStateChange

// WindowControlsHost holds the internal host-side callbacks and cached state
// that wire an [Window] to native window-management targets for custom
// titlebars.
type WindowControlsHost struct {
	OnStartDrag         func()
	OnStartResize       func(edge uint8)
	OnMinimize          func()
	OnToggleMaximize    func()
	OnClose             func()
	OnShowWindowMenu    func(x, y float32)
	OnSetTitleBarStyle  func(style uint8, refused func())
	OnSetControlRegions func(regions []backend.ControlRegion)
	OnMaximized         func() bool
	OnSafeInset         func() geom.Edges
	// OnTitleBarSlots runs after a titlebar slot mounts or unmounts, so the
	// window resolves its titlebar again.
	OnTitleBarSlots func()
	Maximized       bool
	// Inactive is set while the window has lost focus. The zero value is an
	// active window, which is what headless engines are.
	Inactive       bool
	ControlsOnLeft bool
	SafeInset      geom.Edges

	// TitleBarArea and TitleBarControls are the resolved titlebar, recorded
	// by [SetTitleBarResolution].
	TitleBarArea     backend.TitleBarArea
	TitleBarControls backend.Presentation

	titleBarSlots         int
	titleBarSlotRenderers int
}

// WindowControlsState is a point-in-time snapshot of an engine's window
// control state, read via [ReadWindowControls].
type WindowControlsState struct {
	Maximized        bool
	Focused          bool
	ControlsOnLeft   bool
	SafeInset        geom.Edges
	TitleBarArea     backend.TitleBarArea
	TitleBarControls backend.Presentation
}

// ConfigureWindowControls atomically updates e's internal [WindowControlsHost]
// callbacks and cached state.
func ConfigureWindowControls(e *Window, fn func(*WindowControlsHost)) {
	if e == nil || fn == nil {
		return
	}
	e.winCtrlMu.Lock()
	fn(&e.winCtrl)
	e.winCtrlMu.Unlock()
}

// ReadWindowControls returns the window-control state cached on e. The cache
// is safe to read from any goroutine; [RefreshWindowControls] updates it.
func ReadWindowControls(e *Window) WindowControlsState {
	if e == nil {
		return WindowControlsState{}
	}
	e.winCtrlMu.RLock()
	defer e.winCtrlMu.RUnlock()
	return WindowControlsState{
		Maximized:        e.winCtrl.Maximized,
		Focused:          !e.winCtrl.Inactive,
		ControlsOnLeft:   e.winCtrl.ControlsOnLeft,
		SafeInset:        e.winCtrl.SafeInset,
		TitleBarArea:     e.winCtrl.TitleBarArea,
		TitleBarControls: e.winCtrl.TitleBarControls,
	}
}

// RefreshWindowControls queries the native window through
// [WindowControlsHost.OnMaximized] and [WindowControlsHost.OnSafeInset],
// stores the result in the cache and reports whether it changed. It must run
// on the platform thread.
func RefreshWindowControls(e *Window) bool {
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
func StartWindowDrag(e *Window) {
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
// (a [backend.ResizeEdge] value passed as uint8 to keep this package free of
// platform imports) if a host handler is bound.
func StartWindowResize(e *Window, edge uint8) {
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
func MinimizeWindow(e *Window) {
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
func ToggleMaximizeWindow(e *Window) {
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
func CloseWindow(e *Window) {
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
// window-controls host handler and falling back to the engine's menu host. It
// reports whether the window has a window menu; the OS shows it without the
// engine waiting for it.
func ShowWindowMenuAt(e *Window, x, y float32) bool {
	if e == nil {
		return false
	}
	e.winCtrlMu.RLock()
	fn := e.winCtrl.OnShowWindowMenu
	e.winCtrlMu.RUnlock()
	if fn != nil {
		fn(x, y)
		return true
	}
	return e.ShowWindowMenu(x, y)
}

// SetTitleBarStyle asks the host handler to switch the window's native chrome
// between native (style 0) and custom (style 1) titlebars (a
// [backend.TitleBarStyle] value passed as uint8), without waiting for the OS.
// It reports whether a host handler is bound, which the window's capabilities
// decide. When the OS then refuses the change, the host calls refused, from
// any goroutine. The caller resolves the titlebar again and records it with
// [SetTitleBarResolution].
func SetTitleBarStyle(e *Window, style uint8, refused func()) bool {
	if e == nil {
		return false
	}
	e.winCtrlMu.RLock()
	fn := e.winCtrl.OnSetTitleBarStyle
	e.winCtrlMu.RUnlock()
	if fn == nil {
		return false
	}
	fn(style, refused)
	return true
}

// SetWindowFocused records whether the window has keyboard focus, for
// titlebars that dim while the window is inactive. It does not notify.
func SetWindowFocused(e *Window, focused bool) {
	if e == nil {
		return
	}
	e.winCtrlMu.Lock()
	e.winCtrl.Inactive = !focused
	e.winCtrlMu.Unlock()
}

// SetTitleBarResolution records the resolved titlebar area and window
// controls presentation of e. The caller resolves them from the window's
// config, the mounted slots and the backend capabilities. The change is
// reported through the state notifier, which dispatches
// [EventWindowStateChange] so mounted titlebars update.
func SetTitleBarResolution(
	e *Window,
	area backend.TitleBarArea,
	controls backend.Presentation,
) {
	if e == nil {
		return
	}
	e.winCtrlMu.Lock()
	changed := e.winCtrl.TitleBarArea != area || e.winCtrl.TitleBarControls != controls
	e.winCtrl.TitleBarArea = area
	e.winCtrl.TitleBarControls = controls
	e.winCtrlMu.Unlock()
	if changed {
		NotifyStateChange(e)
	}
}

// RegisterTitleBarSlot records that a titlebar slot is mounted, and whether
// it carries a window controls renderer, so presentation resolution can see
// it. The returned function unregisters the slot.
func RegisterTitleBarSlot(e *Window, hasRenderer bool) (release func()) {
	update := func(delta int) {
		e.winCtrlMu.Lock()
		e.winCtrl.titleBarSlots += delta
		if hasRenderer {
			e.winCtrl.titleBarSlotRenderers += delta
		}
		handler := e.winCtrl.OnTitleBarSlots
		e.winCtrlMu.Unlock()
		if handler != nil {
			handler()
		}
	}
	update(1)
	var once sync.Once
	return func() { once.Do(func() { update(-1) }) }
}

// TitleBarSlots returns how many titlebar slots are mounted and how many of
// them carry a window controls renderer.
func TitleBarSlots(e *Window) (mounted, withRenderer int) {
	e.winCtrlMu.RLock()
	defer e.winCtrlMu.RUnlock()
	return e.winCtrl.titleBarSlots, e.winCtrl.titleBarSlotRenderers
}

// SetControlRegions publishes the rectangles of app-drawn window controls to
// the backend for OS hit testing, when it supports it. Rectangles are in
// logical points from the window's top-left corner. A nil or empty slice
// withdraws them.
func SetControlRegions(e *Window, regions []backend.ControlRegion) {
	if e == nil {
		return
	}
	e.winCtrlMu.RLock()
	fn := e.winCtrl.OnSetControlRegions
	e.winCtrlMu.RUnlock()
	if fn != nil {
		fn(regions)
	}
}
