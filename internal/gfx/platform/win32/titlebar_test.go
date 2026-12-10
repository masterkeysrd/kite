package win32

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestWantsCustomTitleBar(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts platform.WindowOptions
		want bool
	}{
		{"native default", platform.WindowOptions{}, false},
		{"custom", platform.WindowOptions{TitleBarStyle: platform.TitleBarCustom}, true},
		{"custom frameless", platform.WindowOptions{TitleBarStyle: platform.TitleBarCustom, Frameless: true}, false},
		{"custom panel", platform.WindowOptions{TitleBarStyle: platform.TitleBarCustom, Role: platform.WindowRolePanel}, false},
		{"native frameless", platform.WindowOptions{Frameless: true}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := wantsCustomTitleBar(tc.opts); got != tc.want {
				t.Errorf("wantsCustomTitleBar = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCalcCustomTitleBarClientRectNormalResizable(t *testing.T) {
	// 4px frame + 4px padded border = 8px on left/right/bottom, 0px on top (titlebar removed).
	l, top, r, b := calcCustomTitleBarClientRect(
		0, 0, 1000, 800,
		0, 0, 1920, 1040,
		4, 4, 4,
		true, false,
	)
	if l != 8 || top != 0 || r != -8 || b != -8 {
		t.Errorf("normal resizable insets = (%d, %d, %d, %d), want (8, 0, -8, -8)", l, top, r, b)
	}
}

func TestCalcCustomTitleBarClientRectNormalFixedSize(t *testing.T) {
	l, top, r, b := calcCustomTitleBarClientRect(
		0, 0, 1000, 800,
		0, 0, 1920, 1040,
		4, 4, 4,
		false, false,
	)
	if l != 0 || top != 0 || r != 0 || b != 0 {
		t.Errorf("normal fixed-size insets = (%d, %d, %d, %d), want all zero", l, top, r, b)
	}
}

func TestCalcCustomTitleBarClientRectMaximized(t *testing.T) {
	// Maximized window overhangs 8px past the 1920x1040 monitor work area.
	l, top, r, b := calcCustomTitleBarClientRect(
		-8, -8, 1928, 1048,
		0, 0, 1920, 1040,
		4, 4, 4,
		true, true,
	)
	if l != 8 || top != 8 || r != -8 || b != -8 {
		t.Errorf("maximized insets = (%d, %d, %d, %d), want (8, 8, -8, -8)", l, top, r, b)
	}
}

func TestCalcCustomTitleBarClientRectMaximizedNoWorkRectFallback(t *testing.T) {
	l, top, r, b := calcCustomTitleBarClientRect(
		-8, -8, 1928, 1048,
		0, 0, 0, 0,
		4, 4, 4,
		true, true,
	)
	if l != 8 || top != 8 || r != -8 || b != -8 {
		t.Errorf("maximized fallback insets = (%d, %d, %d, %d), want (8, 8, -8, -8)", l, top, r, b)
	}
}

func TestCalcCustomTitleBarClientRectMaximizedNoOverhang(t *testing.T) {
	l, top, r, b := calcCustomTitleBarClientRect(
		0, 0, 1920, 1040,
		0, 0, 1920, 1040,
		4, 4, 4,
		true, true,
	)
	if l != 0 || top != 0 || r != 0 || b != 0 {
		t.Errorf("maximized no-overhang insets = (%d, %d, %d, %d), want all zero", l, top, r, b)
	}
}

func TestCalcCustomTitleBarClientRectClampsNegativeBorders(t *testing.T) {
	l, top, r, b := calcCustomTitleBarClientRect(
		0, 0, 1000, 800,
		0, 0, 1920, 1040,
		-5, -5, -5,
		true, false,
	)
	if l != 0 || top != 0 || r != 0 || b != 0 {
		t.Errorf("negative borders = (%d, %d, %d, %d), want all zero", l, top, r, b)
	}
}

func TestHitTestCustomTitleBar(t *testing.T) {
	const (
		winW, winH       = 400, 300
		borderX, borderY = 8, 8
	)
	for _, tc := range []struct {
		name      string
		x, y      int32
		resizable bool
		maximized bool
		want      int32
	}{
		{"center is client", 200, 150, true, false, htClient},
		{"titlebar interior stays client for interactive widgets", 200, 16, true, false, htClient},
		{"top-left corner", 2, 2, true, false, htTopLeft},
		{"top-right corner", 398, 2, true, false, htTopRight},
		{"bottom-left corner", 2, 298, true, false, htBottomLeft},
		{"bottom-right corner", 398, 298, true, false, htBottomRight},
		{"top edge", 200, 2, true, false, htTop},
		{"bottom edge", 200, 298, true, false, htBottom},
		{"left edge", 2, 150, true, false, htLeft},
		{"right edge", 398, 150, true, false, htRight},
		{"maximized suppresses borders", 2, 2, true, true, htClient},
		{"maximized client area", 200, 150, true, true, htClient},
		{"not resizable suppresses borders", 2, 150, false, false, htClient},
		{"not resizable top strip", 200, 2, false, false, htClient},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := hitTestCustomTitleBar(tc.x, tc.y, winW, winH, borderX, borderY, tc.resizable, tc.maximized)
			if got != tc.want {
				t.Errorf("hitTestCustomTitleBar(%d, %d, resizable=%v, maximized=%v) = %d, want %d", tc.x, tc.y, tc.resizable, tc.maximized, got, tc.want)
			}
		})
	}
}

func TestResizeEdgeToHitTest(t *testing.T) {
	for _, tc := range []struct {
		edge platform.ResizeEdge
		want uint32
	}{
		{platform.ResizeEdgeNone, 0},
		{platform.ResizeEdgeTop, htTop},
		{platform.ResizeEdgeBottom, htBottom},
		{platform.ResizeEdgeLeft, htLeft},
		{platform.ResizeEdgeRight, htRight},
		{platform.ResizeEdgeTopLeft, htTopLeft},
		{platform.ResizeEdgeTopRight, htTopRight},
		{platform.ResizeEdgeBottomLeft, htBottomLeft},
		{platform.ResizeEdgeBottomRight, htBottomRight},
	} {
		if got := resizeEdgeToHitTest(tc.edge); got != tc.want {
			t.Errorf("resizeEdgeToHitTest(%d) = %d, want %d", tc.edge, got, tc.want)
		}
	}
}

func controlRect(x, y, w, h float32) geom.Rect {
	return geom.Rect{
		Origin: geom.Point{X: x, Y: y},
		Size:   geom.Size{Width: w, Height: h},
	}
}

func TestHitTestControlRegions(t *testing.T) {
	regions := []platform.ControlRegion{
		{Kind: platform.ControlMinimize, Rect: controlRect(700, 0, 46, 32)},
		{Kind: platform.ControlMaximize, Rect: controlRect(746, 0, 46, 32)},
		{Kind: platform.ControlClose, Rect: controlRect(792, 0, 46, 32)},
		{Kind: platform.ControlNone, Rect: controlRect(0, 0, 100, 32)},
	}
	for _, tc := range []struct {
		name  string
		x, y  int32
		scale float32
		want  int32
	}{
		{"caption area is not a control", 300, 10, 1, 0},
		{"minimize", 710, 10, 1, htMinButton},
		{"maximize", 760, 10, 1, htMaxButton},
		{"close", 800, 10, 1, htClose},
		{"right of the last control", 840, 10, 1, 0},
		{"below the controls", 760, 40, 1, 0},
		{"left edge is inclusive", 746, 0, 1, htMaxButton},
		{"right edge is exclusive", 792, 0, 1, htClose},
		{"unknown kind never matches", 50, 10, 1, 0},
		{"physical pixels follow the scale", 1520, 20, 2, htMaxButton},
		{"zero scale is treated as one", 760, 10, 0, htMaxButton},
		{"negative coordinates", -5, -5, 1, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := hitTestControlRegions(tc.x, tc.y, tc.scale, regions)
			if got != tc.want {
				t.Errorf("hitTestControlRegions(%d, %d, %v) = %d, want %d",
					tc.x, tc.y, tc.scale, got, tc.want)
			}
		})
	}
	if got := hitTestControlRegions(760, 10, 1, nil); got != 0 {
		t.Errorf("without regions = %d, want 0", got)
	}
}

func BenchmarkHitTestControlRegions(b *testing.B) {
	regions := []platform.ControlRegion{
		{Kind: platform.ControlMinimize, Rect: controlRect(700, 0, 46, 32)},
		{Kind: platform.ControlMaximize, Rect: controlRect(746, 0, 46, 32)},
		{Kind: platform.ControlClose, Rect: controlRect(792, 0, 46, 32)},
	}
	b.ReportAllocs()
	for b.Loop() {
		hitTestControlRegions(760, 10, 1.5, regions)
	}
}

func TestControlSysCommand(t *testing.T) {
	for _, tc := range []struct {
		name      string
		code      uintptr
		maximized bool
		want      uintptr
	}{
		{"minimize", htMinButton, false, scMinimize},
		{"maximize a restored window", htMaxButton, false, scMaximize},
		{"restore a maximized window", htMaxButton, true, scRestore},
		{"close", htClose, false, scClose},
		{"caption", htCaption, false, 0},
		{"client", htClient, true, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := controlSysCommand(tc.code, tc.maximized); got != tc.want {
				t.Errorf("controlSysCommand(%d, %v) = %#x, want %#x",
					tc.code, tc.maximized, got, tc.want)
			}
		})
	}
}

func TestIsMaximizedState(t *testing.T) {
	if !isMaximizedState(sizeMaximized) {
		t.Error("isMaximizedState(sizeMaximized) = false, want true")
	}
	for _, wp := range []uintptr{0, 1, 3} {
		if isMaximizedState(wp) {
			t.Errorf("isMaximizedState(%d) = true, want false", wp)
		}
	}
}
