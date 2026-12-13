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
	done                      chan struct{}
	tries, regular, completed int
}

var _ platform.Frame = (*resizeProbe)(nil)
var _ platform.ResizeTarget = (*resizeProbe)(nil)

func (p *resizeProbe) ResizeFrame(backend.RawResizeEvent) <-chan struct{} { return p.done }

func (*resizeProbe) EndResize(<-chan struct{}) {}

func (p *resizeProbe) TryPresent() (bool, error) {
	p.tries++
	if !p.queue.TryLock() {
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
				if busy {
					p.queue.Unlock()
					if time.Since(start) != time.Second/120 || q.head != frame || p.completed != 0 {
						t.Fatal("busy present did not survive the deadline")
					}
					q.drain()
					if p.regular != 1 {
						t.Fatal("normal presentation did not resume")
					}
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
