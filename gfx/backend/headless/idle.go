package headless

import (
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/core/menu"
	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/gfx/host"
)

type tracker struct {
	mu      sync.Mutex
	busy    map[string]int
	tasks   map[string]*engine.Activity
	idle    chan struct{}
	waiters map[string]chan struct{}
	driver  Driver
}

// Observer binds the driver to an app before Run. The optional observer receives
// document notifications on their owning threads without participating in waits.
func (d Driver) Observer(next host.DocumentObserver) *host.LoopObserver {
	s := &d.app.loops
	s.driver = d
	o := &observer{tracker: s, next: next}

	return &host.LoopObserver{
		Pump:             s.resource("app pump"),
		Callbacks:        s.resource("app loop"),
		DocumentObserver: o,
	}
}

type observer struct {
	*tracker
	next host.DocumentObserver
}

var _ host.DocumentObserver = (*observer)(nil)

func (o *observer) ManagedMenu(w *host.Window, m menu.Menu, p geom.Point) {
	if o.next != nil {
		o.next.ManagedMenu(w, m, p)
	}
}
func (o *observer) Started(id backend.WindowID, w *host.Window) *engine.Activity {
	if o.next != nil {
		o.next.Started(id, w)
	}
	host.SetFrameClock(w, o.driver)

	return o.resource(fmt.Sprintf("window %v", id))
}
func (o *observer) Stopped(id backend.WindowID) {
	if o.next != nil {
		o.next.Stopped(id)
	}
	name := fmt.Sprintf("window %v", id)
	o.mu.Lock()
	delete(o.tasks, name)
	o.mu.Unlock()
	o.release(name)
}
func (s *tracker) start(name string) {
	if s.busy == nil {
		s.busy = map[string]int{}
	}
	if len(s.busy) == 0 {
		s.idle = make(chan struct{})
	}
	s.busy[name]++
}
func (s *tracker) resource(name string) *engine.Activity {
	a := engine.NewActivity(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.tasks[name] != nil && s.busy[name] == 0 {
			s.start(name)
		}
	}, func() { s.release(name) })
	s.mu.Lock()
	if s.tasks == nil {
		s.tasks = map[string]*engine.Activity{}
	}
	s.tasks[name] = a
	s.mu.Unlock()
	a.Busy()

	return a
}
func (s *tracker) release(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy[name] == 0 {
		return
	}
	s.busy[name]--
	if s.busy[name] == 0 {
		delete(s.busy, name)
		if ch := s.waiters[name]; ch != nil {
			close(ch)
			delete(s.waiters, name)
		}
	}
	if len(s.busy) == 0 {
		close(s.idle)
	}
}

// Idle signals the next idle transition of this observed document alone.
// Use it from tests that deliberately stall the pump, otherwise use Driver.Settle.
func (w *Window) Idle() <-chan struct{} {
	s := &w.app.loops
	name := fmt.Sprintf("window %v", w.id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if ch := s.waiters[name]; ch != nil {
		return ch
	}
	ch := make(chan struct{})
	if s.busy[name] == 0 {
		close(ch)

		return ch
	}
	if s.waiters == nil {
		s.waiters = make(map[string]chan struct{})
	}
	s.waiters[name] = ch

	return ch
}
func (s *tracker) wrap(name string, fn func()) func() {
	s.mu.Lock()
	s.start(name)
	s.mu.Unlock()

	return func() { defer s.release(name); fn() }
}

// Settle waits on the test goroutine for all observed loops and GPU work.
// A timeout names outstanding tasks. Production code never calls Settle.
func (d Driver) Settle() error { return d.WaitForIdle(2 * time.Second) }

// WaitForIdle bounds a test goroutine's wait for the current work to finish.
func (d Driver) WaitForIdle(limit time.Duration) error {
	s := &d.app.loops
	timer := time.NewTimer(limit)
	defer timer.Stop()
	for {
		s.mu.Lock()
		if len(s.busy) == 0 {
			s.mu.Unlock()

			return nil
		}
		idle := s.idle
		s.mu.Unlock()
		select {
		case <-idle:
			continue
		case <-timer.C:
			s.mu.Lock()
			defer s.mu.Unlock()
			var names []string
			for key := range s.busy {
				name := key
				if task := s.tasks[key]; task != nil {
					name += ": " + task.Current()
				}
				names = append(names, name)
			}
			if len(names) == 0 {
				return nil
			}
			slices.Sort(names)

			return fmt.Errorf("headless: busy after %s: %v", limit, names)
		}
	}
}
