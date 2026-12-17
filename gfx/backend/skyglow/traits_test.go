package skyglow

import (
	"testing"

	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestTraitsForLinuxDesktop(t *testing.T) {
	for _, tc := range []struct {
		name    string
		desktop string
		want    backend.Traits
	}{
		{
			name:    "KDE Plasma",
			desktop: "KDE",
			want: backend.Traits{
				QuitDeadline:   backend.DefaultQuitDeadline,
				ShortcutOS:     "linux",
				TitleBarChrome: backend.TitleBarChromeKDE,
				MenuOverlay:    backend.MenuOverlayKDE,
				MenuBarAltKeys: true,
			},
		},
		{
			name:    "KDE Plasma colons",
			desktop: "KDEPlasma",
			want: backend.Traits{
				QuitDeadline:   backend.DefaultQuitDeadline,
				ShortcutOS:     "linux",
				TitleBarChrome: backend.TitleBarChromeKDE,
				MenuOverlay:    backend.MenuOverlayKDE,
				MenuBarAltKeys: true,
			},
		},
		{
			name:    "GNOME",
			desktop: "ubuntu:GNOME",
			want: backend.Traits{
				QuitDeadline:   backend.DefaultQuitDeadline,
				ShortcutOS:     "linux",
				TitleBarChrome: backend.TitleBarChromeGNOME,
				MenuOverlay:    backend.MenuOverlayGNOME,
				MenuBarAltKeys: true,
			},
		},
		{
			name:    "plain GNOME",
			desktop: "GNOME",
			want: backend.Traits{
				QuitDeadline:   backend.DefaultQuitDeadline,
				ShortcutOS:     "linux",
				TitleBarChrome: backend.TitleBarChromeGNOME,
				MenuOverlay:    backend.MenuOverlayGNOME,
				MenuBarAltKeys: true,
			},
		},
		{
			name:    "empty desktop falls back to GNOME",
			desktop: "",
			want: backend.Traits{
				QuitDeadline:   backend.DefaultQuitDeadline,
				ShortcutOS:     "linux",
				TitleBarChrome: backend.TitleBarChromeGNOME,
				MenuOverlay:    backend.MenuOverlayGNOME,
				MenuBarAltKeys: true,
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := traitsForLinuxDesktop(tc.desktop); got != tc.want {
				t.Fatalf("traitsForLinuxDesktop(%q) = %+v, want %+v", tc.desktop, got, tc.want)
			}
		})
	}
}

func TestTraitsPerOSConventionSets(t *testing.T) {
	for _, tc := range []struct {
		name string
		got  backend.Traits
		want backend.Traits
	}{
		{
			name: "darwin",
			got:  traitsForDarwin(),
			want: backend.Traits{
				QuitDeadline:          backend.DefaultQuitDeadline,
				StayAfterLastWindow:   true,
				ShortcutOS:            "darwin",
				TitleBarChrome:        backend.TitleBarChromeMacOS,
				MenuOverlay:           backend.MenuOverlayMacOS,
				AppMenuHostedByOS:     true,
				TranslucentToolbarInk: true,
				TitleBarRightClick:    backend.TitleBarRightClickNone,

				PrefersNativeContextMenus: true,
			},
		},
		{
			name: "windows",
			got:  traitsForWindows(),
			want: backend.Traits{
				QuitDeadline:              backend.DefaultQuitDeadline,
				ShortcutOS:                "windows",
				TitleBarChrome:            backend.TitleBarChromeWindows,
				MenuOverlay:               backend.MenuOverlayWindows,
				RendersTrayMenusInApp:     true,
				DrawsPopupShadowsInClient: true,
				MenuBarAltKeys:            true,
			},
		},
		{
			name: "unknown",
			got:  traitsForUnknown(),
			want: backend.Traits{ShortcutOS: "unknown"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.got != tc.want {
				t.Fatalf("traitsFor%s() = %+v, want %+v", tc.name, tc.got, tc.want)
			}
		})
	}
}

func TestTraitsForMatchesConventionSet(t *testing.T) {
	env := backend.Environment{XDGCurrentDesktop: "KDE"}
	got := traitsFor(env)
	var want backend.Traits
	switch got.ShortcutOS {
	case "darwin":
		want = traitsForDarwin()
		want.ContextMenuTiming = backend.ContextMenuOnPress
	case "windows":
		want = traitsForWindows()
		want.ContextMenuTiming = backend.ContextMenuOnRelease
	case "linux":
		want = traitsForLinuxDesktop(env.XDGCurrentDesktop)
		want.ContextMenuTiming = backend.ContextMenuOnPress
	default:
		want = traitsForUnknown()
	}
	want.DoubleClickInterval = systemDoubleClickInterval()
	if got != want {
		t.Fatalf("traitsFor = %+v, want %+v", got, want)
	}
}
