package engine

import (
	"context"
	"log/slog"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	kitelog "github.com/masterkeysrd/kite/core/log"
	"github.com/masterkeysrd/kite/core/scheduler"
)

var _ TaskQueue = (*Scheduler)(nil)

// Scheduler runs background jobs and queues foreground work for the document loop.
type Scheduler struct {
	taskMu     sync.Mutex
	macroQueue []func()
	macroHead  int
	microQueue []func()
	microBatch []func()
	microHead  atomic.Int64

	workerCtx    context.Context
	workerCancel context.CancelFunc
	workerWG     sync.WaitGroup
	workers      int
	dormant      bool
	deferred     []func()
	jobQueue     []func(context.Context)
	ready        *sync.Cond

	spawnMu  sync.Mutex
	stopping bool
	spawnWG  sync.WaitGroup

	clock             Clock
	macroTaskDuration time.Duration
	onRequestFrame    func()

	// Profiler integration
	OnJobSubmit func(name string) func()
	OnJobRun    func(name string, workerID int) func()
}

var _ scheduler.Scheduler = (*Scheduler)(nil)

// NewScheduler binds queues to the host loop and starts workers on first use.
func NewScheduler(
	numWorkers int,
	clk Clock,
	macroTaskDuration time.Duration,
	onRequestFrame func(),
) *Scheduler {
	workerCtx, workerCancel := context.WithCancel(context.Background())
	s := &Scheduler{
		workerCtx:         workerCtx,
		workerCancel:      workerCancel,
		clock:             clk,
		macroTaskDuration: macroTaskDuration,
		onRequestFrame:    onRequestFrame,
	}

	s.workers = max(1, numWorkers)
	s.ready = sync.NewCond(&s.spawnMu)
	return s
}

// Suspend holds new background jobs until the document loop starts.
func (s *Scheduler) Suspend() {
	s.spawnMu.Lock()
	s.dormant = true
	s.spawnMu.Unlock()
}

// Activate delivers deferred work on the document loop.
func (s *Scheduler) Activate() {
	s.spawnMu.Lock()
	s.dormant = false
	jobs := s.deferred
	s.deferred = nil
	s.spawnMu.Unlock()
	for _, job := range jobs {
		job()
	}
}

// Context ends when the scheduler stops accepting work.
func (s *Scheduler) Context() context.Context { return s.workerCtx }

// IsStopped reports whether shutdown has begun.
func (s *Scheduler) IsStopped() bool {
	return s.workerCtx.Err() != nil
}

// RunBackground submits a job without blocking the loop.
func (s *Scheduler) RunBackground(task func(ctx context.Context)) bool {
	s.spawnMu.Lock()
	if s.stopping || task == nil {
		s.spawnMu.Unlock()
		return false
	}
	if s.dormant {
		s.deferred = append(s.deferred, func() { s.RunBackground(task) })
		s.spawnMu.Unlock()
		return true
	}
	s.spawnMu.Unlock()
	var endSubmit func()
	if s.OnJobSubmit != nil {
		endSubmit = s.OnJobSubmit("anonymous")
	}

	job := func(ctx context.Context) {
		if endSubmit != nil {
			endSubmit()
		}
		task(ctx)
	}
	s.spawnMu.Lock()
	if s.stopping {
		s.spawnMu.Unlock()
		if endSubmit != nil {
			endSubmit()
		}
		return false
	}
	for i := range s.workers {
		s.workerWG.Add(1)
		go s.runWorker(s.workerCtx, i+1)
	}
	s.workers = 0
	s.jobQueue = append(s.jobQueue, job)
	s.ready.Signal()
	s.spawnMu.Unlock()
	return true
}

// Spawn starts a worker outside the pool.
func (s *Scheduler) Spawn(task func(ctx context.Context)) bool {
	if task == nil {
		return false
	}

	s.spawnMu.Lock()
	if s.stopping || s.workerCtx.Err() != nil {
		s.spawnMu.Unlock()
		return false
	}
	if s.dormant {
		s.deferred = append(s.deferred, func() { s.Spawn(task) })
		s.spawnMu.Unlock()
		return true
	}
	s.spawnWG.Add(1)
	s.spawnMu.Unlock()

	var endSubmit func()
	if s.OnJobSubmit != nil {
		endSubmit = s.OnJobSubmit("spawn")
	}

	go func() {
		defer s.spawnWG.Done()
		if endSubmit != nil {
			endSubmit()
		}
		s.executeTask(s.workerCtx, task, 0, "spawn")
	}()

	return true
}

// QueueMicrotask queues a callback for the next checkpoint.
func (s *Scheduler) QueueMicrotask(task func()) {
	s.taskMu.Lock()
	s.microQueue = append(s.microQueue, task)
	s.taskMu.Unlock()
	if s.onRequestFrame != nil {
		s.onRequestFrame()
	}
}

// QueueMacrotask appends a task to the document queue.
func (s *Scheduler) QueueMacrotask(task func()) {
	s.taskMu.Lock()
	s.macroQueue = append(s.macroQueue, task)
	s.taskMu.Unlock()
	if s.onRequestFrame != nil {
		s.onRequestFrame()
	}
}

func (s *Scheduler) drainMicrotasks(loop taskInvoker) {
	depth := loop.callbackDepth()
	defer func() { *depth = 0 }()
	for {
		s.taskMu.Lock()
		start := int(s.microHead.Load())
		if start == len(s.microBatch) {
			if len(s.microQueue) == 0 {
				s.taskMu.Unlock()
				return
			}
			s.microBatch, s.microQueue = s.microQueue, s.microBatch[:0]
			start = 0
			s.microHead.Store(0)
		}
		batch := s.microBatch
		s.taskMu.Unlock()

		for i := start; i < len(batch); i++ {
			task := batch[i]
			batch[i] = nil
			s.microHead.Store(int64(i + 1))
			*depth++
			task()
			*depth--
		}
	}
}

func (s *Scheduler) drainMacrotasks(budget int, loop taskInvoker) {
	depth := loop.callbackDepth()
	base := *depth
	defer func() {
		if *depth != base {
			*depth = base
			loop.Checkpoint()
		}
	}()
	var deadline time.Time
	if s.macroTaskDuration > 0 {
		deadline = s.clock.Now().Add(s.macroTaskDuration)
	}
	for drained := 0; ; drained++ {
		s.taskMu.Lock()
		if drained != 0 && base == 0 && s.microPending() {
			s.taskMu.Unlock()
			loop.Checkpoint()
			s.taskMu.Lock()
		}
		if len(s.macroQueue) == 0 || drained >= budget ||
			(drained > 0 && !deadline.IsZero() && s.clock.Now().After(deadline)) {
			s.taskMu.Unlock()
			return
		}
		task := s.macroQueue[s.macroHead]
		s.macroQueue[s.macroHead] = nil
		s.macroHead++
		if s.macroHead == len(s.macroQueue) {
			s.macroQueue = s.macroQueue[:0]
			s.macroHead = 0
		}
		s.taskMu.Unlock()

		*depth++
		task()
		*depth--
	}
}

// PendingMacrotasks returns the size of the current queue from any goroutine.
func (s *Scheduler) PendingMacrotasks() int {
	s.taskMu.Lock()
	defer s.taskMu.Unlock()
	return len(s.macroQueue) - s.macroHead
}

// HasPendingTasks reports whether the loop has queued work.
func (s *Scheduler) HasPendingTasks() bool {
	s.taskMu.Lock()
	defer s.taskMu.Unlock()
	return s.microPending() || s.macroHead < len(s.macroQueue)
}

func (s *Scheduler) microPending() bool {
	return len(s.microQueue) != 0 || int(s.microHead.Load()) < len(s.microBatch)
}

// Cancel rejects new work and signals workers without waiting for them.
func (s *Scheduler) Cancel() {
	s.spawnMu.Lock()
	s.stopping = true
	s.deferred = nil
	s.workerCancel()
	s.ready.Broadcast()
	s.spawnMu.Unlock()
}

// Wait joins accepted workers.
func (s *Scheduler) Wait() {
	s.workerWG.Wait()
	s.spawnWG.Wait()
}

// Stop cancels workers and waits up to the given timeout.
func (s *Scheduler) Stop(timeout time.Duration) {
	s.Cancel()

	done := make(chan struct{})
	go func() {
		s.Wait()
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(timeout):
	}
}

func (s *Scheduler) runWorker(ctx context.Context, workerID int) {
	defer s.workerWG.Done()
	for {
		task := s.nextJob()
		if task == nil {
			return
		}
		s.executeTask(ctx, task, workerID, "anonymous")
	}
}

func (s *Scheduler) nextJob() func(context.Context) {
	s.spawnMu.Lock()
	defer s.spawnMu.Unlock()
	for len(s.jobQueue) == 0 {
		if s.stopping {
			return nil
		}
		s.ready.Wait()
	}
	job := s.jobQueue[0]
	s.jobQueue[0] = nil
	s.jobQueue = s.jobQueue[1:]
	return job
}

func (s *Scheduler) executeTask(ctx context.Context, task func(ctx context.Context), workerID int, name string) {
	var endRun func()
	if s.OnJobRun != nil {
		endRun = s.OnJobRun(name, workerID)
	}

	defer func() {
		if v := recover(); v != nil {
			stack := string(debug.Stack())
			kitelog.Error("scheduler: panic in background task",
				slog.Any("panic", v),
				slog.String("stack", stack),
			)
		}
		if endRun != nil {
			endRun()
		}
	}()

	task(ctx)
}
