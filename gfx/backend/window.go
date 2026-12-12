package backend

import (
	"image"
	"sync/atomic"
	"time"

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
// stay available through [Dragger] and [Maximizer].
type TitleBarStyle uint8

const (
	// TitleBarNative uses the default OS window chrome (titlebar with native
	// caption buttons and drag/resize frame).
	TitleBarNative TitleBarStyle = iota
	// TitleBarCustom extends content into the titlebar area so apps render
	// unified headerbars; native traffic-light buttons (macOS) or DWM window
	// management (Windows) and compositor move/resize (Wayland/X11) remain
	// available via [Dragger] and [Maximizer].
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
	// Parent is the window a popup belongs to. It is nil for top-level
	// windows and panels; a backend that places popups relative to their
	// parent (Wayland) needs it at creation.
	Parent              Window
	Title               string
	Width, Height       float32
	MinWidth, MinHeight float32
	Resizable           bool
	Frameless           bool
	Role                WindowRole
	TitleBarStyle       TitleBarStyle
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
	// reading the process environment. The native backend fills it before
	// opening.
	Env Environment
}

// WindowID identifies a window within one backend: assigned at creation by
// [NewWindowID], never zero, never reused while the process lives.
type WindowID uint64

var lastWindowID atomic.Uint64

// NewWindowID returns the next window ID. Backends call it once per window,
// when they create it.
func NewWindowID() WindowID { return WindowID(lastWindowID.Add(1)) }

// Window is a native window owned by the backend. It is created hidden: the
// app shows it, usually after its first frame.
//
// Three goroutines meet at a window. The platform (main) thread calls every
// method except BeginFrame and EndFrame, Size included. The window's host
// goroutine calls BeginFrame and EndFrame, and nothing else. The backend's
// renderer goroutine for the window draws the ended frames and posts
// [RawFrameEvent] to the window's [Inbox]. The host learns the window size
// from [RawResizeEvent]s and sets it on each frame's [Surface] viewport.
type Window interface {
	// ID identifies the window; it is stable until the window closes.
	ID() WindowID
	// Size returns the content size in logical points and the device pixels
	// per logical point. It runs on the platform thread only; hosts use the
	// size of the last [RawResizeEvent] instead.
	Size() (width, height, scaleFactor float32)
	SetTitle(string)
	SetCursor(Cursor)
	ColorScheme() event.ColorScheme
	// BeginFrame returns the surface for the next frame, owned by the backend
	// (pooled; see [Surface]) with an unset viewport: the caller sets it from
	// its own size. It returns nil when the window should not draw
	// now: minimized, hidden, waiting for vsync, or every buffer still in
	// flight. A [RawFrameEvent] follows when it can draw again. It runs on
	// the host goroutine.
	BeginFrame() Surface
	// EndFrame submits the frame begun by the last non-nil BeginFrame and
	// returns before it is on screen: the backend draws it on the window's
	// renderer goroutine and posts a [RawFrameEvent] to the window's [Inbox]
	// when it is done. Frames are presented only while the window is shown
	// (and, on Wayland, has a role and an acked configure): a frame ended
	// before that, or while the window is hidden, is dropped. The backend
	// reports it done without drawing it or opening the surface, and posts a
	// [RawExposeEvent] when the window can show content again, so the host
	// redraws everything. It reports errors known at submission; a failure that
	// surfaces later is returned by the next BeginFrame/EndFrame. The backend
	// creates the window's swapchain on the first frame, sizes it from the
	// surface's viewport and scale, and frees it in Close after finishing or
	// dropping in-flight frames. It runs on the host goroutine.
	EndFrame() error
	// Show maps the window. Every window starts hidden and takes no frame
	// until shown; showing it posts [RawExposeEvent] once the backend can
	// present to it.
	Show()
	// Hide unmaps the window without closing it.
	Hide()
	// Visible reports whether the window is mapped.
	Visible() bool
	Close()
}

// IMECaretSetter is an optional interface implemented by native windows that
// position OS input-method (IME) candidate windows near the active text caret.
type IMECaretSetter interface {
	SetIMECaretRect(rect geom.Rect, active bool)
}

// AppMenuHoster is an optional interface implemented by native windows whose
// OS/desktop shell can host an application menu outside the window (such as
// the macOS global NSMenu bar or KDE Global Menu over dbusmenu).
type AppMenuHoster interface {
	SetAppMenu(m menu.Menu)
	HasAppMenuHost() bool
}

// ContextMenuShower is an optional interface implemented by native windows that
// can display a native OS popup context menu at logical window coordinates.
// It returns true if the OS displayed the menu, or false to fall back to Kite's
// overlay menu.
type ContextMenuShower interface {
	ShowContextMenu(m menu.Menu, x, y float32) bool
}

// WindowMenuShower is an optional interface implemented by frameless native
// windows that can invoke the OS window system menu.
type WindowMenuShower interface {
	ShowWindowMenu(x, y float32) bool
}

// Anchorer is an optional interface implemented by native windows that support
// pinning and screen-anchor placement (for tray panels and floating popovers).
// Showing, hiding and resizing go through [Window] and [Resizer].
type Anchorer interface {
	ShowAnchored(anchor geom.Rect, hasAnchor bool)
	SetPinned(pinned bool)
}

// ScreenMapper is an optional interface implemented by native windows
// that can translate logical client coordinates into logical screen coordinates
// and position floating popup windows at exact logical screen points.
type ScreenMapper interface {
	ClientToScreen(x, y float32) (geom.Point, bool)
	ShowAtScreen(pos geom.Point)
}

// PopupPlacer is an optional interface implemented by native windows (such as
// Wayland surfaces) that cannot expose global screen coordinates but can host
// child popup windows anchored relative to a parent window's client area (e.g.
// Wayland xdg_popup + xdg_positioner). A popup is a [WindowRolePanel] window
// created with [WindowOptions.Parent] set; ShowRelativeToParent then positions
// and maps it relative to that parent's logical client area.
type PopupPlacer interface {
	ShowRelativeToParent(anchor geom.Rect, width, height float32, grab bool) bool
}

// Themer is an optional interface implemented by native windows that sync
// native window chrome with an app-level color scheme preference. The OS theme
// itself is read through [Reporter].
type Themer interface {
	SetColorSchemePreference(pref theme.Preference)
}

// Reporter is an optional interface implemented by native windows that report
// facts about themselves in one place: the full OS theme state (accent color,
// accessibility preferences, system color scheme), the monitor, and the
// window controls layout. A value the backend cannot know is the zero value
// (Display reports false), never a guess.
type Reporter interface {
	// Theme returns the OS theme state combined with the app's preference.
	Theme() theme.Theme
	// Display returns the current monitor, and false when it cannot be read.
	Display() (DisplayInfo, bool)
	// HasOverlayControls reports whether the native window controls stay
	// visible when content extends under the titlebar, as the macOS traffic
	// lights do.
	HasOverlayControls() bool
	// ControlsOnLeft reports whether the OS caption buttons render on the
	// leading (left) edge of the titlebar.
	ControlsOnLeft() bool
	// SafeInset returns the content-area insets covered by native caption
	// buttons or titlebar chrome, in logical points. It is the zero value for
	// native chrome or when no inset applies.
	SafeInset() geom.Edges
}

// Backdropper is an optional interface implemented by native windows that
// can be see-through: translucent OS backdrops (macOS vibrancy, Win11
// Mica/Acrylic, KDE blur) and [theme.BackdropTransparent], which shows the
// desktop unfiltered. A see-through window gets a premultiplied alpha
// swapchain. [theme.BackdropOpaque] makes the window opaque again.
type Backdropper interface {
	BackdropActive() bool
	SetBackdrop(b theme.Backdrop) bool
}

// Fader is an optional interface implemented by native windows that
// can fade the whole window natively (e.g. NSWindow.setAlphaValue:,
// WS_EX_LAYERED, _NET_WM_WINDOW_OPACITY, canvas.style.opacity). The scale is
// transparency, as everywhere in this package: 0 is fully visible and 1 is
// invisible. SetTransparency returns true if the OS applied the fade natively,
// or false when the engine should fade the content through a root layer
// instead (e.g. Wayland or Win32 WS_EX_NOREDIRECTIONBITMAP windows).
type Fader interface {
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

// Resizer is an optional interface implemented by native windows
// whose content size, size limits and user resizability can change at runtime.
// All sizes are logical points of the content area.
type Resizer interface {
	// SetContentSize resizes the content area. The backend reports the new
	// size through a [RawResizeEvent], which may arrive later.
	SetContentSize(width, height float32)
	// SetSizeLimits bounds the content size the user can resize to. A zero
	// value on an axis means no limit on that side.
	SetSizeLimits(minWidth, minHeight, maxWidth, maxHeight float32)
	// SetResizable allows or forbids the user to resize the window.
	SetResizable(resizable bool)
}

// Positioner is an optional interface implemented by native windows
// the app can place on the desktop and whose position can be read. Wayland
// offers neither, so it does not implement it.
type Positioner interface {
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

// Floater is an optional interface implemented by native windows
// that can float above other windows, or stop doing so, at runtime.
type Floater interface {
	SetAlwaysOnTop(onTop bool)
}

// Fullscreener is an optional interface implemented by native windows that
// can enter and leave fullscreen at runtime.
type Fullscreener interface {
	// SetFullscreen enters or leaves fullscreen. The backend reports the new
	// content size through a [RawResizeEvent].
	SetFullscreen(fullscreen bool)
	// Fullscreen reports whether the window is fullscreen.
	Fullscreen() bool
}

// Maximizer is an optional interface implemented by native windows
// whose maximized and minimized state the app can set and read.
type Maximizer interface {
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

// Activator is an optional interface implemented by native windows that
// can take keyboard focus or ask the OS to draw the user's attention.
type Activator interface {
	// Focus raises the window and gives it keyboard focus, as far as the OS
	// lets a program do so.
	Focus()
	// RequestAttention asks the OS to flash or bounce the window's taskbar or
	// Dock entry until the user brings the window forward.
	RequestAttention()
}

// TitleBarStyler is an optional interface implemented by native windows that
// can switch between [TitleBarNative] and [TitleBarCustom] chrome at runtime.
// It returns true if the OS applied the change.
type TitleBarStyler interface {
	SetTitleBarStyle(style TitleBarStyle) bool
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

// ControlRegionSetter is an optional interface implemented by native windows
// that let app-drawn window controls take part in OS hit testing, so hovering
// a drawn maximise button shows the Windows 11 Snap Layouts flyout.
type ControlRegionSetter interface {
	// SetControlRegions replaces the published control rectangles. A nil or
	// empty slice withdraws them.
	SetControlRegions(regions []ControlRegion)
}

// Dragger is an optional interface implemented by native windows that can hand
// OS-driven window moves and edge resizes to the OS for custom titlebars.
// Windows without custom chrome (frameless panels, popups) may leave it
// unimplemented. Minimizing and maximizing go through [Maximizer], closing
// through [Window.Close], and the controls layout through [Reporter].
type Dragger interface {
	// StartDrag begins an OS-driven window move (drag-to-move).
	StartDrag()
	// StartResize begins an OS-driven resize along edge. It is a no-op when
	// the platform keeps native border resize handles active.
	StartResize(edge ResizeEdge)
}

// StartOptions is what the app asks of its backend when it starts it.
type StartOptions struct {
	// Accessory hides the application from the macOS Dock (appropriate for
	// tray-panel-only utilities).
	Accessory bool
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

// TrayOptions describes a system tray item to add. Zero values leave the
// property unset.
type TrayOptions struct {
	// Icon is the tray icon.
	Icon image.Image
	// Tooltip is the hover text.
	Tooltip string
	// Menu is the item's menu.
	Menu menu.Menu
}

// TrayService is an optional interface implemented by a backend whose system
// can have a tray. A backend without one does not implement it.
type TrayService interface {
	// SupportsTray reports whether a tray is available right now.
	SupportsTray() bool
	// AddTray adds an item to the system tray.
	AddTray(TrayOptions) (tray.Tray, error)
}

// Backend owns a shared OS event loop capable of hosting multiple native
// windows on the same platform thread. A backend that can have system tray
// items also implements [TrayService].
//
// The app owns the main thread and calls [Backend.PollEvents] in a loop.
// PollEvents returns only app events; the events of each window go to its
// [Inbox]. Wake and UploadTextures are safe from any goroutine; every other
// Backend method and every Window method except [Window.BeginFrame] and
// [Window.EndFrame] is called on the thread that calls PollEvents.
//
// Drawing is split between the backend and its windows: textures are shared by
// every window and uploaded through the backend, each window draws its own
// frames through [Window.BeginFrame] and [Window.EndFrame].
type Backend interface {
	// Traits returns the platform conventions of the backend, fixed for its
	// lifetime. It is safe to call before [Backend.Start].
	Traits() Traits
	// Start prepares the backend with the app's intent. It is called once,
	// before windows are created and before the first PollEvents.
	Start(StartOptions) error
	// UploadTextures applies pixel updates to the texture pages shared by
	// all windows. It is safe from any goroutine and may be called while
	// other windows draw. An upload affects only frames begun after it; frames
	// already submitted keep drawing with the pixels they were begun with
	// (the backend orders uploads after in-flight frames). The app does not
	// reuse a texture region until every frame that used it has finished.
	// Pixels are borrowed until the call returns; a backend that keeps them
	// must copy.
	UploadTextures(uploads []TextureUpload) error
	// CreateWindow creates a native window, hidden. The app shows it, usually
	// after its first frame. Every event of the window (input, resize, focus,
	// visibility, close request, window state, capability change and frame
	// completion) is posted to in, never returned by [Backend.PollEvents].
	CreateWindow(opts WindowOptions, in Inbox) (Window, error)
	// PollEvents waits until an OS event arrives, until passes, or Wake is
	// called, then returns the pending app events appended to buf, in the
	// order the OS produced them: [RawQuitRequestEvent], [RawDisplayLostEvent]
	// and [RawTraySupportEvent]. The zero until never waits. It also pumps
	// the OS, so window events reach their inboxes while it runs.
	PollEvents(until time.Time, buf []RawEvent) []RawEvent
	// Wake makes a waiting PollEvents return early, or the next one return at
	// once if none is waiting. It is safe from any goroutine, never blocks,
	// coalesces repeated calls into one native post and does nothing after
	// the backend is closed. Posting to an [Inbox] does not wake it.
	Wake()
	// Close releases the backend: the OS connection, the swapchains still
	// open and the GPU driver. The app closes its windows first and calls
	// Close once its loop ends, or to release a backend whose loop never
	// ran. It is safe to call more than once and before Start.
	Close() error
}
