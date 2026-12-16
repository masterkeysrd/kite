//go:build kitestrict

package engine

import "sync/atomic"

const checkTasks = true

type taskScope struct {
	idle atomic.Bool
}

func (s *taskScope) leave() { s.idle.Store(true) }

func (s *taskScope) enter() bool { return s.idle.Swap(false) }

// AssertInTask rejects DOM calls from any goroutine while the loop is idle.
func (s *taskScope) AssertInTask() {
	if s.idle.Load() {
		panic("kite: DOM access while the document loop is idle")
	}
}
