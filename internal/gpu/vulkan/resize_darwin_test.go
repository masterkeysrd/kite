package vulkan

import (
	"testing"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gpu"
)

type retryProbe struct{ signals int }

var _ gpu.PresentWake = (*retryProbe)(nil)

func (p *retryProbe) WakePresent() { p.signals++ }

func TestQueueReleaseDuringRegistration(t *testing.T) {
	for _, when := range []string{"before registration", "after registration"} {
		t.Run(when, func(t *testing.T) {
			var q queueLock
			var p retryProbe
			q.Lock()
			if q.TryLock() {
				t.Fatal("initial attempt succeeded on a locked queue")
			}
			if when == "before registration" {
				q.Unlock()
			}
			presented := 0
			if q.register(&p) {
				presented++
				q.Unlock()
			} else {
				if when == "before registration" {
					t.Fatal("lost release before registration")
				}
				q.Unlock()
			}
			if p.signals == 1 && q.TryLock() {
				presented++
				q.Unlock()
			}
			wantSignals := 0
			if when == "after registration" {
				wantSignals = 1
			}
			if presented != 1 || p.signals != wantSignals || q.waiting.Load() != nil {
				t.Fatalf("presented %d times, wakes %d", presented, p.signals)
			}
		})
	}
}

func TestResizeQueueAndViewport(t *testing.T) {
	for _, width := range []uint32{480, 800, 1100} {
		d := new(device)
		s := &Surface{driver: &Driver{device: d}, swapchain: new(swapchain)}
		d.queueMu.Lock()
		ok, err := s.TryPresent(nil)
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
