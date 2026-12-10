package host

import (
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/xdg"
)

// traitsForLinuxDesktop maps an XDG_CURRENT_DESKTOP value to the platform
// conventions for a Linux session. KDE Plasma sessions follow Breeze
// conventions; every other session falls back to GNOME Adwaita.
func traitsForLinuxDesktop(desktop string) platform.Traits {
	tr := platform.Traits{
		ShortcutOS:     "linux",
		TitleBarChrome: platform.TitleBarChromeGNOME,
		MenuOverlay:    platform.MenuOverlayGNOME,
	}
	if xdg.IsKDE(desktop) {
		tr.TitleBarChrome = platform.TitleBarChromeKDE
		tr.MenuOverlay = platform.MenuOverlayKDE
	}
	return tr
}
