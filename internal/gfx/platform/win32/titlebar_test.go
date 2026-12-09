package win32

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

func TestWantsCustomTitleBar(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts contract.WindowOptions
		want bool
	}{
		{"native default", contract.WindowOptions{}, false},
		{"custom", contract.WindowOptions{TitleBarStyle: contract.TitleBarCustom}, true},
		{"custom frameless", contract.WindowOptions{TitleBarStyle: contract.TitleBarCustom, Frameless: true}, false},
		{"custom panel", contract.WindowOptions{TitleBarStyle: contract.TitleBarCustom, Role: contract.WindowRolePanel}, false},
		{"native frameless", contract.WindowOptions{Frameless: true}, false},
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
		edge contract.ResizeEdge
		want uint32
	}{
		{contract.ResizeEdgeNone, 0},
		{contract.ResizeEdgeTop, htTop},
		{contract.ResizeEdgeBottom, htBottom},
		{contract.ResizeEdgeLeft, htLeft},
		{contract.ResizeEdgeRight, htRight},
		{contract.ResizeEdgeTopLeft, htTopLeft},
		{contract.ResizeEdgeTopRight, htTopRight},
		{contract.ResizeEdgeBottomLeft, htBottomLeft},
		{contract.ResizeEdgeBottomRight, htBottomRight},
	} {
		if got := resizeEdgeToHitTest(tc.edge); got != tc.want {
			t.Errorf("resizeEdgeToHitTest(%d) = %d, want %d", tc.edge, got, tc.want)
		}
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
