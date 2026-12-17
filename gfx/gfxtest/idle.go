package gfxtest

import (
	"fmt"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/gfx/host"
)

const idleTimeout = 2 * time.Second

type loopSet struct {
	tb        testing.TB
	mu        sync.Mutex
	busy      map[string]int
	documents map[backend.WindowID]*host.Window
	menus     map[*host.Window]managedMenu
	idle      chan struct{}
}

func (s *loopSet) observe(tb testing.TB) *host.LoopObserver {
	s.tb = tb
	s.busy = make(map[string]int)
	s.documents = make(map[backend.WindowID]*host.Window)
	return &host.LoopObserver{
		Pump:             s.resource("app pump"),
		Callbacks:        s.resource("app callbacks"),
		DocumentObserver: s,
	}
}

var _ host.DocumentObserver = (*loopSet)(nil)

// Started registers a document on the backend thread before its first turn.
func (s *loopSet) Started(id backend.WindowID, w *host.Window) *engine.Activity {
	s.mu.Lock()
	s.documents[id] = w
	s.mu.Unlock()
	return s.resource(fmt.Sprintf("document %v", id))
}

// Stopped releases a document on the backend thread after its last turn.
func (s *loopSet) Stopped(id backend.WindowID) {
	s.mu.Lock()
	delete(s.menus, s.documents[id])
	delete(s.documents, id)
	s.mu.Unlock()
	s.release(fmt.Sprintf("document %v", id))
}

func (s *loopSet) resource(name string) *engine.Activity {
	a := engine.NewActivity(func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		if len(s.busy) == 0 {
			s.idle = make(chan struct{})
		}
		s.busy[name] = 1
	}, func() { s.release(name) })
	a.Busy()
	return a
}

func (s *loopSet) release(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy[name] == 0 {
		return
	}
	s.busy[name]--
	if s.busy[name] == 0 {
		delete(s.busy, name)
	}
	if len(s.busy) == 0 {
		close(s.idle)
	}
}

func (s *loopSet) command(fn func()) func() {
	if s.tb == nil {
		return fn
	}
	s.mu.Lock()
	if len(s.busy) == 0 {
		s.idle = make(chan struct{})
	}
	s.busy["platform commands"]++
	s.mu.Unlock()
	return func() {
		defer s.release("platform commands")
		fn()
	}
}

func (s *loopSet) wait() {
	s.tb.Helper()
	timer := time.NewTimer(idleTimeout)
	defer timer.Stop()
	for {
		s.mu.Lock()
		if len(s.busy) == 0 {
			s.mu.Unlock()
			return
		}
		idle := s.idle
		s.mu.Unlock()
		select {
		case <-idle:
		case <-timer.C:
			s.mu.Lock()
			names := slices.Sorted(maps.Keys(s.busy))
			s.mu.Unlock()
			if len(names) > 0 {
				s.tb.Fatalf("loops still busy after %s: %v", idleTimeout, names)
			}
			return
		}
	}
}

// WaitForIdle waits on the test goroutine for the app, platform and all
// document loops to finish their immediate work. Use after external changes.
func (p *FakePlatform) WaitForIdle() { p.app.loops.wait() }
