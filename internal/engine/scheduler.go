package engine

import (
	"context"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/scheduler"

	kitelog "github.com/masterkeysrd/kite/core/log"
	"github.com/masterkeysrd/kite/internal/engine/frameloop"
)

var _ frameloop.Scheduler = (*Scheduler)(nil)

// Scheduler runs background jobs and drains foreground queues during a frame.
type Scheduler struct {
	taskMu     sync.Mutex
	macroQueue []func()
	microQueue []func()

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

func (s *Scheduler) DrainMicrotasks() {
	for {
		s.taskMu.Lock()
		if len(s.microQueue) == 0 {
			s.taskMu.Unlock()
			break
		}
		task := s.microQueue[0]
		s.microQueue[0] = nil // Avoid memory leak by clearing reference
		s.microQueue = s.microQueue[1:]
		s.taskMu.Unlock()

		task()
	}
}

func (s *Scheduler) DrainMacrotasks(budget int) {
	var deadline time.Time
	if s.macroTaskDuration > 0 {
		deadline = s.clock.Now().Add(s.macroTaskDuration)
	}
	drained := 0
	for {
		s.taskMu.Lock()
		if len(s.macroQueue) == 0 || drained >= budget || (drained > 0 && !deadline.IsZero() && s.clock.Now().After(deadline)) {
			s.taskMu.Unlock()
			break
		}
		task := s.macroQueue[0]
		s.macroQueue[0] = nil // Avoid memory leak by clearing reference
		s.macroQueue = s.macroQueue[1:]
		s.taskMu.Unlock()

		task()
		drained++
		s.DrainMicrotasks()
	}
}

func (s *Scheduler) HasPendingTasks() bool {
	s.taskMu.Lock()
	defer s.taskMu.Unlock()
	return len(s.microQueue) > 0 || len(s.macroQueue) > 0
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
