package wind

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/core/promise"
)

type queuedScheduler struct {
	testScheduler
	background []func(context.Context)
}

func (s *queuedScheduler) RunBackground(task func(context.Context)) {
	s.background = append(s.background, task)
}

func (s *queuedScheduler) startBackground() <-chan struct{} {
	done := make(chan struct{})
	var wg sync.WaitGroup
	for _, task := range s.background {
		wg.Go(func() { task(context.Background()) })
	}
	s.background = nil
	go func() {
		wg.Wait()
		close(done)
	}()
	return done
}

func TestMutationCloseWaitsForWorker(t *testing.T) {
	sched := &queuedScheduler{}
	promise.SetScheduler(sched)
	defer promise.ClearSchedulerIf(sched)

	client := NewClient()
	started := make(chan struct{})
	canceled := make(chan struct{})
	release := make(chan struct{})
	var prepared int
	var mutation capture[MutationResult[int]]
	fn := func(ctx context.Context, _ int) (int, error) {
		close(started)
		<-ctx.Done()
		close(canceled)
		<-release
		return 0, ctx.Err()
	}
	app := kitex.FC("Mutation", func(kitex.NoProps) kitex.Node {
		mutation.set(UseMutation(fn, MutationOptions[int, int]{
			OnMutate: func(int, MutationContext) (any, error) {
				prepared++
				return nil, nil
			},
		}))
		return kitex.Box(kitex.BoxProps{})
	})
	mountWindTest(t, client, app())
	m := mutation.get()
	m.Mutate(1)
	done := sched.startBackground()
	<-started

	closed := make(chan struct{})
	go func() {
		client.Close()
		close(closed)
	}()
	<-canceled
	select {
	case <-closed:
		t.Error("Close returned while mutation was still running")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	<-closed
	<-done

	m.Mutate(2)
	if prepared != 1 || len(sched.background) != 0 {
		t.Fatalf("closed client prepared %d mutations and queued %d more", prepared, len(sched.background))
	}
}

func TestMutation_CancelsRequestsOnUnmount(t *testing.T) {
	sched := &queuedScheduler{}
	promise.SetScheduler(sched)
	defer promise.SetScheduler(nil)
	doc := dom.NewDocument()
	container := kitex.Box(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	defer kitex.Render(nil, container)
	started := make(chan context.Context, 2)
	canceled := make(chan error, 2)
	callbacks := 0
	mutate := func(ctx context.Context, variables int) (int, error) {
		started <- ctx
		select {
		case <-ctx.Done():
			canceled <- ctx.Err()
			return 0, ctx.Err()
		case <-time.After(time.Second):
			return 0, errors.New("mutation was not canceled")
		}
	}

	var mutation MutationResult[int]
	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		mutation = UseMutation(mutate, MutationOptions[int, int]{
			OnSuccess: func(int, int, MutationContext) { callbacks++ },
			OnError:   func(error, int, MutationContext) { callbacks++ },
		})
		return kitex.Box(kitex.BoxProps{})
	})
	client := NewClient()
	kitex.Render(Provider(ProviderProps{Client: client}, app()), container)
	mutation.Mutate(1)
	mutation.Mutate(2)
	done := sched.startBackground()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	var requestContexts []context.Context
	for range 2 {
		select {
		case requestCtx := <-started:
			requestContexts = append(requestContexts, requestCtx)
		case <-ctx.Done():
			t.Fatal("mutations did not start")
		}
	}
	// Rerendering must not replace or cancel the component lifetime.
	kitex.Render(Provider(ProviderProps{Client: client}, app()), container)
	for _, requestCtx := range requestContexts {
		if requestCtx.Err() != nil {
			t.Error("rerender canceled an active mutation")
		}
	}
	kitex.Render(nil, container)
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("mutations did not stop on unmount")
	}
	for range 2 {
		select {
		case err := <-canceled:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("unexpected cancellation: %v", err)
			}
		default:
			t.Fatal("mutation returned without observing cancellation")
		}
	}

	sched.Flush()
	if callbacks != 0 {
		t.Errorf("expected no callbacks after unmount, got %d", callbacks)
	}
	mutation.Mutate(3)
	if len(sched.background) != 0 {
		t.Error("retained Mutate started work after unmount")
	}
}

func TestMutation_SuppressesSettledCallbacksAfterUnmount(t *testing.T) {
	for _, rejected := range []bool{false, true} {
		name := "success"
		if rejected {
			name = "error"
		}
		t.Run(name, func(t *testing.T) {
			sched := &queuedScheduler{}
			promise.SetScheduler(sched)
			defer promise.SetScheduler(nil)
			doc := dom.NewDocument()
			container := kitex.Box(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
			defer kitex.Render(nil, container)
			callbacks := 0
			var mutation MutationResult[int]
			app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
				mutation = UseMutation(func(context.Context, int) (int, error) {
					if rejected {
						return 0, errors.New("request failed")
					}
					return 42, nil
				}, MutationOptions[int, int]{
					OnSuccess: func(int, int, MutationContext) { callbacks++ },
					OnError:   func(error, int, MutationContext) { callbacks++ },
				})
				return kitex.Box(kitex.BoxProps{})
			})
			kitex.Render(Provider(ProviderProps{Client: NewClient()}, app()), container)
			mutation.Mutate(1)
			<-sched.startBackground()
			sched.Flush()
			if callbacks != 1 || mutation.IsPending || mutation.IsError != rejected {
				t.Fatalf("expected normal settlement while mounted; callbacks=%d result=%+v", callbacks, mutation)
			}
			mutation.Mutate(2)
			<-sched.startBackground()
			kitex.Render(nil, container)
			sched.Flush()
			if callbacks != 1 {
				t.Errorf("callback ran after unmount: %d calls", callbacks)
			}
		})
	}
}

func TestMutationPanic(t *testing.T) {
	sched := &queuedScheduler{}
	promise.SetScheduler(sched)
	defer promise.ClearSchedulerIf(sched)

	var result MutationResult[int]
	var reported error
	mutate := func(context.Context, int) (int, error) { panic("offline") }
	opts := MutationOptions[int, int]{
		OnError: func(err error, _ int, _ MutationContext) { reported = err },
	}
	app := kitex.FC("Mutation", func(kitex.NoProps) kitex.Node {
		result = UseMutation(mutate, opts)
		return kitex.Box(kitex.BoxProps{})
	})
	mountWindTest(t, NewClient(), app())

	result.Mutate(7)
	<-sched.startBackground()
	sched.Flush()

	if reported == nil || reported.Error() != "wind: mutation panicked: offline" {
		t.Fatalf("unexpected OnError argument: %v", reported)
	}
	if result.IsPending || !result.IsError || result.Error != reported {
		t.Fatalf("unexpected mutation state: %+v", result)
	}
}

func TestOptimisticMutation(t *testing.T) {
	for _, outcome := range []string{"success", "error", "panic"} {
		t.Run(outcome, func(t *testing.T) {
			sched := &queuedScheduler{}
			promise.SetScheduler(sched)
			defer promise.ClearSchedulerIf(sched)

			client := NewClient()
			SetQueryData(client, "count", 1)
			failure := errors.New("offline")
			var result MutationResult[int]
			var calls []string
			var reported error

			check := func(vars int, ctx MutationContext) {
				t.Helper()
				if vars != 2 || ctx.Client != client || ctx.Rollback != 1 {
					t.Errorf("unexpected variables %d or context %+v", vars, ctx)
				}
			}
			opts := MutationOptions[int, int]{
				OnMutate: func(v int, ctx MutationContext) (any, error) {
					prev, _ := GetQueryData[string, int](ctx.Client, "count")
					SetQueryData(ctx.Client, "count", v)
					return prev, nil
				},
				OnSuccess: func(res, v int, ctx MutationContext) {
					check(v, ctx)
					if res != 3 {
						t.Errorf("success result = %d, want 3", res)
					}
					calls = append(calls, "success")
				},
				OnError: func(err error, v int, ctx MutationContext) {
					check(v, ctx)
					reported = err
					SetQueryData(ctx.Client, "count", ctx.Rollback)
					calls = append(calls, "error")
				},
				OnSettled: func(res int, err error, v int, ctx MutationContext) {
					check(v, ctx)
					want := 0
					if outcome == "success" {
						want = 3
					}
					if res != want || err != reported {
						t.Errorf("unexpected settlement (%d, %v)", res, err)
					}
					calls = append(calls, "settled")
				},
			}
			mutate := func(context.Context, int) (int, error) {
				switch outcome {
				case "panic":
					panic("offline")
				case "error":
					return -1, failure
				default:
					return 3, nil
				}
			}
			app := kitex.FC("Mutation", func(kitex.NoProps) kitex.Node {
				result = UseMutation(mutate, opts)
				return kitex.Box(kitex.BoxProps{})
			})
			mountWindTest(t, client, app())

			result.Mutate(2)
			if got, _ := GetQueryData[string, int](client, "count"); got != 2 {
				t.Fatalf("optimistic value = %d, want 2", got)
			}
			<-sched.startBackground()
			sched.Flush()

			wantHook, wantCount := "success", 2
			if outcome != "success" {
				wantHook, wantCount = "error", 1
				if reported == nil || (outcome == "error" && reported != failure) {
					t.Errorf("unexpected mutation error: %v", reported)
				}
			}
			if len(calls) != 2 || calls[0] != wantHook || calls[1] != "settled" {
				t.Errorf("unexpected callback order: %v", calls)
			}
			if got, _ := GetQueryData[string, int](client, "count"); got != wantCount {
				t.Errorf("settled value = %d, want %d", got, wantCount)
			}
		})
	}
}

func TestMutationPreparationAbort(t *testing.T) {
	sched := &queuedScheduler{}
	promise.SetScheduler(sched)
	defer promise.ClearSchedulerIf(sched)

	client := NewClient()
	SetQueryData(client, "count", 1)
	failure := errors.New("cannot prepare")
	var calls []int
	option := func(id int, prepareErr error) MutationOptions[int, int] {
		return MutationOptions[int, int]{
			OnMutate: func(v int, ctx MutationContext) (any, error) {
				calls = append(calls, id)
				if id == 1 {
					SetQueryData(ctx.Client, "count", v)
				}
				return id, prepareErr
			},
			OnError: func(err error, _ int, ctx MutationContext) {
				if ctx.Rollback != id || err != failure {
					t.Errorf("option %d: unexpected rollback or error", id)
				}
				if id == 1 {
					SetQueryData(ctx.Client, "count", ctx.Rollback)
				}
				calls = append(calls, id)
			},
			OnSettled: func(res int, err error, v int, ctx MutationContext) {
				if res != 0 || err != failure || v != 7 || ctx.Rollback != id {
					t.Errorf("option %d: unexpected settlement", id)
				}
				calls = append(calls, id)
			},
		}
	}
	var result MutationResult[int]
	attempts := 0
	mutate := func(context.Context, int) (int, error) {
		attempts++
		return 0, nil
	}
	app := kitex.FC("Mutation", func(kitex.NoProps) kitex.Node {
		result = UseMutation(mutate, option(1, nil), option(2, failure))
		return kitex.Box(kitex.BoxProps{})
	})
	mountWindTest(t, client, app())

	result.Mutate(7)
	<-sched.startBackground()
	sched.Flush()

	if attempts != 0 || result.IsPending || !result.IsError || result.Error != failure {
		t.Errorf("attempts = %d, result = %+v", attempts, result)
	}
	if !slices.Equal(calls, []int{1, 2, 1, 1, 2, 2}) {
		t.Errorf("unexpected callback order: %v", calls)
	}
	if got, _ := GetQueryData[string, int](client, "count"); got != 1 {
		t.Errorf("rolled back count = %d, want 1", got)
	}
}

func TestMutationNilFunction(t *testing.T) {
	sched := &queuedScheduler{}
	promise.SetScheduler(sched)
	defer promise.ClearSchedulerIf(sched)

	var result MutationResult[int]
	app := kitex.FC("Mutation", func(kitex.NoProps) kitex.Node {
		result = UseMutation[int, int](nil)
		return kitex.Box(kitex.BoxProps{})
	})
	mountWindTest(t, NewClient(), app())

	result.Mutate(7)
	sched.Flush()

	if result.IsPending || result.IsError || len(sched.background) != 0 {
		t.Fatalf("nil mutation started work: %+v", result)
	}
}
