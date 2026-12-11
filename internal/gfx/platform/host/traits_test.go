package host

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
				ShortcutOS:                "windows",
				TitleBarChrome:            backend.TitleBarChromeWindows,
				MenuOverlay:               backend.MenuOverlayWindows,
				RendersTrayMenusInApp:     true,
				DrawsPopupShadowsInClient: true,
				MenuBarAltKeys:            true,
			},
		},
		{
			name: "js",
			got:  traitsForJS(),
			want: backend.Traits{ShortcutOS: "js"},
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

func TestDefaultTraitsMatchesConventionSet(t *testing.T) {
	got := DefaultTraits()
	if got.ShortcutOS == "" {
		t.Fatal("DefaultTraits().ShortcutOS is empty")
	}
	switch got.ShortcutOS {
	case "darwin":
		if want := traitsForDarwin(); got != want {
			t.Fatalf("DefaultTraits() = %+v, want %+v", got, want)
		}
	case "windows":
		if want := traitsForWindows(); got != want {
			t.Fatalf("DefaultTraits() = %+v, want %+v", got, want)
		}
	case "js":
		if want := traitsForJS(); got != want {
			t.Fatalf("DefaultTraits() = %+v, want %+v", got, want)
		}
	case "linux":
		if want := traitsForLinuxDesktop(CaptureEnvironment().XDGCurrentDesktop); got != want {
			t.Fatalf("DefaultTraits() = %+v, want %+v", got, want)
		}
	default:
		if want := traitsForUnknown(); got != want {
			t.Fatalf("DefaultTraits() = %+v, want %+v", got, want)
		}
	}
}
