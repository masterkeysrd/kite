package cocoa

import (
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/gfx/platform"
)

type resizeProbe struct {
	queue                     sync.Mutex
	wake                      platform.PresentWake
	done                      chan struct{}
	tries, regular, completed int
}

var _ platform.Frame = (*resizeProbe)(nil)
var _ platform.ResizeTarget = (*resizeProbe)(nil)

func (p *resizeProbe) ResizeFrame(backend.RawResizeEvent) <-chan struct{} { return p.done }

func (*resizeProbe) EndResize(<-chan struct{}) {}

func (*resizeProbe) TakeFrameLatency() (uintptr, bool) { return 0, false }

func (p *resizeProbe) TryPresent(wake platform.PresentWake) (bool, error) {
	p.tries++
	if !p.queue.TryLock() {
		p.wake = wake
		return false, nil
	}
	p.queue.Unlock()
	return true, nil
}

func (p *resizeProbe) Present() error {
	p.queue.Lock()
	defer p.queue.Unlock()
	p.regular++
	return nil
}

func TestResizePumpsPresentation(t *testing.T) {
	for _, name := range []string{"ready", "renderer owns queue"} {
		t.Run(name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				p := &resizeProbe{done: make(chan struct{})}
				frame := &presentation{frame: p, done: func(err error) {
					p.completed++
					if err != nil || p.completed != 1 {
						t.Errorf("completion %d: %v", p.completed, err)
						return
					}
					close(p.done)
				}}
				q := &presentQueue{head: frame, tail: frame, ready: make(chan struct{}, 1)}
				q.signal()
				busy := name == "renderer owns queue"
				if busy {
					p.queue.Lock()
				}
				start := time.Now()
				platform.ResizeStep(p, backend.RawResizeEvent{}, 120, q)
				if p.tries != 1 || p.regular != 0 {
					t.Fatalf("tries %d, blocking presents %d", p.tries, p.regular)
				}

				checkBusyFrame := func() {
					if time.Since(start) != time.Second/120 || q.head != frame || p.completed != 0 {
						t.Fatal("busy present did not survive the deadline")
					}
					q.drain()
					if p.tries != 2 || p.regular != 0 || q.head != frame || p.completed != 0 {
						t.Fatal("normal drain lost or blocked on the pending frame")
					}
					p.queue.Unlock()
					if p.wake == nil {
						t.Fatal("no retry requested")
					}
					p.wake.WakePresent()
					p.wake.WakePresent()
					if len(q.ready) != 1 || !q.posted {
						t.Fatal("retry not coalesced")
					}
					q.drain()
					p.wake.WakePresent()
					q.drain()
					if p.tries != 3 || p.regular != 0 {
						t.Fatal("normal presentation did not resume exactly once without waiting")
					}
				}

				if busy {
					checkBusyFrame()
				} else if time.Since(start) != 0 {
					t.Fatal("ready frame waited for timeout")
				}
				if p.completed != 1 || q.head != nil || q.tail != nil {
					t.Fatal("presentation not completed exactly once")
				}
			})
		})
	}
}
