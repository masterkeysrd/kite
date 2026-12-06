package wake

import "sync/atomic"

// Batch coalesces concurrent Wake requests into a single pending signal.
type Batch struct {
	pending atomic.Bool
}

// Request marks a wake as pending and reports whether the caller transitioned the
// batch from idle to pending.
func (b *Batch) Request() bool {
	return b.pending.CompareAndSwap(false, true)
}

// Consume clears the pending wake flag.
func (b *Batch) Consume() {
	b.pending.Store(false)
}

// Pending reports whether a wake is currently pending.
func (b *Batch) Pending() bool {
	return b.pending.Load()
}
