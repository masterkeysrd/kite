package gfxtest

import (
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/gfx/backend"
	"github.com/masterkeysrd/kite/gfx/backend/headless"
	"github.com/masterkeysrd/kite/internal/engine"
	"github.com/masterkeysrd/kite/internal/gfx/host"
)

const idleTimeout = 2 * time.Second

type loopSet struct {
	tb        testing.TB
	mu        sync.Mutex
	driver    headless.Driver
	documents map[backend.WindowID]*host.Window
	menus     map[*host.Window]managedMenu
}

var _ host.DocumentObserver = (*loopSet)(nil)

// Started registers a document on the backend thread before its first turn.
func (s *loopSet) Started(id backend.WindowID, w *host.Window) *engine.Activity {
	s.mu.Lock()
	s.documents[id] = w
	s.mu.Unlock()

	return nil
}

// Stopped releases a document on the backend thread after its last turn.
func (s *loopSet) Stopped(id backend.WindowID) {
	s.mu.Lock()
	delete(s.menus, s.documents[id])
	delete(s.documents, id)
	s.mu.Unlock()
}

func (s *loopSet) wait() {
	s.tb.Helper()
	if err := s.driver.Settle(); err != nil {
		s.tb.Fatal(err)
	}
}

// WaitForIdle waits on the test goroutine for all immediate work or fails the test.
func (p *Driver) WaitForIdle() { p.loops.wait() }
