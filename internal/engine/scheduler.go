package engine

import (
	"context"
	"log/slog"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/scheduler"

	kitelog "github.com/masterkeysrd/kite/core/log"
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
	jobQueue     chan func(ctx context.Context)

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

// NewScheduler starts a fixed worker pool and binds its queues to the host frame loop.
func NewScheduler(numWorkers int, clk Clock, macroTaskDuration time.Duration, onRequestFrame func()) *Scheduler {
	const queuedJobsPerWorker = 4
	workerCtx, workerCancel := context.WithCancel(context.Background())
	s := &Scheduler{
		workerCtx:         workerCtx,
		workerCancel:      workerCancel,
		jobQueue:          make(chan func(ctx context.Context), numWorkers*queuedJobsPerWorker),
		clock:             clk,
		macroTaskDuration: macroTaskDuration,
		onRequestFrame:    onRequestFrame,
	}

	for i := range numWorkers {
		s.workerWG.Add(1)
		go func(id int) {
			s.runWorker(workerCtx, id)
		}(i + 1)
	}

	return s
}

func (s *Scheduler) IsStopped() bool {
	return s.workerCtx.Err() != nil
}

func (s *Scheduler) TryRunBackground(task func(ctx context.Context)) bool {
	select {
	case <-s.workerCtx.Done():
		return false
	default:
	}

	var endSubmit func()
	if s.OnJobSubmit != nil {
		endSubmit = s.OnJobSubmit("anonymous")
	}

	select {
	case <-s.workerCtx.Done():
		if endSubmit != nil {
			endSubmit()
		}
		return false
	case s.jobQueue <- func(ctx context.Context) {
		if endSubmit != nil {
			endSubmit()
		}
		task(ctx)
	}:
		return true
	}
}

func (s *Scheduler) RunBackground(task func(ctx context.Context)) {
	_ = s.TryRunBackground(task)
}

func (s *Scheduler) TrySpawn(task func(ctx context.Context)) bool {
	if task == nil {
		return false
	}

	s.spawnMu.Lock()
	if s.stopping || s.workerCtx.Err() != nil {
		s.spawnMu.Unlock()
		return false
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

func (s *Scheduler) Spawn(task func(ctx context.Context)) {
	_ = s.TrySpawn(task)
}

func (s *Scheduler) QueueMicrotask(task func()) {
	s.taskMu.Lock()
	s.microQueue = append(s.microQueue, task)
	s.taskMu.Unlock()
	if s.onRequestFrame != nil {
		s.onRequestFrame()
	}
}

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

func (s *Scheduler) HasPendingTasks() bool {
	s.taskMu.Lock()
	defer s.taskMu.Unlock()
	return s.microPending() || s.macroHead < len(s.macroQueue)
}

func (s *Scheduler) microPending() bool {
	return len(s.microQueue) != 0 || int(s.microHead.Load()) < len(s.microBatch)
}

func (s *Scheduler) Stop(timeout time.Duration) {
	s.spawnMu.Lock()
	s.stopping = true
	s.workerCancel()
	s.spawnMu.Unlock()

	done := make(chan struct{})
	go func() {
		s.workerWG.Wait()
		s.spawnWG.Wait()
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
		select {
		case <-ctx.Done():
			return
		case task := <-s.jobQueue:
			s.executeTask(ctx, task, workerID, "anonymous")
		}
	}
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
