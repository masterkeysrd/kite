package vulkan

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
)

func TestResizeQueueAndViewport(t *testing.T) {
	for _, width := range []uint32{480, 800, 1100} {
		d := new(device)
		s := &Surface{driver: &Driver{device: d}, swapchain: new(swapchain)}
		d.queueMu.Lock()
		ok, err := s.TryPresent()
		d.queueMu.Unlock()
		if ok || err != nil {
			t.Fatalf("busy queue: submitted=%v err=%v", ok, err)
		}
		list := new(backend.DisplayList)
		list.SetViewport(geom.Size{Width: 400, Height: 300}, 2)
		if got := s.frameViewport(list, width, 700); got != viewportOf(800, 600) {
			t.Errorf("extent %d: viewport %+v", width, got)
		}
	}
}
