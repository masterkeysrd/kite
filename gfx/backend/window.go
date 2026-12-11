package backend

import (
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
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

// TitleBarArea says who owns the titlebar area of a window. The zero value is
// the OS titlebar.
type TitleBarArea uint8

const (
	// TitleBarAreaNative keeps the OS titlebar and its native controls.
	TitleBarAreaNative TitleBarArea = iota
	// TitleBarAreaOverlay extends content under the titlebar. Native controls
	// stay where the OS keeps them where it can (macOS traffic lights).
	TitleBarAreaOverlay
	// TitleBarAreaNone removes the OS frame entirely.
	TitleBarAreaNone
)

// Valid reports whether a is a known area.
func (a TitleBarArea) Valid() bool { return a <= TitleBarAreaNone }

// String names the area.
func (a TitleBarArea) String() string {
	switch a {
	case TitleBarAreaNative:
		return "Native"
	case TitleBarAreaOverlay:
		return "Overlay"
	case TitleBarAreaNone:
		return "None"
	}
	return "Unknown"
}

// WindowChrome maps the area to the native window options that produce it:
// the titlebar style and whether the frame is omitted.
func (a TitleBarArea) WindowChrome() (style TitleBarStyle, frameless bool) {
	switch a {
	case TitleBarAreaOverlay:
		return TitleBarCustom, false
	case TitleBarAreaNone:
		return TitleBarNative, true
	}
	return TitleBarNative, false
}

// TitleBarAreaOf derives the area a set of native window options asks for.
func TitleBarAreaOf(opts WindowOptions) TitleBarArea {
	switch {
	case opts.Frameless:
		return TitleBarAreaNone
	case opts.TitleBarStyle == TitleBarCustom:
		return TitleBarAreaOverlay
	}
	return TitleBarAreaNative
}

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
	// alpha swapchain).
	Transparent bool
	// Transparency is the initial whole-window transparency in [0, 1]: 0 (the
	// zero value) is fully visible and 1 is invisible. It fades the whole window,
	// chrome included, and is applied by the OS when the window implements
	// [OpacityTarget]. NaN is 0.
	Transparency float32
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
	OnInput            func(RawEvent)
	OnFrame            func()
	OnCloseRequested   func() bool
	OnVisibilityChange func(visible bool)
	OnFocusChange      func(focused bool)
}

type Window interface {
	Size() (width, height, scaleFactor float32)
	SetTitle(string)
	SetCursor(Cursor)
	ColorScheme() event.ColorScheme
	Wake()
	Run(Handler) error
	// BeginFrame returns the surface for the next frame, owned by the backend
	// (pooled; see [Surface]). It returns nil when the window should not draw
	// now: minimized, hidden, waiting for vsync, or every buffer still in
	// flight. The frame signal ([Handler.OnFrame]) fires again when it can
	// draw again.
	BeginFrame() Surface
	// EndFrame submits the frame begun by the last non-nil BeginFrame and may
	// return before it is on screen (the backend may draw it on another
	// goroutine or the GPU). It reports errors known at submission; a failure
	// that surfaces later is returned by the next BeginFrame/EndFrame. The
	// backend creates the window's swapchain on the first frame, sizes it
	// from the surface's viewport and scale, and frees it in Close after
	// finishing or dropping in-flight frames.
	EndFrame() error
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

// CapsChangeTarget is an optional interface implemented by native windows
// whose [Caps] can change while the window is open, for example when the
// desktop's Global Menu registrar starts or stops. The window calls the
// registered function after its capabilities changed; shared code then reads
// them again. This keeps the change free of any OS check.
type CapsChangeTarget interface {
	// OnCapsChanged registers fn, replacing any earlier one. fn may run on any
	// goroutine and must not block.
	OnCapsChanged(fn func())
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
// Hosts call SyncFrame after stepping the engine so uncommitted callbacks can
// be released immediately when OnFrame did not submit a frame.
type FrameSyncTarget interface {
	SyncFrame(presented bool)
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
// can fade the whole window natively (e.g. NSWindow.setAlphaValue:,
// WS_EX_LAYERED, _NET_WM_WINDOW_OPACITY, canvas.style.opacity). The scale is
// transparency, as everywhere in this package: 0 is fully visible and 1 is
// invisible. SetTransparency returns true if the OS applied the fade natively,
// or false when the engine should fade the content through a root layer
// instead (e.g. Wayland or Win32 WS_EX_NOREDIRECTIONBITMAP windows).
type OpacityTarget interface {
	SetTransparency(transparency float32) bool
	Transparency() float32
}

// ClampTransparency limits t to [0, 1]. NaN is 0, fully visible.
func ClampTransparency(t float32) float32 {
	if t != t {
		return 0
	}
	return max(0, min(t, 1))
}

// WindowSizeTarget is an optional interface implemented by native windows
// whose content size, size limits and user resizability can change at runtime.
// All sizes are logical points of the content area.
type WindowSizeTarget interface {
	// SetContentSize resizes the content area. The backend reports the new
	// size through [Handler.OnResize], which may arrive later.
	SetContentSize(width, height float32)
	// SetSizeLimits bounds the content size the user can resize to. A zero
	// value on an axis means no limit on that side.
	SetSizeLimits(minWidth, minHeight, maxWidth, maxHeight float32)
	// SetResizable allows or forbids the user to resize the window.
	SetResizable(resizable bool)
}

// WindowPositionTarget is an optional interface implemented by native windows
// the app can place on the desktop and whose position can be read. Wayland
// offers neither, so it does not implement it.
type WindowPositionTarget interface {
	// Position returns the top-left corner of the window in logical screen
	// points, and false when it cannot be read.
	Position() (geom.Point, bool)
	// SetPosition moves the window's top-left corner to (x, y) in logical
	// screen points.
	SetPosition(x, y float32)
	// Center moves the window to the middle of the work area of the monitor
	// it is on.
	Center()
}

// DisplayInfo describes the monitor a window is on, in logical screen points.
type DisplayInfo struct {
	// Bounds is the full monitor rectangle.
	Bounds geom.Rect
	// WorkArea is Bounds minus taskbars and docks.
	WorkArea geom.Rect
	// Scale is the monitor's device pixels per logical point.
	Scale float32
}

// DisplayTarget is an optional interface implemented by native windows that
// can report the monitor they are on.
type DisplayTarget interface {
	// Display returns the current monitor, and false when it cannot be read.
	Display() (DisplayInfo, bool)
}

// AlwaysOnTopTarget is an optional interface implemented by native windows
// that can float above other windows, or stop doing so, at runtime.
type AlwaysOnTopTarget interface {
	SetAlwaysOnTop(onTop bool)
}

// FullscreenTarget is an optional interface implemented by native windows that
// can enter and leave fullscreen at runtime.
type FullscreenTarget interface {
	// SetFullscreen enters or leaves fullscreen. The backend reports the new
	// content size through [Handler.OnResize].
	SetFullscreen(fullscreen bool)
	// Fullscreen reports whether the window is fullscreen.
	Fullscreen() bool
}

// WindowStateTarget is an optional interface implemented by native windows
// whose maximized and minimized state the app can set and read.
type WindowStateTarget interface {
	// Maximize maximizes the window. It does nothing when it already is.
	Maximize()
	// Minimize iconifies the window.
	Minimize()
	// Restore returns a maximized or minimized window to its normal state.
	Restore()
	// Maximized reports whether the window is maximized.
	Maximized() bool
	// Minimized reports whether the window is iconified.
	Minimized() bool
}

// ActivationTarget is an optional interface implemented by native windows that
// can take keyboard focus or ask the OS to draw the user's attention.
type ActivationTarget interface {
	// Focus raises the window and gives it keyboard focus, as far as the OS
	// lets a program do so.
	Focus()
	// RequestAttention asks the OS to flash or bounce the window's taskbar or
	// Dock entry until the user brings the window forward.
	RequestAttention()
}

// TitleBarTarget is an optional interface implemented by native windows that
// can switch between [TitleBarNative] and [TitleBarCustom] chrome at runtime.
// It returns true if the OS applied the change.
type TitleBarTarget interface {
	SetTitleBarStyle(style TitleBarStyle) bool
}

// OverlayControlsTarget is an optional interface implemented by native windows
// whose OS window controls stay visible when content extends under the
// titlebar ([TitleBarArea] Overlay), such as the macOS traffic lights.
type OverlayControlsTarget interface {
	// HasOverlayControls reports whether the native controls stay in the
	// overlaid titlebar area.
	HasOverlayControls() bool
}

// ControlKind names the window control a [ControlRegion] stands for.
type ControlKind uint8

const (
	// ControlNone is the zero value and stands for no control.
	ControlNone ControlKind = iota
	// ControlMinimize iconifies the window.
	ControlMinimize
	// ControlMaximize maximizes or restores the window.
	ControlMaximize
	// ControlClose closes the window.
	ControlClose
)

// ControlRegion is the rectangle of an app-drawn window control, in logical
// points from the top-left corner of the window content.
type ControlRegion struct {
	// Kind is the control drawn in Rect.
	Kind ControlKind
	// Rect is the control's bounds.
	Rect geom.Rect
}

// ControlRegionsTarget is an optional interface implemented by native windows
// that let app-drawn window controls take part in OS hit testing, so hovering
// a drawn maximise button shows the Windows 11 Snap Layouts flyout.
type ControlRegionsTarget interface {
	// SetControlRegions replaces the published control rectangles. A nil or
	// empty slice withdraws them.
	SetControlRegions(regions []ControlRegion)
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
	// GPU selects the GPU driver the app renders with.
	GPU GPUOptions
}

// GPUOptions configures the GPU driver an app opens. The zero value picks the
// platform default with validation off.
type GPUOptions struct {
	// Driver selects the driver. The zero value [GPUDriverAuto] lets the
	// platform pick its default.
	Driver GPUDriver
	// Validation enables the driver's debug validation layers where it has
	// them.
	Validation bool
}

// App owns a shared OS event loop capable of hosting multiple native windows
// and system tray items simultaneously on the same platform thread.
//
// Drawing is split between the app and its windows: textures are shared by
// every window and uploaded through the app, each window draws its own frames
// through [Window.BeginFrame] and [Window.EndFrame].
type App interface {
	// UploadTextures applies pixel updates to the texture pages shared by
	// all windows. An upload affects only frames begun after it; frames
	// already submitted keep drawing with the pixels they were begun with
	// (the backend orders uploads after in-flight frames). The app does not
	// reuse a texture region until every frame that used it has finished.
	// Pixels are borrowed until the call returns; a backend that keeps them
	// must copy.
	UploadTextures(uploads []TextureUpload) error
	OpenWindow(opts WindowOptions, handler Handler) (Window, error)
	OpenTray() (tray.Tray, error)
	Wake()
	Run() error
	Quit()
}
