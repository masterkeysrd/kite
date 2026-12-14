package interest

import "sync/atomic"

// State tracks close-request listeners on the target's owning loop.
type State struct {
	flag *atomic.Bool
}

type target interface {
	// closeFlag returns the shared flag, allocating it only on the owning loop.
	closeFlag() *atomic.Bool
}

func (s *State) closeFlag() *atomic.Bool {
	if s.flag == nil {
		s.flag = new(atomic.Bool)
	}
	return s.flag
}

// Watch binds on the owning loop and returns a reader safe on any goroutine.
func Watch(t target) func() bool {
	return t.closeFlag().Load
}

// Publish records the current listener count on the owning loop.
func Publish(s *State, count int) {
	s.closeFlag().Store(count != 0)
}
