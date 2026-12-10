package host

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestResolvePresentation(t *testing.T) {
	const (
		auto    = platform.PresentAuto
		native  = platform.PresentNative
		managed = platform.PresentManaged
	)
	tests := []struct {
		name      string
		p         platform.Presentation
		renderer  bool
		preferred bool
		supported bool
		want      platform.Presentation
		warned    bool
	}{
		{"auto, traits native", auto, false, true, true, native, false},
		{"auto, traits managed", auto, false, false, true, managed, false},
		{"auto, preferred but unsupported", auto, false, true, false, managed, false},
		{"auto with renderer", auto, true, true, true, managed, false},
		{"native supported", native, false, false, true, native, false},
		{"native supported with renderer", native, true, false, true, native, false},
		{"native unsupported warns", native, false, false, false, managed, true},
		{"native unsupported with renderer", native, true, false, false, managed, false},
		{"managed", managed, false, true, true, managed, false},
		{"managed with renderer", managed, true, true, true, managed, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, warn := ResolvePresentation(
				"ContextMenu", tc.p, tc.renderer, tc.preferred, tc.supported,
			)
			if got != tc.want {
				t.Errorf("presentation = %v, want %v", got, tc.want)
			}
			if (warn != nil) != tc.warned {
				t.Errorf("warning = %v, want warned=%v", warn, tc.warned)
			}
		})
	}
}

func TestResolveContextMenuReadsCapsAndTraits(t *testing.T) {
	h, err := New(State{Traits: platform.Traits{
		ShortcutOS:                "darwin",
		PrefersNativeContextMenus: true,
	}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	got, _ := h.ResolveContextMenu(platform.PresentAuto, false, platform.CapContextMenu)
	if got != platform.PresentNative {
		t.Errorf("auto with cap = %v, want Native", got)
	}
	got, _ = h.ResolveContextMenu(platform.PresentAuto, false, 0)
	if got != platform.PresentManaged {
		t.Errorf("auto without cap = %v, want Managed", got)
	}
}

func TestResolveAppMenu(t *testing.T) {
	h, err := New(State{Traits: platform.Traits{ShortcutOS: "linux"}})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	const (
		auto    = platform.PresentAuto
		native  = platform.PresentNative
		managed = platform.PresentManaged
		bar     = platform.CapAppMenu
	)
	for _, tc := range []struct {
		name     string
		p        platform.Presentation
		renderer bool
		caps     platform.Caps
		want     platform.Presentation
		warns    bool
	}{
		{"auto with global menu", auto, false, bar, native, false},
		{"auto without global menu", auto, false, 0, managed, false},
		{"auto with renderer", auto, true, bar, managed, false},
		{"native with global menu", native, false, bar, native, false},
		{"native without global menu", native, false, 0, managed, true},
		{"native without it, renderer", native, true, 0, managed, false},
		{"managed with global menu", managed, false, bar, managed, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, warn := h.ResolveAppMenu(tc.p, tc.renderer, tc.caps)
			if got != tc.want || (warn != nil) != tc.warns {
				t.Errorf("got %v warn=%v, want %v warn=%v", got, warn, tc.want, tc.warns)
			}
		})
	}
}

func TestResolveTitleBarControls(t *testing.T) {
	const (
		auto    = platform.PresentAuto
		native  = platform.PresentNative
		managed = platform.PresentManaged

		areaNative  = platform.TitleBarAreaNative
		areaOverlay = platform.TitleBarAreaOverlay
		areaNone    = platform.TitleBarAreaNone
	)
	tests := []struct {
		name     string
		area     platform.TitleBarArea
		p        platform.Presentation
		renderer bool
		caps     platform.Caps
		want     platform.Presentation
		warned   bool
	}{
		{"native area is native", areaNative, auto, false, 0, native, false},
		{"native area ignores managed request", areaNative, managed, true, 0, native, false},
		{"overlay auto with native controls", areaOverlay, auto, false,
			platform.CapOverlayControls, native, false},
		{"overlay auto without native controls", areaOverlay, auto, false, 0, managed, false},
		{"overlay auto with renderer", areaOverlay, auto, true,
			platform.CapOverlayControls, managed, false},
		{"overlay native with renderer and cap", areaOverlay, native, true,
			platform.CapOverlayControls, native, false},
		{"overlay native without cap warns", areaOverlay, native, false, 0, managed, true},
		{"overlay native without cap, renderer", areaOverlay, native, true, 0, managed, false},
		{"overlay managed", areaOverlay, managed, false,
			platform.CapOverlayControls, managed, false},
		{"none auto", areaNone, auto, false, platform.CapOverlayControls, managed, false},
		{"none native warns", areaNone, native, false,
			platform.CapOverlayControls, managed, true},
	}
	h := newTestHost(t, "linux", 0, true, Config{})
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, warn := h.ResolveTitleBarControls(tc.area, tc.p, tc.renderer, tc.caps)
			if got != tc.want {
				t.Errorf("controls = %v, want %v", got, tc.want)
			}
			if (warn != nil) != tc.warned {
				t.Errorf("warning = %v, want warned=%v", warn, tc.warned)
			}
		})
	}
}

func TestResolveSurfaceTitleBarControls(t *testing.T) {
	h := newTestHost(t, "linux", platform.CapOverlayControls, true, Config{})
	res, warns, err := h.Resolve(SurfaceSpec{TitleBarArea: platform.TitleBarAreaOverlay})
	if err != nil || len(warns) != 0 {
		t.Fatalf("Resolve: err=%v warns=%v", err, warns)
	}
	if res.Spec.TitleBarControls != platform.PresentNative {
		t.Errorf("controls = %v, want Native", res.Spec.TitleBarControls)
	}
	res, _, _ = h.Resolve(SurfaceSpec{
		TitleBarArea:     platform.TitleBarAreaOverlay,
		TitleBarControls: platform.PresentManaged,
	})
	if res.Spec.TitleBarControls != platform.PresentManaged {
		t.Errorf("controls = %v, want Managed", res.Spec.TitleBarControls)
	}
}

func TestResolveSurfaceContextMenu(t *testing.T) {
	h := newTestHost(t, "linux", 0, true, Config{})
	res, warns, err := h.Resolve(SurfaceSpec{ContextMenu: platform.PresentNative})
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if res.Spec.ContextMenu != platform.PresentManaged {
		t.Errorf("ContextMenu = %v, want Managed", res.Spec.ContextMenu)
	}
	if len(warns) != 1 || warns[0].Field != "ContextMenu" {
		t.Errorf("warnings = %v, want one ContextMenu warning", warns)
	}

	_, warns, err = h.Resolve(SurfaceSpec{
		ContextMenu:         platform.PresentNative,
		ContextMenuRenderer: true,
	})
	if err != nil || len(warns) != 0 {
		t.Errorf("with renderer: err=%v warns=%v, want none", err, warns)
	}

	if _, _, err = h.Resolve(SurfaceSpec{ContextMenu: 9}); err == nil {
		t.Error("unknown presentation must be an error")
	}
}
