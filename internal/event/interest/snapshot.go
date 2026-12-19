package interest

import "sync/atomic"

// Registration holds a listener's options and cancellation state.
type Registration[L any] struct {
	ID        uint64
	Listener  L
	Capture   bool
	Once      bool
	Passive   bool
	Cancelled atomic.Bool
}

// Snapshot is an opaque view of one target's registrations on its owning loop.
type Snapshot[L any] struct {
	entries []*Registration[L]
}

// View borrows entries until the next registration change on the owning loop.
func View[L any](entries []*Registration[L]) Snapshot[L] {
	return Snapshot[L]{entries: entries}
}

// Append copies the borrowed list into dispatch scratch before user code runs.
func Append[L any](dst []*Registration[L], view Snapshot[L]) []*Registration[L] {
	return append(dst, view.entries...)
}
