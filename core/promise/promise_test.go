package promise

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"

	"github.com/masterkeysrd/kite/core/scheduler"
)

type mockScheduler struct {
	backgroundTasks []func(ctx context.Context)
	spawnedTasks    []func(ctx context.Context)
	microtasks      []func()
}

func (*mockScheduler) IsStopped() bool { return false }

func (m *mockScheduler) RunBackground(task func(ctx context.Context)) bool {
	m.backgroundTasks = append(m.backgroundTasks, task)
	return true
}

func (m *mockScheduler) Spawn(task func(ctx context.Context)) bool {
	m.spawnedTasks = append(m.spawnedTasks, task)
	return true
}

func (m *mockScheduler) QueueMicrotask(task func()) {
	m.microtasks = append(m.microtasks, task)
}

func (m *mockScheduler) QueueMacrotask(task func()) {
	// Not used by promise
}

func (m *mockScheduler) flushBackground() {
	for len(m.backgroundTasks) > 0 {
		tasks := m.backgroundTasks
		m.backgroundTasks = nil
		for _, t := range tasks {
			t(context.Background())
		}
	}
}

func (m *mockScheduler) flushMicrotasks() {
	for len(m.microtasks) > 0 {
		tasks := m.microtasks
		m.microtasks = nil
		for _, t := range tasks {
			t()
		}
	}
}

var _ scheduler.Scheduler = (*mockScheduler)(nil)

func TestPromise_Fulfill(t *testing.T) {
	sched := &mockScheduler{}
	ctx := scheduler.WithScheduler(t.Context(), sched)

	p := New(ctx, func(ctx context.Context) (string, error) {
		return "hello", nil
	})

	fulfilledCalled := false
	var result string
	p.Then(func(v string) {
		fulfilledCalled = true
		result = v
	}, nil)

	if fulfilledCalled {
		t.Fatal("fulfilled called prematurely")
	}

	sched.flushBackground()
	if fulfilledCalled {
		t.Fatal("fulfilled called before microtask flush")
	}

	sched.flushMicrotasks()

	if !fulfilledCalled {
		t.Fatal("fulfilled not called")
	}
	if result != "hello" {
		t.Errorf("expected hello, got %s", result)
	}
}

func TestPromise_Reject(t *testing.T) {
	sched := &mockScheduler{}
	ctx := scheduler.WithScheduler(t.Context(), sched)

	errTest := errors.New("test error")
	p := New(ctx, func(ctx context.Context) (string, error) {
		return "", errTest
	})

	rejectedCalled := false
	var capturedErr error
	p.Catch(func(err error) {
		rejectedCalled = true
		capturedErr = err
	})

	sched.flushBackground()
	sched.flushMicrotasks()

	if !rejectedCalled {
		t.Fatal("rejected not called")
	}
	if capturedErr != errTest {
		t.Errorf("expected %v, got %v", errTest, capturedErr)
	}
}

func TestPromise_Chaining_Settled(t *testing.T) {
	sched := &mockScheduler{}
	ctx := scheduler.WithScheduler(t.Context(), sched)

	p := New(ctx, func(ctx context.Context) (string, error) {
		return "instant", nil
	})

	sched.flushBackground()
	sched.flushMicrotasks()

	// Promise is already fulfilled here.
	called := false
	p.Then(func(v string) {
		called = true
	}, nil)

	if called {
		t.Fatal("callback called synchronously on settled promise")
	}

	sched.flushMicrotasks()
	if !called {
		t.Fatal("callback not called for settled promise")
	}
}

func TestPromise_Finally(t *testing.T) {
	sched := &mockScheduler{}
	ctx := scheduler.WithScheduler(t.Context(), sched)

	p := New(ctx, func(ctx context.Context) (int, error) {
		return 42, nil
	})

	finallyCalled := false
	p.Finally(func() {
		finallyCalled = true
	})

	sched.flushBackground()
	sched.flushMicrotasks()

	if !finallyCalled {
		t.Fatal("finally not called")
	}
}

func TestPromise_Await(t *testing.T) {
	// For Await, we need real concurrency or at least a way to trigger resolution.
	// But in this unit test, we'll just check if it works with the mock.
	sched := &mockScheduler{}
	ctx := scheduler.WithScheduler(t.Context(), sched)

	p := New(ctx, func(ctx context.Context) (string, error) {
		return "awaited", nil
	})

	// Run background in another goroutine so we can Await here
	go func() {
		sched.flushBackground()
	}()

	res, err := p.Await(context.Background())
	if err != nil {
		t.Fatalf("Await failed: %v", err)
	}
	if res != "awaited" {
		t.Errorf("expected awaited, got %s", res)
	}
}

func TestPromiseOwner(t *testing.T) {
	for _, source := range []string{"other loop", "worker"} {
		t.Run(source, func(t *testing.T) {
			a, b := new(mockScheduler), new(mockScheduler)
			p, complete := Deferred[int](scheduler.WithScheduler(t.Context(), a))
			calls := 0
			count := func() { calls++ }
			p.Finally(count)
			resolve := func() { complete(42, nil) }
			if source == "other loop" {
				b.QueueMicrotask(resolve)
				b.flushMicrotasks()
			} else {
				var wg sync.WaitGroup
				wg.Go(resolve)
				wg.Wait()
			}
			p.Finally(count)
			if calls != 0 || len(b.microtasks) != 0 {
				t.Fatal("callback escaped its loop")
			}
			a.flushMicrotasks()
			if calls != 2 {
				t.Errorf("got %d callbacks", calls)
			}
		})
	}
}

func TestNoGlobalScheduler(t *testing.T) {
	names := []string{"SetScheduler(", "ClearSchedulerIf(", "globalScheduler", "CurrentScheduler("}
	for _, path := range []string{".", "../scheduler", "../../kitex"} {
		files, err := filepath.Glob(filepath.Join(path, "*.go"))
		if err != nil || len(files) == 0 {
			t.Fatalf("scan %s: %v", path, err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			data, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range names {
				if strings.Contains(string(data), name) {
					t.Errorf("%s contains %s", file, name)
				}
			}
		}
	}
}

func BenchmarkPromiseCreateSettle(b *testing.B) {
	for b.Loop() {
		Resolved(42)
	}
}

func BenchmarkPromiseAwait(b *testing.B) {
	p := Resolved(42)
	for b.Loop() {
		if _, err := p.Await(b.Context()); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkPromise(b *testing.B) {
	for b.Loop() {
		p := Resolved(42)
		if _, err := p.Await(b.Context()); err != nil {
			b.Fatal(err)
		}
	}
}

func TestPromise_LoopIsolation(t *testing.T) {
	a, b := new(mockScheduler), new(mockScheduler)
	ctx := scheduler.WithScheduler(t.Context(), a)
	other := scheduler.WithScheduler(ctx, b)
	owner := scheduler.FromContext
	if owner(ctx) != a || owner(other) != b || owner(t.Context()) != nil {
		t.Fatal("loop binding escaped its context")
	}
}

func TestGo(t *testing.T) {
	failure := errors.New("worker error")
	for _, tc := range []struct {
		name string
		loop scheduler.Scheduler
		want error
	}{
		{"plain", nil, failure},
		{"active", new(mockScheduler), failure},
		{"stopped", stoppedLoop{}, context.Canceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := scheduler.WithScheduler(t.Context(), tc.loop)
			job := func(context.Context) error { return failure }
			p := Go(ctx, job)
			if loop, ok := tc.loop.(*mockScheduler); ok {
				if len(loop.spawnedTasks) != 1 {
					t.Fatal("expected one independent worker")
				}
				go loop.spawnedTasks[0](ctx)
			}
			if _, err := p.Await(ctx); !errors.Is(err, tc.want) {
				t.Errorf("Go: %v, want %v", err, tc.want)
			}
			if _, err := Go(ctx, nil).Await(ctx); !errors.Is(err, context.Canceled) {
				t.Errorf("nil Go: %v", err)
			}
		})
	}
}

type stoppedLoop struct{ *mockScheduler }

func (stoppedLoop) IsStopped() bool                  { return true }
func (stoppedLoop) Spawn(func(context.Context)) bool { return false }

func TestAwaitOnLoop(t *testing.T) {
	synctest.Test(t, exerciseTaskContext)
}

func exerciseTaskContext(t *testing.T) {
	type key struct{}
	loop := new(mockScheduler)
	base, cancel := context.WithCancel(context.WithValue(t.Context(), key{}, 42))
	defer cancel()
	task := scheduler.WithTask(base, loop)
	pending, finish := Deferred[int](task)
	for _, p := range []*Promise[int]{pending, Resolved(1), RejectedPromise[int](context.Canceled)} {
		if _, err := p.Await(task); !errors.Is(err, ErrAwaitOnLoop) {
			t.Errorf("task Await: %v", err)
		}
	}
	worker := func(ctx context.Context) error {
		if ctx.Value(key{}) != 42 || scheduler.FromContext(ctx) != loop {
			t.Error("worker lost values or owner")
		}
		_, err := pending.Await(ctx)
		return err
	}
	a := Go(task, worker)
	b := New(task, func(ctx context.Context) (None, error) { return None{}, worker(ctx) })
	go loop.spawnedTasks[0](t.Context())
	go loop.flushBackground()
	synctest.Wait()
	for _, p := range []*Void{a, b} {
		select {
		case <-p.done:
			t.Fatal("worker did not block")
		default:
		}
	}
	cancel()
	synctest.Wait()
	for _, p := range []*Void{a, b} {
		if _, err := p.Await(t.Context()); !errors.Is(err, context.Canceled) {
			t.Errorf("worker: %v", err)
		}
	}
	finish(1, nil)
	if len(loop.microtasks) != 0 {
		t.Error("blocking Await queued loop work")
	}
}

func TestPromise_Wait(t *testing.T) {
	failure := errors.New("failure")

	canceled, cancel := context.WithCancel(context.Background())
	cancel()

	tests := []struct {
		name    string
		promise *Void
		ctx     context.Context
		want    error
	}{
		{
			name:    "resolved",
			promise: Resolved(None{}),
			ctx:     context.Background(),
		},
		{
			name:    "rejected",
			promise: RejectedPromise[None](failure),
			ctx:     context.Background(),
			want:    failure,
		},
		{
			name:    "canceled",
			promise: neverSettled(),
			ctx:     canceled,
			want:    context.Canceled,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.promise.Wait(tc.ctx); !errors.Is(err, tc.want) {
				t.Fatalf("Wait() = %v, want %v", err, tc.want)
			}
		})
	}
}

// neverSettled returns a Void promise that stays pending.
func neverSettled() *Void {
	p, _ := Deferred[None](context.Background())

	return p
}
