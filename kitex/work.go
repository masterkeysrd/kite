package kitex

import (
	"slices"
	"sync"
)

// renderMutex serializes tree changes and the current hook target across roots.
// Workers only acquire flushMu, so they can enqueue during a render.
var renderMutex sync.Mutex

const flushPassBudget = 10

// dirtyWork targets stable state, never a pooled instance.
type dirtyWork interface {
	// flush renders pending work on the host loop if the target remains mounted.
	flush()
}

var _ dirtyWork = (*componentState)(nil)
var _ dirtyWork = (*boundaryFailure)(nil)

func (r *Root) enqueue(work dirtyWork) {
	r.flushMu.Lock()
	if r.unmounted.Load() {
		r.flushMu.Unlock()
		return
	}

	if !slices.Contains(r.dirty, work) {
		r.dirty = append(r.dirty, work)
	}
	r.scheduleAndUnlock()
}

// scheduleAndUnlock releases flushMu before calling a possibly inline host.
func (r *Root) scheduleAndUnlock() {
	schedule := !r.flushing && !r.scheduled
	if schedule {
		r.scheduled = true
	}
	r.flushMu.Unlock()

	if schedule {
		r.host.Schedule(r.flushTask)
	}
}

// flush gives an explicit render its own pass in addition to the update budget.
func (r *Root) flush() {
	r.flushMu.Lock()
	r.scheduled = false
	if r.flushing {
		r.flushMu.Unlock()
		return
	}

	budget := flushPassBudget
	if r.pending {
		budget++
	}
	r.flushing = true
	r.flushMu.Unlock()

	r.finishFlush(budget)
}

// finishFlush drains follow-up work without recursively entering the host loop.
func (r *Root) finishFlush(budget int) {
	defer func() {
		if failure := recover(); failure != nil {
			r.flushMu.Lock()
			r.flushing = false
			r.flushMu.Unlock()
			panic(failure)
		}
	}()

	for range budget {
		if r.finishIfIdle() {
			return
		}

		// A layout effect can request another pass before the host runs its
		// macrotasks. Finish passive work before overwriting those hook slots.
		r.flushEffects()
		r.runDirtyBatch()
		r.afterCommit()
	}
	r.yieldFlush()
}

// finishIfIdle clears the guard under the lock proving the queue is empty.
// Otherwise a worker could enqueue without scheduling a replacement flush.
func (r *Root) finishIfIdle() bool {
	r.flushMu.Lock()
	defer r.flushMu.Unlock()

	if r.pending || len(r.dirty) > 0 {
		return false
	}
	r.flushing = false
	return true
}

func (r *Root) yieldFlush() {
	r.flushMu.Lock()
	r.flushing = false
	idle := !r.pending && len(r.dirty) == 0
	if idle || r.host.Scheduler() == nil {
		r.flushMu.Unlock()
		return
	}
	r.scheduleAndUnlock()
}

// renderBatch captures a single pass. A pending nil node means clear the root.
type renderBatch struct {
	next    Node
	pending bool
	dirty   []dirtyWork
}

func (r *Root) takeBatch() renderBatch {
	r.flushMu.Lock()
	defer r.flushMu.Unlock()

	batch := renderBatch{next: r.next, pending: r.pending, dirty: r.dirty}
	r.next, r.pending = nil, false
	r.dirty, r.buffer = r.buffer[:0], r.dirty
	return batch
}

// runDirtyBatch keeps render and commit atomic to inspectors and unmounts.
func (r *Root) runDirtyBatch() {
	renderMutex.Lock()
	defer r.unlockAndClean()

	batch := r.takeBatch()
	r.renderBatch(batch)
	if batch.pending || r.tree != nil {
		r.commit()
	}
}

// renderBatch catches only render failures. Commit failures cannot be rolled back.
func (r *Root) renderBatch(batch renderBatch) {
	defer func() {
		clear(batch.dirty)
		if failure := recover(); failure != nil {
			r.abortRender()
			panic(failure)
		}
	}()

	if batch.pending && !r.unmounted.Load() {
		r.reconcileTree(batch.next)
	}
	for _, work := range batch.dirty {
		work.flush()
	}
}
