package promise

import (
	"context"
	"errors"
	"sync"

	"github.com/masterkeysrd/kite/core/scheduler"
)

// ErrAwaitOnLoop reports an attempt to block a loop task.
var ErrAwaitOnLoop = errors.New("promise: cannot await on a loop task")

// None represents successful completion without a value.
type None struct{}

// Void is a promise that settles with success or an error and no value, like
// Promise<void> in JavaScript. It is the same type as Promise[None].
type Void = Promise[None]

// State identifies a promise's settlement state.
type State int

const (
	// Pending means the operation is in flight.
	Pending State = iota
	// Fulfilled means the operation succeeded.
	Fulfilled
	// Rejected means the operation failed.
	Rejected
)

// Promise represents an asynchronous result owned by its creator's loop.
type Promise[T any] struct {
	mu        sync.Mutex
	loop      scheduler.Scheduler
	done      chan struct{}
	value     T
	err       error
	callbacks []func()
}

// Go runs fn in its own goroutine until it finishes or observes cancellation.
// Its context follows both ctx and the creator loop's lifetime. A stopped loop
// rejects the promise with context.Canceled without starting fn.
func Go(ctx context.Context, fn func(context.Context) error) *Void {
	p := pending[None](ctx)
	if fn == nil || ctx.Err() != nil {
		p.complete(None{}, context.Canceled)
		return p
	}
	job := func(ctx context.Context) (None, error) { return None{}, fn(ctx) }
	p.start(ctx, job, scheduler.Scheduler.Spawn)
	return p
}

func link(ctx, worker context.Context) (context.Context, func()) {
	linked, cancel := context.WithCancelCause(ctx)
	finished := make(chan struct{})
	stop := context.AfterFunc(worker, func() {
		cancel(context.Cause(worker))
		close(finished)
	})
	if worker.Err() != nil {
		cancel(context.Cause(worker))
	}
	return linked, func() {
		if !stop() {
			<-finished
		}
		cancel(nil)
	}
}

// New runs executor in the background with the caller's cancellation and
// values. Completion callbacks run on the creator's loop.
func New[T any](ctx context.Context, executor func(context.Context) (T, error)) *Promise[T] {
	p := pending[T](ctx)
	p.start(ctx, executor, scheduler.Scheduler.RunBackground)
	return p
}

func (p *Promise[T]) start(
	ctx context.Context,
	executor func(context.Context) (T, error),
	submit func(scheduler.Scheduler, func(context.Context)) bool,
) {
	if scheduler.IsTask(ctx) {
		ctx = scheduler.WithScheduler(ctx, p.loop)
	}
	if p.loop == nil {
		go p.run(ctx, executor)
		return
	}
	accepted := submit(p.loop, func(worker context.Context) {
		linked, cancel := link(ctx, worker)
		defer cancel()
		p.run(linked, executor)
	})
	if !accepted {
		p.complete(p.value, context.Canceled)
	}
}

func (p *Promise[T]) run(ctx context.Context, executor func(context.Context) (T, error)) {
	if err := ctx.Err(); err != nil {
		p.complete(p.value, err)
		return
	}
	p.complete(executor(ctx))
}

func pending[T any](ctx context.Context) *Promise[T] {
	return &Promise[T]{loop: scheduler.FromContext(ctx), done: make(chan struct{})}
}

// Deferred connects an event-driven operation to its creator's loop. The
// first call to the returned completion function supplies the result.
func Deferred[T any](ctx context.Context) (*Promise[T], func(T, error)) {
	p := pending[T](ctx)
	return p, p.complete
}

func (p *Promise[T]) complete(value T, err error) {
	p.mu.Lock()
	select {
	case <-p.done:
		p.mu.Unlock()
		return
	default:
	}
	if err == nil {
		p.value = value
	}
	p.err = err
	close(p.done)
	callbacks := p.callbacks
	p.callbacks = nil
	p.mu.Unlock()
	for _, fn := range callbacks {
		p.dispatch(fn)
	}
}

func (p *Promise[T]) dispatch(fn func()) {
	if p.loop == nil || p.loop.IsStopped() {
		fn()
		return
	}
	p.loop.QueueMicrotask(fn)
}

// Then registers success and failure callbacks on the creator's loop.
func (p *Promise[T]) Then(success func(T), failure func(error)) *Promise[T] {
	return p.Finally(func() {
		if p.err == nil && success != nil {
			success(p.value)
		} else if p.err != nil && failure != nil {
			failure(p.err)
		}
	})
}

// Catch registers a failure callback.
func (p *Promise[T]) Catch(fn func(error)) *Promise[T] { return p.Then(nil, fn) }

// Finally registers a callback for either outcome.
func (p *Promise[T]) Finally(fn func()) *Promise[T] {
	p.mu.Lock()
	select {
	case <-p.done:
		p.mu.Unlock()
		p.dispatch(fn)
	default:
		p.callbacks = append(p.callbacks, fn)
		p.mu.Unlock()
	}
	return p
}

// Await blocks the calling goroutine until completion or cancellation. A loop
// task context always returns ErrAwaitOnLoop, even for a completed promise.
func (p *Promise[T]) Await(ctx context.Context) (T, error) {
	if scheduler.IsTask(ctx) {
		var zero T
		return zero, ErrAwaitOnLoop
	}
	select {
	case <-p.done:
		return p.value, p.err
	default:
	}
	select {
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	case <-p.done:
		return p.value, p.err
	}
}

// Wait blocks until the promise settles or ctx is canceled and returns any
// rejection or cancellation error. It is intended for [Void] promises.
func (p *Promise[T]) Wait(ctx context.Context) error {
	_, err := p.Await(ctx)

	return err
}

var settled = func() chan struct{} {
	done := make(chan struct{})
	close(done)
	return done
}()

// Resolved returns an immediately fulfilled result without a loop.
func Resolved[T any](value T) *Promise[T] {
	return &Promise[T]{done: settled, value: value}
}

// RejectedPromise returns an immediately rejected result without a loop.
func RejectedPromise[T any](err error) *Promise[T] {
	return &Promise[T]{done: settled, err: err}
}
