package dom

import (
	"slices"
	"time"
)

// Timeouts holds realm tasks ordered by deadline, then registration order.
// Only the owning host accesses the queue, including on shutdown.
type Timeouts struct {
	pending []timeout
}

type timeout struct {
	at time.Time
	fn func()
}

// Add schedules fn for the first task turn at or after at.
func (q *Timeouts) Add(at time.Time, fn func()) {
	i := len(q.pending)
	for i > 0 && q.pending[i-1].at.After(at) {
		i--
	}
	q.pending = slices.Insert(q.pending, i, timeout{at: at, fn: fn})
}

// Next reports the earliest pending deadline and whether one exists.
func (q *Timeouts) Next() (time.Time, bool) {
	if len(q.pending) == 0 {
		return time.Time{}, false
	}

	return q.pending[0].at, true
}

// Drain hands the due snapshot to the host for macrotask delivery.
func (q *Timeouts) Drain(now time.Time, enqueue func(func())) {
	for range len(q.pending) {
		if len(q.pending) == 0 || q.pending[0].at.After(now) {
			return
		}
		fn := q.pending[0].fn
		q.pending[0] = timeout{}
		q.pending = q.pending[1:]
		enqueue(fn)
	}
}
