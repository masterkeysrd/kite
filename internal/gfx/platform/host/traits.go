package host

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/xdg"
)

// traitsForDarwin returns the macOS convention set: AppKit menus and
// shortcuts, native traffic lights, a globally hosted app menu, and toolbar
// icon masks that bake their translucent ink alpha.
func traitsForDarwin() platform.Traits {
	return platform.Traits{
		ShortcutOS:            "darwin",
		TitleBarChrome:        platform.TitleBarChromeMacOS,
		MenuOverlay:           platform.MenuOverlayMacOS,
		AppMenuHostedByOS:     true,
		TranslucentToolbarInk: true,
		TitleBarRightClick:    platform.TitleBarRightClickNone,

		PrefersNativeContextMenus: true,
	}
}

// traitsForWindows returns the Windows convention set: WinUI Fluent menus and
// shortcuts, Fluent caption buttons, in-app tray menus, and client-drawn
// popup drop shadows on transparent surfaces.
func traitsForWindows() platform.Traits {
	return platform.Traits{
		ShortcutOS:                "windows",
		TitleBarChrome:            platform.TitleBarChromeWindows,
		MenuOverlay:               platform.MenuOverlayWindows,
		RendersTrayMenusInApp:     true,
		DrawsPopupShadowsInClient: true,
		MenuBarAltKeys:            true,
	}
}

// traitsForLinuxDesktop maps an XDG_CURRENT_DESKTOP value to the platform
// conventions for a Linux session. KDE Plasma sessions follow Breeze
// conventions; every other session falls back to GNOME Adwaita.
func traitsForLinuxDesktop(desktop string) platform.Traits {
	tr := platform.Traits{
		ShortcutOS:     "linux",
		TitleBarChrome: platform.TitleBarChromeGNOME,
		MenuOverlay:    platform.MenuOverlayGNOME,

		MenuBarAltKeys: true,
	}
	if xdg.IsKDE(desktop) {
		tr.TitleBarChrome = platform.TitleBarChromeKDE
		tr.MenuOverlay = platform.MenuOverlayKDE
	}
	return tr
}

// traitsForJS returns the browser (js/wasm) convention set: Ctrl-style
// shortcuts and the generic GNOME Adwaita visual fallback.
func traitsForJS() platform.Traits {
	return platform.Traits{ShortcutOS: "js"}
}

// traitsForUnknown returns the convention set for operating systems without a
// native GFX backend: Ctrl-style shortcuts and the generic fallback visuals.
func traitsForUnknown() platform.Traits {
	return platform.Traits{ShortcutOS: "unknown"}
}
