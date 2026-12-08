package contract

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

type WindowOptions struct {
	CanvasID            string
	Title               string
	Width, Height       float32
	MinWidth, MinHeight float32
	Resizable           bool
	Frameless           bool
	Role                WindowRole
	Hidden              bool
	AlwaysOnTop         bool
	SkipTaskbar         bool
	HideOnBlur          bool
	// NonActivating marks a floating popup window that must never steal OS
	// window focus or activation from its parent window (menu popups, context
	// menus). Tray panels and other WindowRolePanel windows leave this false.
	NonActivating         bool
	MenuBar               *menu.Menu
	Backdrop              theme.Backdrop
	ColorSchemePreference theme.Preference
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

// MenuBarTarget is an optional interface implemented by native windows that
// host an OS menu bar.
type MenuBarTarget interface {
	SetMenuBar(m menu.Menu)
}

// MenuStylePreference is an optional interface implemented by native windows
// to report runtime native menu bar capability and default preference under
// MenuStyleAuto:
//   - HasNativeMenuBar reports whether the current OS/desktop session can
//     actually display a native menu bar (true on macOS/Windows and on KDE
//     when a Global Menu registrar is active; false on GNOME Wayland, non-KDE
//     X11, and KDE without a Global Menu widget).
//   - PreferNativeMenus reports whether OS-native menus are the platform-idiomatic
//     default under MenuStyleAuto (true on macOS and KDE with Global Menu;
//     false on Windows 11 where MenuStyleNative is opt-in).
type MenuStylePreference interface {
	HasNativeMenuBar() bool
	PreferNativeMenus() bool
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

// AppOptions configures a multi-surface native application loop.
type AppOptions struct {
	// Accessory hides the application from the macOS Dock (appropriate for
	// tray-panel-only utilities).
	Accessory bool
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
