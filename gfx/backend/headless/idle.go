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
	"github.com/masterkeysrd/kite/internal/gfx/runtime"
)

type tracker struct {
	mu      sync.Mutex
	busy    map[string]int
	tasks   map[string]*engine.Activity
	idle    []*idleWait
	free    *trackedJob
	waiters map[string]chan struct{}
	driver  Driver
}

// Observer binds the driver to an app before Run. The optional observer receives
// document notifications on their owning threads without participating in waits.
func (d Driver) Observer(next runtime.DocumentObserver) *runtime.LoopObserver {
	s := &d.app.loops
	s.driver = d
	o := &observer{tracker: s, next: next}

	return &runtime.LoopObserver{
		Pump:             s.resource("app pump"),
		Callbacks:        s.resource("app loop"),
		DocumentObserver: o,
	}
}

type observer struct {
	*tracker
	next runtime.DocumentObserver
}

var _ runtime.DocumentObserver = (*observer)(nil)

func (o *observer) ManagedMenu(w *runtime.Window, m menu.Menu, p geom.Point) {
	if o.next != nil {
		o.next.ManagedMenu(w, m, p)
	}
}
func (o *observer) Started(id backend.WindowID, w *runtime.Window) *engine.Activity {
	if o.next != nil {
		o.next.Started(id, w)
	}
	runtime.SetFrameClock(w, o.driver)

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
	s.releaseLocked(name)
}

func (s *tracker) releaseLocked(name string) {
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
		for _, wait := range s.idle {
			wait.notify()
		}
	}
}

type idleWait struct {
	active bool
	ready  chan struct{}
	timer  *time.Timer
}

func (w *idleWait) notify() {
	if !w.active {
		return
	}

	select {
	case w.ready <- struct{}{}:
	default:
	}
}

func (s *tracker) beginWait(limit time.Duration) *idleWait {
	for _, w := range s.idle {
		if !w.active {
			w.active = true
			w.timer.Reset(limit)

			return w
		}
	}

	w := &idleWait{
		active: true,
		ready:  make(chan struct{}, 1),
		timer:  time.NewTimer(limit),
	}
	s.idle = append(s.idle, w)

	return w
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

type trackedJob struct {
	run  func()
	name string
	fn   func()
}

func (s *tracker) wrap(name string, fn func()) func() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.start(name)

	job := s.free
	s.free = nil
	if job == nil {
		job = new(trackedJob)
		job.run = func() {
			defer s.finish(job)
			job.fn()
		}
	}
	job.name, job.fn = name, fn

	return job.run
}

func (s *tracker) finish(job *trackedJob) {
	s.mu.Lock()
	defer s.mu.Unlock()
	job.fn = nil
	s.free = job
	s.releaseLocked(job.name)
}

// Settle waits on the test goroutine for all observed loops and GPU work.
// A timeout names outstanding tasks. Production code never calls Settle.
func (d Driver) Settle() error { return d.WaitForIdle(2 * time.Second) }

// WaitForIdle bounds a test goroutine's wait for the current work to finish.
func (d Driver) WaitForIdle(limit time.Duration) error {
	s := &d.app.loops
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.busy) == 0 {
		return nil
	}

	wait := s.beginWait(limit)
	defer func() {
		wait.timer.Stop()
		wait.active = false
	}()

	for len(s.busy) != 0 {
		s.mu.Unlock()
		select {
		case <-wait.ready:
			s.mu.Lock()
		case <-wait.timer.C:
			s.mu.Lock()

			return s.timeout(limit)
		}
	}

	return nil
}

func (s *tracker) timeout(limit time.Duration) error {
	if len(s.busy) == 0 {
		return nil
	}

	var names []string
	for key := range s.busy {
		name := key
		if task := s.tasks[key]; task != nil {
			name += ": " + task.Current()
		}
		names = append(names, name)
	}
	slices.Sort(names)

	return fmt.Errorf("headless: busy after %s: %v", limit, names)
}
