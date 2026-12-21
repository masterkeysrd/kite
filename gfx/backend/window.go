package backend

import (
	"errors"
	"image"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/core/theme"
	"github.com/masterkeysrd/kite/core/tray"
)

// ErrFrameNotShown means presentation did not queue the frame for display.
var ErrFrameNotShown = errors.New("gfx: frame not shown")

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
// stay available through [Dragger] and [Window.Maximize].
type TitleBarStyle uint8

const (
	// TitleBarNative uses the default OS window chrome (titlebar with native
	// caption buttons and drag/resize frame).
	TitleBarNative TitleBarStyle = iota
	// TitleBarCustom extends content into the titlebar area so apps render
	// unified headerbars; native traffic-light buttons (macOS) or DWM window
	// management (Windows) and compositor move/resize (Wayland/X11) remain
	// available via [Dragger] and [Window.Maximize].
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

// ChildPlacement positions a popup relative to its parent.
type ChildPlacement struct {
	// Anchor is the parent-local rectangle the popup attaches to.
	Anchor geom.Rect
	// Size is the popup extent in logical points.
	Size geom.Size
	// Depth is the menu level. Submenus share their root's grab.
	Depth int
	// Placement selects the preferred edge and alignment.
	Placement Placement
	// Offset adjusts the position for menu padding and overlap.
	Offset geom.Point
	// Grab selects whether to request an explicit grab.
	Grab PopupGrab
	// GrabRefused reports a fallback on the polling thread before completion.
	GrabRefused func()
}

// FrameOutcome describes the recording handed back to [Window.EndFrame].
type FrameOutcome uint8

const (
	// FrameDiscarded means no list was retained or queued for drawing.
	FrameDiscarded FrameOutcome = iota
	// FrameKept identifies the first list held undrawn until Show.
	FrameKept
	// FrameSubmitted identifies a list queued for drawing.
	FrameSubmitted
)

// Window is a native window as the app sees it, created hidden by
// [Backend.CreateWindow].
//
// Its methods are of three kinds:
//
//   - Commands change or ask the native window: every method except the
//     reads and the frame methods below. A command may be called from any
//     goroutine, returns nothing and never waits. It runs on the window
//     system's thread; an answer arrives through its callback on the thread
//     that calls [Backend.PollEvents], in call order per window. An
//     operation the window's [Caps] do not include answers false. Every
//     backend, test backends included, dispatches through the window system
//     or enqueues the call, calls Wake and runs it inside PollEvents. Only a
//     frame target or a unit-test stub never reachable through a [Backend]
//     answers inline, and its doc comment says so.
//   - Reads (ID, Size, ColorScheme, Capabilities) return cached values and
//     never make a native call; each states which goroutine may call it.
//   - Frame methods (BeginFrame, EndFrame) belong to the window's host
//     goroutine alone.
type Window interface {
	// SetAppMenu queues a global menu update from any goroutine for CapAppMenu.
	SetAppMenu(menu.Menu)
	Anchorer
	// SetContentSize requests a logical content size from any goroutine.
	SetContentSize(width, height float32)
	// ID returns the stable identity on any goroutine, including after close.
	ID() WindowID
	// Size reads the initial logical extent and pixel scale on the app thread.
	// Hosts track subsequent changes through [RawResizeEvent].
	Size() (width, height, scaleFactor float32)
	// ColorScheme reads the initial system preference on the app thread.
	ColorScheme() theme.Scheme
	// Capabilities returns the latest published capability snapshot. It is
	// safe from any goroutine, never waits and makes no native call. The
	// backend publishes a new snapshot before it posts [RawCapsChangeEvent],
	// whose payload preserves that change even if another follows.
	Capabilities() Caps
	// SetTitle requests new title text on the app thread.
	SetTitle(string)
	// SetCursor requests the pointer shape on the app thread.
	SetCursor(Cursor)
	// SetIMECaretRect queues the text anchor from any goroutine without
	// waiting. Windows without CapIME ignore the command.
	SetIMECaretRect(IMECaret)
	// SetCanvasColor runs on the host at binding and when the canvas changes.
	// Dispatch both native background and exposed frame fill without waiting.
	SetCanvasColor(Color)
	// MapPoint requests client-to-screen conversion on the app thread and
	// answers once there, with false if CapScreenCoords is unavailable.
	MapPoint(geom.Point, func(geom.Point, bool))
	// ShowAtScreen requests a popup at a mapped point on the app thread.
	// Only windows with CapScreenCoords can show it.
	ShowAtScreen(geom.Point)
	// PlaceChild requests parent-relative placement on the app thread.
	// Report failure there if unsupported. Only depth zero takes a grab.
	PlaceChild(ChildPlacement, func(bool))
	// BeginFrame returns the surface for the next frame, owned by the backend
	// (pooled; see [Surface]) with an unset viewport: the caller sets it from
	// its own size. Without a live token it returns nil.
	BeginFrame() Surface
	// EndFrame finishes the host goroutine's recording without waiting for
	// presentation. FrameKept holds the first list undrawn until Show;
	// FrameSubmitted queues a draw. FrameDiscarded still applies texture
	// definitions. Revocation grants a replacement repaint token when the
	// surface becomes available. Errors can describe earlier draws.
	EndFrame() (FrameOutcome, error)
	// Maximize requests maximization from any goroutine without waiting.
	// PollEvents answers whether the request is supported and accepted.
	Maximize(func(bool))
	// Minimize requests iconification from any goroutine without waiting.
	// PollEvents answers whether the request is supported and accepted.
	Minimize(func(bool))
	// Restore requests normal display from any goroutine without waiting.
	// PollEvents answers whether the request is supported and accepted.
	Restore(func(bool))
	// SetFullscreen requests fullscreen or windowed mode from any goroutine
	// without waiting. PollEvents answers false for unsupported requests.
	// RawWindowStateEvent reports the actual state for all four commands.
	SetFullscreen(bool, func(bool))
	// Show maps the window once the first recording is complete.
	Show()
	// Hide unmaps the window without closing it.
	Hide()
	// Close requests teardown on the app thread after outstanding frames.
	Close()
	// ShowContextMenu reports whether the native menu opened at the point.
	ShowContextMenu(menu.Menu, geom.Point, func(bool))
	// ShowWindowMenu reports whether the system window menu opened.
	ShowWindowMenu(geom.Point, func(bool))
	// SetTransparency reports whether the native opacity change succeeded.
	SetTransparency(float32, func(bool))
	// SetTitleBarStyle reports whether the window accepted the new chrome.
	SetTitleBarStyle(TitleBarStyle, func(bool))
	// SetBackdrop reports whether a nonopaque backdrop became active.
	SetBackdrop(theme.Backdrop, func(bool))
	// StartOutboundDrag hands a running in-app drag to the OS from any
	// goroutine without waiting. The OS shows the drag over other applications
	// until the user drops or cancels it, then PollEvents answers with the
	// operation the receiver performed. Windows without CapOutboundDrag, and
	// drags that are canceled or rejected, answer [DragEffectNone].
	StartOutboundDrag(OutboundDrag, func(DragEffect))
	// UpdateAccessibility publishes the latest accessibility tree from any
	// goroutine without waiting. The window keeps its own copy, so the caller
	// may reuse the tree. Windows without CapAccessibility ignore it.
	UpdateAccessibility(a11y.Tree)
	// AnnounceAccessibility asks assistive technology to speak a message from
	// any goroutine without waiting. Windows without CapAccessibility ignore
	// it.
	AnnounceAccessibility(a11y.Announcement)
}

// IMECaret anchors candidate windows in logical client coordinates.
// The zero value deactivates text input.
type IMECaret struct {
	Rect   geom.Rect
	Active bool
}

// AppMenuHoster is an optional interface implemented by native windows whose
// OS/desktop shell can host an application menu outside the window (such as
// the macOS global NSMenu bar or KDE Global Menu over dbusmenu).
type AppMenuHoster interface {
	SetAppMenu(m menu.Menu)
	HasAppMenuHost() bool
}

// Anchorer supplies the panel commands of [Window].
type Anchorer interface {
	// ShowAnchored queues a show from any goroutine, at the screen anchor
	// when known and at the platform default otherwise.
	ShowAnchored(anchor geom.Rect, hasAnchor bool)
	// SetPinned queues the panel's blur policy from any goroutine.
	SetPinned(pinned bool)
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
// unimplemented. Minimizing and maximizing go through [Window.Maximize], closing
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

// TrayService supplies tray items on the polling thread.
type TrayService interface {
	// SupportsTray reports native availability on the polling thread.
	SupportsTray() bool
	// CreateTray creates a tray on the polling thread, in memory on web.
	CreateTray(TrayOptions) (tray.Tray, error)
}

// CaptureRequest describes a single offscreen draw independent of presentation.
type CaptureRequest struct {
	// List contains all definitions needed to draw the frame.
	List *DisplayList
	// Done receives owned pixels or an error on completion, on any goroutine.
	Done func(*image.RGBA, error)
}

// NoCapture implements the fallback for backends without CapCapture.
type NoCapture struct{}

// Capture reports unsupported readback immediately on the calling goroutine.
func (NoCapture) Capture(req CaptureRequest) {
	req.Done(nil, errors.New("gfx: pixel capture unsupported"))
}

// Backend owns a shared OS event loop for windows and tray items.
//
// The app owns the main thread and calls [Backend.PollEvents] in a loop.
// PollEvents returns only app events; the events of each window go to its
// [Inbox]. Wake and Capture are safe from any goroutine. The window loop owns
// [Window.BeginFrame], [Window.EndFrame] and [Window.SetCanvasColor].
// Other backend methods run on the thread that calls PollEvents.
type Backend interface {
	TrayService
	// Capture renders a self-contained list without changing any live window.
	// Any goroutine may submit it. The backend owns the list until it calls
	// Done exactly once, without blocking the caller. Requires CapCapture.
	Capture(CaptureRequest)
	// Traits returns the platform conventions of the backend, fixed for its
	// lifetime. It is safe to call before [Backend.Start].
	Traits() Traits
	// Start prepares the backend with the app's intent. It is called once,
	// before windows are created and before the first PollEvents.
	Start(StartOptions) error
	// CreateWindow creates a native window, hidden. The app shows it, usually
	// after its first frame. Every event of the window (input, resize, focus,
	// visibility, close request, window state, capability change and frame
	// completion) is posted to in, never returned by [Backend.PollEvents].
	CreateWindow(opts WindowOptions, in Inbox) (Window, error)
	// PollEvents waits until an OS event arrives, until passes, or Wake is
	// called, then returns the pending app events appended to buf, in the
	// order the OS produced them: [RawQuitRequestEvent], [RawDisplayLostEvent],
	// [RawTraySupportEvent] and [BackendError]. A zero until never waits. It pumps
	// the OS, so window events reach their inboxes while it runs. Window
	// commands accepted before the call starts have run on the window
	// system's thread when it returns; an answer that needs further work
	// (GPU negotiation) may arrive during a later call.
	PollEvents(until time.Time, buf []RawEvent) []RawEvent
	// Wake makes a waiting PollEvents return early, or the next one return at
	// once if none is waiting. It is safe from any goroutine, never blocks,
	// coalesces repeated calls into one native post and does nothing after
	// the backend is closed. Posting to an [Inbox] does not wake it.
	Wake()
	// WindowsClosed runs on the app thread during shutdown after the hosts
	// stop. Return true only when all requested native closes have finished;
	// until then the app keeps pumping PollEvents.
	WindowsClosed() bool
	// Close releases the backend: the OS connection, the swapchains still
	// open and the GPU driver. The app closes its windows first and calls
	// Close once its loop ends, or to release a backend whose loop never
	// ran. It is safe to call more than once and before Start.
	Close() error
}
