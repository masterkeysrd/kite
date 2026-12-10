package wayland

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

func TestWantsFramelessDecorations(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts platform.WindowOptions
		want bool
	}{
		{"native default", platform.WindowOptions{}, false},
		{"custom titlebar", platform.WindowOptions{TitleBarStyle: platform.TitleBarCustom}, true},
		{"frameless", platform.WindowOptions{Frameless: true}, true},
		{"panel", platform.WindowOptions{Role: platform.WindowRolePanel}, true},
		{"custom panel", platform.WindowOptions{TitleBarStyle: platform.TitleBarCustom, Role: platform.WindowRolePanel}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := wantsFramelessDecorations(tc.opts); got != tc.want {
				t.Errorf("wantsFramelessDecorations = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestWaylandResizeEdge(t *testing.T) {
	for _, tc := range []struct {
		edge platform.ResizeEdge
		want uint32
	}{
		{platform.ResizeEdgeNone, xdgResizeEdgeNone},
		{platform.ResizeEdgeTop, xdgResizeEdgeTop},
		{platform.ResizeEdgeBottom, xdgResizeEdgeBottom},
		{platform.ResizeEdgeLeft, xdgResizeEdgeLeft},
		{platform.ResizeEdgeRight, xdgResizeEdgeRight},
		{platform.ResizeEdgeTopLeft, xdgResizeEdgeTopLeft},
		{platform.ResizeEdgeTopRight, xdgResizeEdgeTopRight},
		{platform.ResizeEdgeBottomLeft, xdgResizeEdgeBottomLeft},
		{platform.ResizeEdgeBottomRight, xdgResizeEdgeBottomRight},
		{platform.ResizeEdge(99), xdgResizeEdgeNone},
	} {
		if got := waylandResizeEdge(tc.edge); got != tc.want {
			t.Errorf("waylandResizeEdge(%d) = %d, want %d", tc.edge, got, tc.want)
		}
	}
}
