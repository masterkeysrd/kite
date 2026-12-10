package platform

import "strings"

// Caps is a bit set of optional native window capabilities. Each bit mirrors
// one optional *Target interface; use [CapsOf] to derive the set for a window.
type Caps uint64

const (
	// CapIME reports [IMETarget] support.
	CapIME Caps = 1 << iota
	// CapAppMenu reports [AppMenuTarget] support.
	CapAppMenu
	// CapContextMenu reports [ContextMenuTarget] support.
	CapContextMenu
	// CapWindowMenu reports [WindowMenuTarget] support.
	CapWindowMenu
	// CapPanel reports [PanelTarget] support.
	CapPanel
	// CapScreenCoords reports [ScreenCoordsTarget] support.
	CapScreenCoords
	// CapFrameSync reports [FrameSyncTarget] support.
	CapFrameSync
	// CapChildPopups reports [ChildPopupTarget] support.
	CapChildPopups
	// CapChildPopupWindow reports [ChildPopupWindow] support.
	CapChildPopupWindow
	// CapTheme reports [ThemeTarget] support.
	CapTheme
	// CapBackdrop reports [BackdropTarget] support.
	CapBackdrop
	// CapTransparentSurface reports [TransparentSurfaceTarget] support.
	CapTransparentSurface
	// CapOpacity reports [OpacityTarget] support.
	CapOpacity
	// CapTitleBar reports [TitleBarTarget] support.
	CapTitleBar
	// CapWindowControls reports [WindowControlsTarget] support.
	CapWindowControls
	// CapOverlayControls reports [OverlayControlsTarget] support: native window
	// controls stay visible when content extends under the titlebar.
	CapOverlayControls
	// CapHitTestRegions reports [ControlRegionsTarget] support: app-drawn
	// window controls take part in OS hit testing (Windows Snap Layouts).
	CapHitTestRegions
	// CapWindowSize reports [WindowSizeTarget] support.
	CapWindowSize
	// CapWindowPosition reports [WindowPositionTarget] support. Wayland has
	// none: a client can neither set nor read its position.
	CapWindowPosition
	// CapDisplay reports [DisplayTarget] support.
	CapDisplay
	// CapAlwaysOnTop reports [AlwaysOnTopTarget] support.
	CapAlwaysOnTop
	// CapFullscreen reports [FullscreenTarget] support.
	CapFullscreen
	// CapWindowState reports [WindowStateTarget] support.
	CapWindowState
	// CapActivation reports [ActivationTarget] support.
	CapActivation
)

var capNames = [...]string{
	"IME", "AppMenu", "ContextMenu", "WindowMenu", "Panel", "ScreenCoords",
	"FrameSync", "ChildPopups", "ChildPopupWindow", "Theme", "Backdrop",
	"TransparentSurface", "Opacity", "TitleBar", "WindowControls",
	"OverlayControls", "HitTestRegions", "WindowSize", "WindowPosition",
	"Display", "AlwaysOnTop", "Fullscreen", "WindowState", "Activation",
}

// Has reports whether every capability in c is present in the set.
func (s Caps) Has(c Caps) bool { return s&c == c }

// String returns the set capability names joined by "|" in declaration
// order, or "none" for the empty set.
func (s Caps) String() string {
	var names []string
	for i, n := range capNames {
		if s&(1<<uint(i)) != 0 {
			names = append(names, n)
		}
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, "|")
}

// CapsReporter is an optional interface implemented by windows whose runtime
// capabilities differ from the interfaces they implement, such as a feature
// that is compiled in but unavailable on the running desktop.
type CapsReporter interface {
	Capabilities() Caps
}

// CapsOf returns the capabilities of w. Windows implementing [CapsReporter]
// are trusted; otherwise capabilities derive from interface assertions.
func CapsOf(w Window) Caps {
	if w == nil {
		return 0
	}
	if r, ok := w.(CapsReporter); ok {
		return r.Capabilities()
	}
	return assertedCaps(w)
}

func assertedCaps(w Window) Caps {
	var c Caps
	if _, ok := w.(IMETarget); ok {
		c |= CapIME
	}
	if _, ok := w.(AppMenuTarget); ok {
		c |= CapAppMenu
	}
	if _, ok := w.(ContextMenuTarget); ok {
		c |= CapContextMenu
	}
	if _, ok := w.(WindowMenuTarget); ok {
		c |= CapWindowMenu
	}
	if _, ok := w.(PanelTarget); ok {
		c |= CapPanel
	}
	if _, ok := w.(ScreenCoordsTarget); ok {
		c |= CapScreenCoords
	}
	if _, ok := w.(FrameSyncTarget); ok {
		c |= CapFrameSync
	}
	if _, ok := w.(ChildPopupTarget); ok {
		c |= CapChildPopups
	}
	if _, ok := w.(ChildPopupWindow); ok {
		c |= CapChildPopupWindow
	}
	if _, ok := w.(ThemeTarget); ok {
		c |= CapTheme
	}
	if _, ok := w.(BackdropTarget); ok {
		c |= CapBackdrop
	}
	if _, ok := w.(TransparentSurfaceTarget); ok {
		c |= CapTransparentSurface
	}
	if _, ok := w.(OpacityTarget); ok {
		c |= CapOpacity
	}
	if _, ok := w.(TitleBarTarget); ok {
		c |= CapTitleBar
	}
	if _, ok := w.(WindowControlsTarget); ok {
		c |= CapWindowControls
	}
	if _, ok := w.(OverlayControlsTarget); ok {
		c |= CapOverlayControls
	}
	if _, ok := w.(ControlRegionsTarget); ok {
		c |= CapHitTestRegions
	}
	if _, ok := w.(WindowSizeTarget); ok {
		c |= CapWindowSize
	}
	if _, ok := w.(WindowPositionTarget); ok {
		c |= CapWindowPosition
	}
	if _, ok := w.(DisplayTarget); ok {
		c |= CapDisplay
	}
	if _, ok := w.(AlwaysOnTopTarget); ok {
		c |= CapAlwaysOnTop
	}
	if _, ok := w.(FullscreenTarget); ok {
		c |= CapFullscreen
	}
	if _, ok := w.(WindowStateTarget); ok {
		c |= CapWindowState
	}
	if _, ok := w.(ActivationTarget); ok {
		c |= CapActivation
	}
	return c
}

// AssertedCaps returns capabilities derived purely from interface assertions,
// ignoring any [CapsReporter]. Backends use it to start from the compiled-in
// set and clear bits that are unavailable at runtime.
func AssertedCaps(w Window) Caps { return assertedCaps(w) }
