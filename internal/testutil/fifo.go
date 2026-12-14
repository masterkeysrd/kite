package testutil

import "sync"

// FIFO holds the calls a headless GFX backend accepted from any goroutine
// until its PollEvents runs them, in the order they were pushed.
type FIFO struct {
	mu   sync.Mutex
	jobs []func()
}

// Push records job from any goroutine, then calls wake without holding a
// lock, so the polling thread runs it on its next drain.
func (q *FIFO) Push(job, wake func()) {
	q.mu.Lock()
	q.jobs = append(q.jobs, job)
	q.mu.Unlock()
	wake()
}

// Empty reports whether every pushed call has been taken by a drain.
func (q *FIFO) Empty() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.jobs) == 0
}

// Drain runs the calls pushed so far on the polling thread. Calls pushed
// while it runs wait for the next drain.
func (q *FIFO) Drain() {
	q.mu.Lock()
	jobs := q.jobs
	q.jobs = nil
	q.mu.Unlock()
	for _, job := range jobs {
		job()
	}
}
