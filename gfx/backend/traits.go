package backend

import "time"

// DefaultQuitDeadline bounds the window vote when a backend has no preference.
const DefaultQuitDeadline = 5 * time.Second

// Traits describes OS-level behavioural conventions that shared UI code needs
// but must not derive from the OS name itself. A backend reports its Traits
// through [Backend.Traits]; the app carries them on the engine options so
// windows, panels, popups, and menus render with a single consistent
// convention set.
type Traits struct {
	// DoubleClickInterval overrides the shared 500 ms press interval when positive.
	DoubleClickInterval time.Duration
	// ContextMenuTiming selects when the secondary button requests a menu.
	ContextMenuTiming ContextMenuTiming
	// PrefersPopupOverlays keeps automatic managed menus in the host viewport.
	PrefersPopupOverlays bool
	// StayAfterLastWindow keeps a windowless app alive by default.
	StayAfterLastWindow bool
	// QuitDeadline bounds the window vote. Zero selects [DefaultQuitDeadline].
	QuitDeadline time.Duration
	// ShortcutOS names the shortcut-convention OS ("darwin", "windows",
	// "linux", "js", ...) passed to menu.ParseShortcut and
	// menu.FormatShortcut. "darwin" resolves "primary" to Super and renders
	// SF-style modifier glyphs; every other value uses Ctrl and text names.
	ShortcutOS string
	// TitleBarChrome selects the OS-native caption button visual preset for
	// app-drawn title bars when the platform supplies no native controls.
	TitleBarChrome TitleBarChrome
	// MenuOverlay selects the visual family for menu overlays, dropdowns,
	// floating panels, and menu toolbars.
	MenuOverlay MenuOverlayLook
	// AppMenuHostedByOS reports that the OS shell (such as the macOS global
	// NSMenu) hosts a window's application menu by default before the window
	// opens.
	AppMenuHostedByOS bool
	// RendersTrayMenusInApp reports that the native system tray cannot show
	// menu items itself, so the app must draw its own tray menus in-process.
	RendersTrayMenusInApp bool
	// DrawsPopupShadowsInClient reports that frameless popups on a
	// transparent surface draw their drop shadow inside the client area
	// rather than relying on the OS window manager.
	DrawsPopupShadowsInClient bool
	// TranslucentToolbarInk reports that menu toolbar icons render with the
	// OS's translucent toolbar ink (macOS) instead of full-strength label
	// colors.
	TranslucentToolbarInk bool
	// PrefersNativeContextMenus reports that the OS context menu is the
	// convention on this platform, so [PresentAuto] resolves to
	// [PresentNative] when the backend supports it.
	PrefersNativeContextMenus bool
	// MenuBarAltKeys reports the Windows and Linux menu bar keyboard
	// convention: Alt or F10 focuses an in-window menu bar, and the access key
	// of each entry (the letter after "&" in its label) is underlined while
	// Alt is held and opens it. It is off where the OS menu bar has no such
	// convention (macOS).
	MenuBarAltKeys bool
	// TitleBarDoubleClick is what double-clicking an empty part of a titlebar
	// does. The zero value maximizes or restores the window.
	TitleBarDoubleClick TitleBarDoubleClick
	// TitleBarRightClick is what right-clicking an empty part of a titlebar
	// does. The zero value opens the window menu.
	TitleBarRightClick TitleBarRightClick
}

// TitleBarRightClick is the action a titlebar right-click performs.
type TitleBarRightClick uint8

const (
	// TitleBarRightClickWindowMenu opens the window menu. It is the zero
	// value (Windows, Linux).
	TitleBarRightClickWindowMenu TitleBarRightClick = iota
	// TitleBarRightClickNone does nothing (macOS has no such convention).
	TitleBarRightClickNone
)

// ContextMenuTiming selects the secondary button transition for context menus.
type ContextMenuTiming uint8

const (
	// ContextMenuAuto defaults to a request on press.
	ContextMenuAuto ContextMenuTiming = iota
	// ContextMenuOnPress requests the menu after mousedown.
	ContextMenuOnPress
	// ContextMenuOnRelease requests the menu after mouseup.
	ContextMenuOnRelease
)

// TitleBarDoubleClick is the action a titlebar double-click performs.
type TitleBarDoubleClick uint8

const (
	// TitleBarDoubleClickMaximize maximizes the window, or restores it when
	// already maximized. It is the zero value (Windows, Linux, macOS zoom).
	TitleBarDoubleClickMaximize TitleBarDoubleClick = iota
	// TitleBarDoubleClickMinimize iconifies the window.
	TitleBarDoubleClickMinimize
	// TitleBarDoubleClickNone does nothing.
	TitleBarDoubleClickNone
)

// TitleBarChrome selects the caption button visual preset drawn by app-drawn
// title bars when the platform supplies no native window controls.
type TitleBarChrome uint8

const (
	// TitleBarChromeGNOME renders Ubuntu Yaru / GNOME Adwaita headerbar
	// buttons: crisp circular targets with subtle resting pills.
	TitleBarChromeGNOME TitleBarChrome = iota
	// TitleBarChromeKDE renders KDE Plasma Breeze circular buttons with
	// chevron glyphs and the Breeze red close hover.
	TitleBarChromeKDE
	// TitleBarChromeWindows renders Windows 11 Fluent full-height caption
	// buttons with sharp square glyphs and the Fluent red close hover.
	TitleBarChromeWindows
	// TitleBarChromeMacOS leaves caption drawing to the native traffic
	// lights; app buttons only appear when explicitly requested.
	TitleBarChromeMacOS
)

// MenuOverlayLook selects the visual family for menu overlays, dropdowns,
// floating panels, and menu toolbars.
type MenuOverlayLook uint8

const (
	// MenuOverlayGNOME follows GNOME Adwaita GtkPopoverMenu geometry and
	// inks (the generic fallback for Linux, WASM, and unknown OSes).
	MenuOverlayGNOME MenuOverlayLook = iota
	// MenuOverlayKDE follows KDE Plasma 6 Breeze QMenu geometry and inks.
	MenuOverlayKDE
	// MenuOverlayWindows follows WinUI 3 MenuFlyout (Fluent 2) geometry and
	// inks.
	MenuOverlayWindows
	// MenuOverlayMacOS follows macOS AppKit menu geometry and inks.
	MenuOverlayMacOS
)
