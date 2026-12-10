package host

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/xdg"
)

func TestTraitsForLinuxDesktop(t *testing.T) {
	for _, tc := range []struct {
		name    string
		desktop string
		want    platform.Traits
	}{
		{
			name:    "KDE Plasma",
			desktop: "KDE",
			want: platform.Traits{
				ShortcutOS:     "linux",
				TitleBarChrome: platform.TitleBarChromeKDE,
				MenuOverlay:    platform.MenuOverlayKDE,
				MenuBarAltKeys: true,
			},
		},
		{
			name:    "KDE Plasma colons",
			desktop: "KDEPlasma",
			want: platform.Traits{
				ShortcutOS:     "linux",
				TitleBarChrome: platform.TitleBarChromeKDE,
				MenuOverlay:    platform.MenuOverlayKDE,
				MenuBarAltKeys: true,
			},
		},
		{
			name:    "GNOME",
			desktop: "ubuntu:GNOME",
			want: platform.Traits{
				ShortcutOS:     "linux",
				TitleBarChrome: platform.TitleBarChromeGNOME,
				MenuOverlay:    platform.MenuOverlayGNOME,
				MenuBarAltKeys: true,
			},
		},
		{
			name:    "plain GNOME",
			desktop: "GNOME",
			want: platform.Traits{
				ShortcutOS:     "linux",
				TitleBarChrome: platform.TitleBarChromeGNOME,
				MenuOverlay:    platform.MenuOverlayGNOME,
				MenuBarAltKeys: true,
			},
		},
		{
			name:    "empty desktop falls back to GNOME",
			desktop: "",
			want: platform.Traits{
				ShortcutOS:     "linux",
				TitleBarChrome: platform.TitleBarChromeGNOME,
				MenuOverlay:    platform.MenuOverlayGNOME,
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
		got  platform.Traits
		want platform.Traits
	}{
		{
			name: "darwin",
			got:  traitsForDarwin(),
			want: platform.Traits{
				ShortcutOS:            "darwin",
				TitleBarChrome:        platform.TitleBarChromeMacOS,
				MenuOverlay:           platform.MenuOverlayMacOS,
				AppMenuHostedByOS:     true,
				TranslucentToolbarInk: true,
				TitleBarRightClick:    platform.TitleBarRightClickNone,

				PrefersNativeContextMenus: true,
			},
		},
		{
			name: "windows",
			got:  traitsForWindows(),
			want: platform.Traits{
				ShortcutOS:                "windows",
				TitleBarChrome:            platform.TitleBarChromeWindows,
				MenuOverlay:               platform.MenuOverlayWindows,
				RendersTrayMenusInApp:     true,
				DrawsPopupShadowsInClient: true,
				MenuBarAltKeys:            true,
			},
		},
		{
			name: "js",
			got:  traitsForJS(),
			want: platform.Traits{ShortcutOS: "js"},
		},
		{
			name: "unknown",
			got:  traitsForUnknown(),
			want: platform.Traits{ShortcutOS: "unknown"},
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
		if want := traitsForLinuxDesktop(xdg.CurrentDesktop()); got != want {
			t.Fatalf("DefaultTraits() = %+v, want %+v", got, want)
		}
	default:
		if want := traitsForUnknown(); got != want {
			t.Fatalf("DefaultTraits() = %+v, want %+v", got, want)
		}
	}
}
