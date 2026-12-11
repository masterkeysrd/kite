package backend

import "strings"

// Caps is a bit set of optional native window capabilities. Each bit mirrors
// one optional capability interface; use [CapsOf] to derive the set for a
// window. A window implementing [Reporter] is asserted to report the theme,
// the display and overlay controls; one that cannot know a fact clears its bit
// in [CapsReporter].
type Caps uint64

const (
	// CapIME reports [IMECaretSetter] support.
	CapIME Caps = 1 << iota
	// CapAppMenu reports [AppMenuHoster] support.
	CapAppMenu
	// CapContextMenu reports [ContextMenuShower] support.
	CapContextMenu
	// CapWindowMenu reports [WindowMenuShower] support.
	CapWindowMenu
	// CapPanel reports [Anchorer] support.
	CapPanel
	// CapScreenCoords reports [ScreenMapper] support.
	CapScreenCoords
	// CapFrameSync reports [FrameSyncTarget] support.
	CapFrameSync
	// CapChildPopups reports [ChildPopupTarget] support.
	CapChildPopups
	// CapChildPopupWindow reports [PopupPlacer] support.
	CapChildPopupWindow
	// CapTheme reports that the window reports the OS theme ([Reporter]).
	CapTheme
	// CapBackdrop reports [Backdropper] support: the window can be see-through,
	// with or without a material ([theme.BackdropTransparent] and the others).
	CapBackdrop
	// CapOpacity reports [Fader] support.
	CapOpacity
	// CapTitleBar reports [TitleBarStyler] support.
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
	// CapFullscreen reports [Fullscreener] support.
	CapFullscreen
	// CapWindowState reports [Maximizer] support.
	CapWindowState
	// CapActivation reports [Activator] support.
	CapActivation
)

var capNames = [...]string{
	"IME", "AppMenu", "ContextMenu", "WindowMenu", "Panel", "ScreenCoords",
	"FrameSync", "ChildPopups", "ChildPopupWindow", "Theme", "Backdrop",
	"Opacity", "TitleBar", "WindowControls", "OverlayControls",
	"HitTestRegions", "WindowSize", "WindowPosition", "Display",
	"AlwaysOnTop", "Fullscreen", "WindowState", "Activation",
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

func assertedCaps(w any) Caps {
	var c Caps
	if _, ok := w.(IMECaretSetter); ok {
		c |= CapIME
	}
	if _, ok := w.(AppMenuHoster); ok {
		c |= CapAppMenu
	}
	if _, ok := w.(ContextMenuShower); ok {
		c |= CapContextMenu
	}
	if _, ok := w.(WindowMenuShower); ok {
		c |= CapWindowMenu
	}
	if _, ok := w.(Anchorer); ok {
		c |= CapPanel
	}
	if _, ok := w.(ScreenMapper); ok {
		c |= CapScreenCoords
	}
	if _, ok := w.(FrameSyncTarget); ok {
		c |= CapFrameSync
	}
	if _, ok := w.(ChildPopupTarget); ok {
		c |= CapChildPopups
	}
	if _, ok := w.(PopupPlacer); ok {
		c |= CapChildPopupWindow
	}
	if _, ok := w.(Reporter); ok {
		c |= CapTheme | CapDisplay | CapOverlayControls
	}
	if _, ok := w.(Backdropper); ok {
		c |= CapBackdrop
	}
	if _, ok := w.(Fader); ok {
		c |= CapOpacity
	}
	if _, ok := w.(TitleBarStyler); ok {
		c |= CapTitleBar
	}
	if _, ok := w.(Dragger); ok {
		c |= CapWindowControls
	}
	if _, ok := w.(ControlRegionSetter); ok {
		c |= CapHitTestRegions
	}
	if _, ok := w.(Resizer); ok {
		c |= CapWindowSize
	}
	if _, ok := w.(Positioner); ok {
		c |= CapWindowPosition
	}
	if _, ok := w.(Floater); ok {
		c |= CapAlwaysOnTop
	}
	if _, ok := w.(Fullscreener); ok {
		c |= CapFullscreen
	}
	if _, ok := w.(Maximizer); ok {
		c |= CapWindowState
	}
	if _, ok := w.(Activator); ok {
		c |= CapActivation
	}
	return c
}

// AssertedCaps returns capabilities derived purely from interface assertions,
// ignoring any [CapsReporter]. Backends use it to start from the compiled-in
// set and clear bits that are unavailable at runtime.
func AssertedCaps(w any) Caps { return assertedCaps(w) }
