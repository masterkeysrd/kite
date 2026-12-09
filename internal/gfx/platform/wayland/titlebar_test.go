package wayland

import (
	"testing"

	"github.com/masterkeysrd/kite/internal/gfx/platform/contract"
)

func TestWantsFramelessDecorations(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts contract.WindowOptions
		want bool
	}{
		{"native default", contract.WindowOptions{}, false},
		{"custom titlebar", contract.WindowOptions{TitleBarStyle: contract.TitleBarCustom}, true},
		{"frameless", contract.WindowOptions{Frameless: true}, true},
		{"panel", contract.WindowOptions{Role: contract.WindowRolePanel}, true},
		{"custom panel", contract.WindowOptions{TitleBarStyle: contract.TitleBarCustom, Role: contract.WindowRolePanel}, true},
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
		edge contract.ResizeEdge
		want uint32
	}{
		{contract.ResizeEdgeNone, xdgResizeEdgeNone},
		{contract.ResizeEdgeTop, xdgResizeEdgeTop},
		{contract.ResizeEdgeBottom, xdgResizeEdgeBottom},
		{contract.ResizeEdgeLeft, xdgResizeEdgeLeft},
		{contract.ResizeEdgeRight, xdgResizeEdgeRight},
		{contract.ResizeEdgeTopLeft, xdgResizeEdgeTopLeft},
		{contract.ResizeEdgeTopRight, xdgResizeEdgeTopRight},
		{contract.ResizeEdgeBottomLeft, xdgResizeEdgeBottomLeft},
		{contract.ResizeEdgeBottomRight, xdgResizeEdgeBottomRight},
		{contract.ResizeEdge(99), xdgResizeEdgeNone},
	} {
		if got := waylandResizeEdge(tc.edge); got != tc.want {
			t.Errorf("waylandResizeEdge(%d) = %d, want %d", tc.edge, got, tc.want)
		}
	}
}
