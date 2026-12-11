package host

import (
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/xdg"
)

// traitsForDarwin returns the macOS convention set: AppKit menus and
// shortcuts, native traffic lights, a globally hosted app menu, and toolbar
// icon masks that bake their translucent ink alpha.
func traitsForDarwin() backend.Traits {
	return backend.Traits{
		ShortcutOS:            "darwin",
		TitleBarChrome:        backend.TitleBarChromeMacOS,
		MenuOverlay:           backend.MenuOverlayMacOS,
		AppMenuHostedByOS:     true,
		TranslucentToolbarInk: true,
		TitleBarRightClick:    backend.TitleBarRightClickNone,

		PrefersNativeContextMenus: true,
	}
}

// traitsForWindows returns the Windows convention set: WinUI Fluent menus and
// shortcuts, Fluent caption buttons, in-app tray menus, and client-drawn
// popup drop shadows on transparent surfaces.
func traitsForWindows() backend.Traits {
	return backend.Traits{
		ShortcutOS:                "windows",
		TitleBarChrome:            backend.TitleBarChromeWindows,
		MenuOverlay:               backend.MenuOverlayWindows,
		RendersTrayMenusInApp:     true,
		DrawsPopupShadowsInClient: true,
		MenuBarAltKeys:            true,
	}
}

// traitsForLinuxDesktop maps an XDG_CURRENT_DESKTOP value to the platform
// conventions for a Linux session. KDE Plasma sessions follow Breeze
// conventions; every other session falls back to GNOME Adwaita.
func traitsForLinuxDesktop(desktop string) backend.Traits {
	tr := backend.Traits{
		ShortcutOS:     "linux",
		TitleBarChrome: backend.TitleBarChromeGNOME,
		MenuOverlay:    backend.MenuOverlayGNOME,

		MenuBarAltKeys: true,
	}
	if xdg.IsKDE(desktop) {
		tr.TitleBarChrome = backend.TitleBarChromeKDE
		tr.MenuOverlay = backend.MenuOverlayKDE
	}
	return tr
}

// traitsForJS returns the browser (js/wasm) convention set: Ctrl-style
// shortcuts and the generic GNOME Adwaita visual fallback.
func traitsForJS() backend.Traits {
	return backend.Traits{ShortcutOS: "js"}
}

// traitsForUnknown returns the convention set for operating systems without a
// native GFX backend: Ctrl-style shortcuts and the generic fallback visuals.
func traitsForUnknown() backend.Traits {
	return backend.Traits{ShortcutOS: "unknown"}
}
