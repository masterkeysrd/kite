package backend

import "strings"

// Caps is the set of features a window reports through [Window.Capabilities].
type Caps uint64

const (
	// CapIME reports [Window.SetIMECaretRect] support.
	CapIME Caps = 1 << iota
	// CapAppMenu reports [AppMenuHoster] support.
	CapAppMenu
	// CapContextMenu reports [Window.ShowContextMenu] support.
	CapContextMenu
	// CapWindowMenu reports [Window.ShowWindowMenu] support.
	CapWindowMenu
	// CapPanel reports [Anchorer] support.
	CapPanel
	// CapScreenCoords reports [Window.MapPoint] and [Window.ShowAtScreen] support.
	CapScreenCoords
	// CapChildPopupWindow reports [Window.PlaceChild] support: popups created with
	// [WindowOptions.Parent] are placed relative to their parent.
	CapChildPopupWindow
	// CapTheme reports that the window reports the OS theme ([Reporter]).
	CapTheme
	// CapBackdrop reports support for see-through windows via [Window.SetBackdrop].
	CapBackdrop
	// CapOpacity reports [Window.SetTransparency] support.
	CapOpacity
	// CapTitleBar reports [Window.SetTitleBarStyle] support.
	CapTitleBar
	// CapWindowControls reports [Dragger] support.
	CapWindowControls
	// CapOverlayControls reports that native window controls stay visible when
	// content extends under the titlebar ([Reporter.HasOverlayControls]).
	CapOverlayControls
	// CapHitTestRegions reports [ControlRegionSetter] support: app-drawn
	// window controls take part in OS hit testing (Windows Snap Layouts).
	CapHitTestRegions
	// CapWindowSize reports [Resizer] support.
	CapWindowSize
	// CapWindowPosition reports [Positioner] support. Wayland has none: a
	// client can neither set nor read its position.
	CapWindowPosition
	// CapDisplay reports that the window can report its monitor
	// ([Reporter.Display]).
	CapDisplay
	// CapAlwaysOnTop reports [Floater] support.
	CapAlwaysOnTop
	// CapFullscreen supports requests to enter and leave fullscreen.
	CapFullscreen
	// CapWindowState supports maximize, minimize and restore requests.
	CapWindowState
	// CapActivation reports [Activator] support.
	CapActivation
	// CapCapture supports rendering a supplied display list into RGBA pixels.
	CapCapture
	// CapOutboundDrag reports [Window.StartOutboundDrag] support: the window
	// can hand a running in-app drag to the OS so other applications can
	// receive it.
	CapOutboundDrag
	// CapAccessibility reports [Window.UpdateAccessibility] and
	// [Window.AnnounceAccessibility] support: the window exposes the app's
	// accessibility tree to assistive technology.
	CapAccessibility
)

var capNames = [...]string{
	"IME", "AppMenu", "ContextMenu", "WindowMenu", "Panel", "ScreenCoords",
	"ChildPopupWindow", "Theme", "Backdrop",
	"Opacity", "TitleBar", "WindowControls", "OverlayControls",
	"HitTestRegions", "WindowSize", "WindowPosition", "Display",
	"AlwaysOnTop", "Fullscreen", "WindowState", "Activation", "Capture",
	"OutboundDrag", "Accessibility",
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
