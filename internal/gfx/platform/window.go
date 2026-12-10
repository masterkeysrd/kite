package platform

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
	"github.com/masterkeysrd/kite/gfx/style"
	internalevent "github.com/masterkeysrd/kite/internal/event"
)

// WindowRole classifies the native presentation behavior of a window.
type WindowRole uint8

const (
	// WindowRoleNormal is a standard top-level application window.
	WindowRoleNormal WindowRole = iota
	// WindowRolePanel is a floating frameless utility panel (such as a tray popover).
	WindowRolePanel
)

// TitleBarStyle selects the window chrome a native window presents around its
// content. TitleBarNative (the zero value) keeps the default OS window chrome;
// TitleBarCustom extends content into the titlebar area so applications can
// render unified headerbars while native drag, resize, and maximize semantics
// stay available through [WindowControlsTarget].
type TitleBarStyle uint8

const (
	// TitleBarNative uses the default OS window chrome (titlebar with native
	// caption buttons and drag/resize frame).
	TitleBarNative TitleBarStyle = iota
	// TitleBarCustom extends content into the titlebar area so apps render
	// unified headerbars; native traffic-light buttons (macOS) or DWM window
	// management (Windows) and compositor move/resize (Wayland/X11) remain
	// available via [WindowControlsTarget].
	TitleBarCustom
)

// ResizeEdge identifies a window border or corner used for programmatic
// resize interactions on frameless or custom-titlebar windows.
type ResizeEdge uint8

const (
	ResizeEdgeNone ResizeEdge = iota
	ResizeEdgeTop
	ResizeEdgeBottom
	ResizeEdgeLeft
	ResizeEdgeRight
	ResizeEdgeTopLeft
	ResizeEdgeTopRight
	ResizeEdgeBottomLeft
	ResizeEdgeBottomRight
)

type WindowOptions struct {
	CanvasID            string
	Title               string
	Width, Height       float32
	MinWidth, MinHeight float32
	Resizable           bool
	Frameless           bool
	Role                WindowRole
	TitleBarStyle       TitleBarStyle
	Hidden              bool
	AlwaysOnTop         bool
	SkipTaskbar         bool
	HideOnBlur          bool
	// NonActivating marks a floating popup window that must never steal OS
	// window focus or activation from its parent window (menu popups, context
	// menus). Tray panels and other WindowRolePanel windows leave this false.
	NonActivating         bool
	AppMenu               *menu.Menu
	Backdrop              theme.Backdrop
	ColorSchemePreference theme.Preference
	// Transparent requests a per-pixel transparent window surface (premultiplied
	// alpha swapchain). When Opacity is 0 the window is fully opaque.
	Transparent bool
	// Opacity is the initial whole-window opacity in [0, 1]. Zero (the default)
	// means 1.0 (fully opaque); only an explicit runtime opacity change can make
	// a window fully transparent.
	Opacity float32
	// MacOS carries optional macOS-specific window overrides.
	MacOS MacOSWindowConfig
	// Windows carries optional Windows-specific window overrides.
	Windows WindowsWindowConfig
	// Linux carries optional Linux-specific window overrides.
	Linux LinuxWindowConfig
	// Env is the process environment snapshot backends consult instead of
	// reading the process environment. host fills it before opening.
	Env Environment
}

func DefaultWindowOptions() WindowOptions {
	return WindowOptions{
		Title:     "Kite",
		Width:     800,
		Height:    600,
		Resizable: true,
	}
}

type Handler struct {
	OnResize           func(width, height, scaleFactor float32)
	OnInput            func(internalevent.RawInput)
	OnFrame            func()
	OnCloseRequested   func() bool
	OnVisibilityChange func(visible bool)
	OnFocusChange      func(focused bool)
}

type Window interface {
	SurfaceHandle() uintptr
	Size() (width, height, scaleFactor float32)
	SetTitle(string)
	SetCursor(style.CursorShape)
	ColorScheme() event.ColorScheme
	Wake()
	Run(Handler) error
	Close()
}

// IMETarget is an optional interface implemented by native windows that
// position OS input-method (IME) candidate windows near the active text caret.
type IMETarget interface {
	SetIMECaretRect(rect geom.Rect, active bool)
}

// AppMenuTarget is an optional interface implemented by native windows whose
// OS/desktop shell can host an application menu outside the window (such as
// the macOS global NSMenu bar or KDE Global Menu over dbusmenu).
type AppMenuTarget interface {
	SetAppMenu(m menu.Menu)
	HasAppMenuHost() bool
}

// ContextMenuTarget is an optional interface implemented by native windows that
// can display a native OS popup context menu at logical window coordinates.
// It returns true if the OS displayed the menu, or false to fall back to Kite's
// overlay menu.
type ContextMenuTarget interface {
	ShowContextMenu(m menu.Menu, x, y float32) bool
}

// WindowMenuTarget is an optional interface implemented by frameless native
// windows that can invoke the OS window system menu.
type WindowMenuTarget interface {
	ShowWindowMenu(x, y float32) bool
}

// PanelTarget is an optional interface implemented by native windows that
// support show/hide visibility toggling, resizing, pinning, and screen-anchor
// placement (for tray panels and floating popovers).
type PanelTarget interface {
	Show()
	Hide()
	Visible() bool
	SetSize(width, height float32)
	ShowAnchored(anchor geom.Rect, hasAnchor bool)
	SetPinned(pinned bool)
}

// ScreenCoordsTarget is an optional interface implemented by native windows
// that can translate logical client coordinates into logical screen coordinates
// and position floating popup windows at exact logical screen points.
type ScreenCoordsTarget interface {
	ClientToScreen(x, y float32) (geom.Point, bool)
	ShowAtScreen(pos geom.Point)
}

// FrameSyncTarget is an optional interface implemented by native windows (such
// as Wayland) that arm a compositor frame callback before Handler.OnFrame.
// Hosts call EndFrame after stepping the engine so uncommitted callbacks can be
// released immediately when OnFrame did not submit a swapchain present.
type FrameSyncTarget interface {
	EndFrame(presented bool)
}

// ChildPopupTarget is an optional interface implemented by native windows (such
// as Wayland surfaces) that cannot expose global screen coordinates but can
// host child popup windows anchored relative to a parent window's client area
// (e.g. Wayland xdg_popup + xdg_positioner).
type ChildPopupTarget interface {
	OpenChildPopup(opts WindowOptions, handler Handler) (Window, error)
}

// ChildPopupWindow is an optional interface implemented by popup windows
// created via [ChildPopupTarget.OpenChildPopup] to position and map the popup
// relative to parent's logical client area.
type ChildPopupWindow interface {
	ShowRelativeToParent(parent Window, anchor geom.Rect, width, height float32, grab bool) bool
}

// ThemeTarget is an optional interface implemented by native windows that
// report full OS theme state (accent color, accessibility preferences, and
// system color scheme) and sync native window chrome with an app-level color
// scheme preference.
type ThemeTarget interface {
	Theme() theme.Theme
	SetColorSchemePreference(pref theme.Preference)
}

// BackdropTarget is an optional interface implemented by native windows that
// support translucent OS backdrops (macOS vibrancy, Win11 Mica/Acrylic, KDE blur).
type BackdropTarget interface {
	BackdropActive() bool
	SetBackdrop(b theme.Backdrop) bool
}

// TransparentSurfaceTarget is an optional interface implemented by native
// windows whose GPU swapchain must be created with premultiplied alpha so OS
// backdrops or transparent rounded edges show through.
type TransparentSurfaceTarget interface {
	TransparentSurface() bool
}

// OpacityTarget is an optional interface implemented by native windows that
// can adjust whole-window opacity natively (e.g. NSWindow.setAlphaValue:,
// WS_EX_LAYERED, _NET_WM_WINDOW_OPACITY, canvas.style.opacity).
// SetOpacity returns true if the OS applied the opacity natively, or false
// when the engine should apply client-side scene opacity instead (e.g. Wayland
// or Win32 WS_EX_NOREDIRECTIONBITMAP windows).
type OpacityTarget interface {
	SetOpacity(opacity float32) bool
	Opacity() float32
}

// TitleBarTarget is an optional interface implemented by native windows that
// can switch between [TitleBarNative] and [TitleBarCustom] chrome at runtime.
// It returns true if the OS applied the change.
type TitleBarTarget interface {
	SetTitleBarStyle(style TitleBarStyle) bool
}

// WindowControlsTarget is an optional interface implemented by native windows
// that can drive low-level window management for custom titlebars: dragging,
// edge resizing, minimize/maximize toggling, and safe-area insets for native
// caption buttons. Windows without custom chrome (frameless panels, popups)
// may leave it unimplemented.
type WindowControlsTarget interface {
	// StartDrag begins an OS-driven window move (drag-to-move).
	StartDrag()
	// StartResize begins an OS-driven resize along edge. It is a no-op when
	// the platform keeps native border resize handles active.
	StartResize(edge ResizeEdge)
	// Minimize iconifies the window.
	Minimize()
	// ToggleMaximize maximizes the window when restored and restores it
	// when maximized.
	ToggleMaximize()
	// Close closes the window.
	Close()
	// Maximized reports whether the window is currently maximized.
	Maximized() bool
	// ControlsOnLeft reports whether the OS caption buttons (traffic lights on
	// macOS) render on the leading (left) edge of the titlebar.
	ControlsOnLeft() bool
	// SafeInset returns the content-area insets covered by native caption
	// buttons or titlebar chrome, in logical points. It returns the zero
	// [geom.Edges] for native chrome or when no inset applies.
	SafeInset() geom.Edges
}

// AppOptions configures a multi-surface native application loop.
type AppOptions struct {
	// Accessory hides the application from the macOS Dock (appropriate for
	// tray-panel-only utilities).
	Accessory bool
	// DisplayBackend is the resolved Linux display server. The zero value
	// auto-detects from Env.
	DisplayBackend LinuxDisplayBackend
	// Env is the process environment snapshot backends consult.
	Env Environment
}

// App owns a shared OS event loop capable of hosting multiple native windows
// and system tray items simultaneously on the same platform thread.
type App interface {
	OpenWindow(opts WindowOptions, handler Handler) (Window, error)
	OpenTray() (tray.Tray, error)
	Wake()
	Run() error
	Quit()
}
