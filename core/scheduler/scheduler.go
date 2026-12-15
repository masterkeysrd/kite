package scheduler

import "context"

// Scheduler runs background work and queues tasks for the owning loop.
type Scheduler interface {
	// RunBackground submits work to the pool, reporting whether it was accepted.
	RunBackground(func(context.Context)) bool
	// Spawn starts a loop-owned goroutine, reporting whether it was accepted.
	Spawn(func(context.Context)) bool
	// IsStopped reports shutdown from any goroutine.
	IsStopped() bool
	// QueueMicrotask queues work for the loop's next checkpoint.
	QueueMicrotask(func())
	// QueueMacrotask queues work in order with other loop tasks.
	QueueMacrotask(func())
}

type key struct{}

type binding struct {
	loop Scheduler
	task bool
}

// WithScheduler binds an async context to a loop for callback delivery.
func WithScheduler(ctx context.Context, loop Scheduler) context.Context {
	return context.WithValue(ctx, key{}, binding{loop: loop})
}

// WithTask marks a context handed to a nonblocking task by its loop.
func WithTask(ctx context.Context, loop Scheduler) context.Context {
	return context.WithValue(ctx, key{}, binding{loop: loop, task: true})
}

// FromContext returns the scheduler attached by the host, or nil off a loop.
func FromContext(ctx context.Context) Scheduler {
	b, _ := ctx.Value(key{}).(binding)
	return b.loop
}

// IsTask reports whether the context belongs to a nonblocking loop task.
func IsTask(ctx context.Context) bool {
	b, _ := ctx.Value(key{}).(binding)
	return b.task
}
