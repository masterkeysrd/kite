package present

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
	"github.com/masterkeysrd/kite/internal/gpu/gputest"
)

func TestLiveResizeStep(t *testing.T) {
	for _, tc := range []struct {
		name string
		hz   int
		wait time.Duration
	}{
		{"blocked", 0, time.Second / 60},
		{"blocked-fast", 144, time.Second / 144},
		{"matching", 60, 0},
		{"stale", 120, time.Second / 120},
	} {
		t.Run(tc.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r := newTestRenderer(new(gputest.Recorder))
				defer r.Close()
				w := newWrapped(r, &sizedWindow{})
				canvas := backend.RGBA8(14, 26, 31, 255)
				w.SetFrameCanvas(canvas)
				w.frame(t, 100, 80, 2)
				size := backend.RawResizeEvent{Width: 150, Height: 80, Scale: 2}
				request := make(chan backend.RawResizeEvent, 1)
				w.inbox = emitter(func(raw backend.RawEvent) {
					if ev, ok := raw.(*backend.RawResizeEvent); ok {
						request <- *ev
					}
				})
				gate := make(chan struct{})
				blocked := tc.name != "matching" && tc.name != "stale"
				if !blocked {
					close(gate)
				}
				go func() {
					ev := <-request
					<-gate
					if ev != size {
						t.Errorf("geometry %+v", ev)
					}
					if tc.name == "stale" {
						ev.Width = 100
					}
					list, ok := w.BeginFrame().(*backend.DisplayList)
					if !ok || list == nil {
						t.Error("no recording token")
						return
					}
					list.SetViewport(geom.Size{Width: ev.Width, Height: ev.Height}, ev.Scale)
					if _, err := w.EndFrame(); err != nil {
						t.Error(err)
					}
				}()
				start := time.Now()
				platform.ResizeStep(w.Swapchain, size, tc.hz, nil)
				synctest.Wait()
				if elapsed := time.Since(start); elapsed != tc.wait {
					t.Errorf("wait %v, want %v", elapsed, tc.wait)
				}
				if tc.wait == 0 {
					if w.Swapchain.width != 300 || w.resized != nil {
						t.Error("returned before matching presentation")
					}
				} else if w.Swapchain.width != 200 || w.canvas != canvas || w.resized != nil {
					t.Error("expected old buffer, canvas fill and no pending wait at timeout")
				}
				if blocked {
					close(gate)
					synctest.Wait()
					if w.Swapchain.width != 300 || w.resized != nil {
						t.Error("late presentation did not finish")
					}
				}
			})
		})
	}
}
