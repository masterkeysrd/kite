package wind

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/core/promise"
)

// capture hands a value written during a component render to the test
// goroutine. Renders run on whichever goroutine flushed the dirty queue, so
// promise callbacks and stream events re-render off the test goroutine and a
// plain variable would be a data race.
type capture[T any] struct {
	mu    sync.Mutex
	value T
}

func (c *capture[T]) set(v T) {
	c.mu.Lock()
	c.value = v
	c.mu.Unlock()
}

func (c *capture[T]) get() T {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.value
}

// waitFor polls cond until it holds or the timeout elapses. It replaces fixed
// sleeps, which are both flaky under -race and a source of false positives.
func waitFor(t *testing.T, cond func() bool) bool {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return true
		}
		time.Sleep(2 * time.Millisecond)
	}
	return cond()
}

type mutationSuccess struct {
	result    string
	variables int
	client    *Client
}

// counter tallies fetch or connection attempts that happen on worker
// goroutines.
type counter struct {
	n atomic.Int64
}

func (c *counter) inc() int { return int(c.n.Add(1)) }
func (c *counter) get() int { return int(c.n.Load()) }

// recorder collects every value a component renders. Tests that need to assert
// on an early render pass (for example the initial loading state) cannot read a
// single "latest" value, because a settled fetch may already have re-rendered
// with new data by the time the test looks.
type recorder[T any] struct {
	mu     sync.Mutex
	values []T
}

func (r *recorder[T]) add(v T) {
	r.mu.Lock()
	r.values = append(r.values, v)
	r.mu.Unlock()
}

func (r *recorder[T]) all() []T {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.values)
}

func mountWindTest(t *testing.T, client *Client, view kitex.Node) func() {
	t.Helper()

	doc := dom.NewDocument()
	container := kitex.Box(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	kitex.Render(Provider(ProviderProps{Client: client}, view), container)

	unmount := func() { kitex.Render(nil, container) }
	t.Cleanup(client.Close)
	t.Cleanup(unmount)
	return unmount
}

func TestKeepPreviousData(t *testing.T) {
	for _, fail := range []bool{false, true} {
		t.Run(fmt.Sprintf("fail=%t", fail), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client := NewClient()
				SetQueryData(client, 1, "first")
				failure := errors.New("page unavailable")
				release := make(chan struct{})
				fetch := func(ctx context.Context, _ int) (string, error) {
					select {
					case <-ctx.Done():
						return "", ctx.Err()
					case <-release:
					}
					if fail {
						return "", failure
					}
					return "second", nil
				}

				var result capture[Result[string]]
				var page kitex.StateSetter[int]
				var keep kitex.StateSetter[bool]
				app := kitex.FC("Page", func(kitex.NoProps) kitex.Node {
					key, setPage := kitex.UseState(1)
					retain, setKeep := kitex.UseState(true)
					page, keep = setPage, setKeep
					result.set(Use(key(), fetch, Options{
						StaleTime:        time.Hour,
						KeepPreviousData: retain(),
					}))
					return kitex.Text(result.get().Data)
				})
				mountWindTest(t, client, app())
				synctest.Wait()

				page(2)
				synctest.Wait()
				got := result.get()
				if got.Data != "first" || !got.IsPlaceholderData ||
					got.IsLoading || !got.IsFetching {
					t.Fatalf("while fetching page 2: %+v", got)
				}

				keep(false)
				synctest.Wait()
				got = result.get()
				if got.IsPlaceholderData || !got.IsLoading || got.Data != "" {
					t.Fatalf("after disabling placeholder: %+v", got)
				}
				keep(true)
				close(release)
				synctest.Wait()

				got = result.get()
				if got.IsPlaceholderData || got.IsLoading || got.IsFetching {
					t.Fatalf("unexpected settled flags: %+v", got)
				}
				if fail {
					if !got.IsError || got.Data != "" || !errors.Is(got.Error, failure) {
						t.Fatalf("expected page 2 error: %+v", got)
					}
				} else if got.IsError || got.Data != "second" {
					t.Fatalf("expected page 2 data: %+v", got)
				}
			})
		})
	}
}

func TestRefetchInterval(t *testing.T) {
	for _, action := range []string{"disable", "unmount", "close"} {
		t.Run(action, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				const interval = 15 * time.Millisecond
				client := NewClient()
				var attempts counter
				var enable kitex.StateSetter[bool]
				release := make(chan struct{})
				fetch := func(context.Context, string) (int, error) {
					n := attempts.inc()
					if n == 1 {
						<-release
					}
					return n, nil
				}
				app := kitex.FC("Polling", func(kitex.NoProps) kitex.Node {
					enabled, setter := kitex.UseState(true)
					enable = setter
					Use("key", fetch, Options{
						Enabled:         Some(enabled()),
						RefetchInterval: interval,
					})
					return kitex.Text("poll")
				})
				unmount := mountWindTest(t, client, app())
				time.Sleep(3 * interval)
				synctest.Wait()
				close(release)
				synctest.Wait()
				if got := attempts.get(); got != 1 {
					t.Fatalf("slow fetch queued extra requests: %d", got)
				}

				time.Sleep(3 * interval)
				synctest.Wait()
				before := attempts.get()
				if before != 4 {
					t.Fatalf("expected three polls, got %d", before-1)
				}

				switch action {
				case "disable":
					enable(false)
				case "unmount":
					unmount()
				case "close":
					client.Close()
				}
				synctest.Wait()
				time.Sleep(4 * interval)
				synctest.Wait()

				if got := attempts.get(); got != before {
					t.Fatalf("%d calls after %s, want %d", got, action, before)
				}
			})
		})
	}
}

func TestQueryRetries(t *testing.T) {
	for _, mode := range []string{"success", "exhausted", "panic", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client := NewClient()
				var attempts counter
				var delays recorder[int]
				var result capture[Result[int]]
				failure := errors.New("offline")
				o := Options{Retry: 2, RetryDelay: func(n int) time.Duration {
					delays.add(n)
					if mode == "cancel" {
						return 5 * time.Second
					}
					return 5 * time.Millisecond
				}}
				if mode == "panic" || mode == "cancel" {
					o.Retry = 3
				}
				fetch := func(context.Context, string) (int, error) {
					n := attempts.inc()
					if mode == "panic" {
						panic("offline")
					}
					if mode == "success" && n == 3 {
						return 42, nil
					}
					return 0, failure
				}
				app := kitex.FC("Retry", func(kitex.NoProps) kitex.Node {
					result.set(Use("key", fetch, o))
					return kitex.Text("retry")
				})
				mountWindTest(t, client, app())
				synctest.Wait()

				if mode == "cancel" {
					start := time.Now()
					client.Close()
					if time.Since(start) != 0 || attempts.get() != 1 ||
						!slices.Equal(delays.all(), []int{0}) {
						t.Fatal("close did not interrupt first backoff")
					}
					return
				}

				time.Sleep(10 * time.Millisecond)
				synctest.Wait()
				got := result.get()
				if mode == "panic" {
					if attempts.get() != 1 || !got.IsError || len(delays.all()) != 0 {
						t.Fatalf("panic retried or swallowed: %+v", got)
					}
					return
				}
				if attempts.get() != 3 || !slices.Equal(delays.all(), []int{0, 1}) {
					t.Fatalf("calls=%d, delays=%v", attempts.get(), delays.all())
				}
				if mode == "success" && (got.IsError || got.Data != 42) {
					t.Fatalf("expected recovered query: %+v", got)
				}
				if mode == "exhausted" && (!got.IsError || !errors.Is(got.Error, failure)) {
					t.Fatalf("expected retry exhaustion: %+v", got)
				}
			})
		})
	}
}

func TestDefaultRetryDelay(t *testing.T) {
	for attempt, seconds := range []int{1, 2, 4, 8, 16, 30, 30, 30} {
		if got := defaultRetryDelay(attempt); got != time.Duration(seconds)*time.Second {
			t.Errorf("attempt %d: delay %v, want %ds", attempt, got, seconds)
		}
	}
}

func TestPrefetchMount(t *testing.T) {
	for _, warm := range []bool{true, false} {
		t.Run(fmt.Sprintf("warm=%t", warm), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				client := NewClient()
				var calls counter
				var renders recorder[Result[int]]
				release := make(chan struct{})
				o := Options{StaleTime: time.Minute}
				fetch := func(context.Context, int) (int, error) {
					calls.inc()
					<-release
					return 42, nil
				}
				PrefetchQuery(client, 1, fetch, o)
				PrefetchQuery(client, 1, fetch, o)
				if warm {
					close(release)
				}
				synctest.Wait()

				app := kitex.FC("Detail", func(kitex.NoProps) kitex.Node {
					renders.add(Use(1, fetch, o))
					return kitex.Text("detail")
				})
				mountWindTest(t, client, app())
				first := renders.all()[0]
				if warm {
					if first.Data != 42 || first.IsLoading || first.IsFetching {
						t.Fatalf("unexpected first warm render: %+v", first)
					}
				} else {
					if !first.IsFetching || !first.IsLoading {
						t.Fatalf("did not join prefetch: %+v", first)
					}
					close(release)
				}
				synctest.Wait()

				all := renders.all()
				if calls.get() != 1 || all[len(all)-1].Data != 42 {
					t.Fatalf("fetches=%d, final result=%+v", calls.get(), all[len(all)-1])
				}
			})
		})
	}
}

func TestPrefetchInvalidatedDuringFetch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := NewClient()
		release := make(chan struct{})
		PrefetchQuery(client, "key", func(context.Context, string) (string, error) {
			<-release
			return "v1", nil
		})
		synctest.Wait()
		client.InvalidateQueries("key")
		close(release)
		synctest.Wait()
		if got, ok := GetQueryData[string, string](client, "key"); !ok || got != "v1" {
			t.Fatalf("prefetched data = %q, present = %t; want v1", got, ok)
		}

		var data capture[string]
		fetch := func(context.Context, string) (string, error) {
			return "v2", nil
		}
		app := kitex.FC("Detail", func(kitex.NoProps) kitex.Node {
			result := Use("key", fetch, Options{StaleTime: time.Minute})
			data.set(result.Data)
			return kitex.Text(result.Data)
		})
		mountWindTest(t, client, app())
		synctest.Wait()
		if got := data.get(); got != "v2" {
			t.Fatalf("mounted query data = %q, want v2", got)
		}
	})
}

func TestPrefetchInvalidatedDuringFailingFetch(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := NewClient()
		t.Cleanup(client.Close)

		SetQueryData(client, "key", "seed")

		release := make(chan struct{})
		PrefetchQuery(client, "key", func(context.Context, string) (string, error) {
			<-release
			return "", errors.New("stale transient failure")
		})

		synctest.Wait()
		client.InvalidateQueries("key")
		close(release)
		synctest.Wait()

		var result capture[Result[string]]
		fetch := func(context.Context, string) (string, error) {
			return "recovered", nil
		}
		app := kitex.FC("Detail", func(kitex.NoProps) kitex.Node {
			res := Use("key", fetch, Options{StaleTime: time.Minute})
			result.set(res)
			return kitex.Text(res.Data)
		})

		mountWindTest(t, client, app())
		synctest.Wait()

		got := result.get()
		if got.IsError || got.Data != "recovered" {
			t.Fatalf("mounted query = %+v, want recovered without error", got)
		}
	})
}

func TestPrefetchDefaultStaleTime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := NewClient()
		t.Cleanup(client.Close)
		SetQueryData(client, "key", "seed")
		PrefetchQuery(client, "key", func(context.Context, string) (string, error) {
			return "refetched", nil
		})
		synctest.Wait()
		if got, ok := GetQueryData[string, string](client, "key"); !ok || got != "refetched" {
			t.Fatalf("query data = %q, present = %t; want refetched", got, ok)
		}
	})
}

func TestPrefetchLifecycle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		client := NewClient()
		t.Cleanup(client.Close)
		client.GcTime = time.Minute
		var calls counter
		fetch := func(context.Context, string) (int, error) {
			return calls.inc(), nil
		}
		o := Options{StaleTime: time.Second}
		PrefetchQuery(nil, "key", fetch)
		PrefetchQuery[string, int](client, "key", nil)
		if calls.get() != 0 || len(client.cache) != 0 {
			t.Fatal("nil prefetch created work")
		}

		PrefetchQuery(client, "key", fetch, o)
		synctest.Wait()
		PrefetchQuery(client, "key", fetch, o)
		synctest.Wait()
		if calls.get() != 1 {
			t.Fatal("fresh cache entry refetched")
		}

		time.Sleep(2 * time.Second)
		PrefetchQuery(client, "key", fetch, o)
		synctest.Wait()
		if calls.get() != 2 {
			t.Fatal("stale cache entry not refreshed")
		}
		time.Sleep(client.GcTime)
		synctest.Wait()
		if _, found := GetQueryData[string, int](client, "key"); found {
			t.Fatal("unused prefetch not evicted")
		}

		var stopped atomic.Bool
		PrefetchQuery(client, "key", func(ctx context.Context, _ string) (int, error) {
			<-ctx.Done()
			stopped.Store(true)
			return 0, ctx.Err()
		})
		synctest.Wait()
		client.Close()

		if !stopped.Load() {
			t.Fatal("Close returned before prefetch exited")
		}
	})
}

func TestQueryPredicates(t *testing.T) {
	type listKey struct{ Filter string }
	open := listKey{"open"}
	keys := []any{open, listKey{"done"}, "unrelated"}

	for _, mode := range []string{"legacy", "where", "typed"} {
		t.Run(mode, func(t *testing.T) {
			client := NewClient()
			t.Cleanup(client.Close)
			requests := make(map[any]context.Context)
			for _, key := range keys {
				SetQueryData(client, key, 1)
				entry, _ := client.getOrCreateEntry(key)
				requests[key], entry.cancel = context.WithCancel(t.Context())
			}

			match := func(k listKey) bool {
				_, found := GetQueryData[listKey, int](client, k)
				return found && k == open
			}
			anyMatch := func(key any) bool {
				k, ok := key.(listKey)
				return ok && match(k)
			}

			switch mode {
			case "legacy":
				client.InvalidateQueries(anyMatch)
				client.CancelQueries(anyMatch)
			case "where":
				client.InvalidateQueriesWhere(nil)
				client.CancelQueriesWhere(nil)
				(*Client)(nil).InvalidateQueriesWhere(anyMatch)
				(*Client)(nil).CancelQueriesWhere(anyMatch)
				client.InvalidateQueriesWhere(anyMatch)
				client.CancelQueriesWhere(anyMatch)
			case "typed":
				InvalidateQueriesOf[listKey](client, nil)
				CancelQueriesOf[listKey](client, nil)
				InvalidateQueriesOf(nil, match)
				CancelQueriesOf(nil, match)
				InvalidateQueriesOf(client, match)
				CancelQueriesOf(client, match)
			}

			for _, key := range keys {
				entry, _ := client.getOrCreateEntry(key)
				want := key == open
				if got := entry.state.updatedAt.IsZero(); got != want {
					t.Errorf("%v invalidated = %t, want %t", key, got, want)
				}
				if got := requests[key].Err() != nil; got != want {
					t.Errorf("%v canceled = %t, want %t", key, got, want)
				}
			}
		})
	}
}

func TestQueryCancellation(t *testing.T) {
	for _, action := range []string{"unmount", "cancel key", "close client"} {
		t.Run(action, func(t *testing.T) {
			client := NewClient()
			started := make(chan struct{})
			stopped := make(chan error, 1)
			fetch := func(ctx context.Context, _ string) (int, error) {
				close(started)
				<-ctx.Done()
				stopped <- ctx.Err()
				return 0, ctx.Err()
			}
			app := kitex.FC("Query", func(kitex.NoProps) kitex.Node {
				Use("key", fetch)
				return kitex.Box(kitex.BoxProps{})
			})
			unmount := mountWindTest(t, client, app())
			<-started

			switch action {
			case "unmount":
				unmount()
			case "cancel key":
				client.CancelQueries("key")
			case "close client":
				client.Close()
			}

			if err := <-stopped; !errors.Is(err, context.Canceled) {
				t.Fatalf("fetch returned %v, want cancellation", err)
			}
		})
	}
}

func TestQueryPanicThenRefetch(t *testing.T) {
	var attempts counter
	var result capture[Result[int]]
	fetch := func(context.Context, string) (int, error) {
		if attempts.inc() == 1 {
			panic("offline")
		}
		return 42, nil
	}
	app := kitex.FC("Query", func(kitex.NoProps) kitex.Node {
		result.set(Use("key", fetch))
		return kitex.Box(kitex.BoxProps{})
	})

	mountWindTest(t, NewClient(), app())

	if !waitFor(t, func() bool { return result.get().IsError }) {
		t.Fatal("query did not report the panic")
	}
	failed := result.get()
	if failed.IsFetching || fmt.Sprint(failed.Error) != "wind: query panicked: offline" {
		t.Fatalf("unexpected query failure: %+v", failed)
	}

	failed.Refetch()

	if !waitFor(t, func() bool { return result.get().Data == 42 }) {
		t.Fatal("refetch did not recover")
	}
	if recovered := result.get(); recovered.IsError || recovered.Error != nil {
		t.Fatalf("refetch retained error: %+v", recovered)
	}
}

func TestQueryNilFetcher(t *testing.T) {
	sched := &queuedScheduler{}
	promise.SetScheduler(sched)
	defer promise.ClearSchedulerIf(sched)

	var result capture[Result[int]]
	app := kitex.FC("Query", func(kitex.NoProps) kitex.Node {
		result.set(Use[string, int]("key", nil))
		return kitex.Box(kitex.BoxProps{})
	})
	client := NewClient()
	mountWindTest(t, client, app())

	if result.get().IsFetching {
		t.Fatal("nil fetcher reported fetching on mount")
	}
	result.get().Refetch()
	if result.get().IsFetching {
		t.Fatal("nil fetcher reported fetching after refetch")
	}
	client.Close()

	if len(sched.background) != 0 {
		t.Fatal("nil fetcher scheduled background work")
	}
}

func TestQueryNilFetcherPreservesSharedEntry(t *testing.T) {
	client := NewClient()
	failure := errors.New("offline")
	var attempts counter
	var active, observer capture[Result[int]]
	fetch := func(context.Context, string) (int, error) {
		if attempts.inc() == 1 {
			return 0, failure
		}
		return 42, nil
	}
	query := kitex.FC("Query", func(kitex.NoProps) kitex.Node {
		active.set(Use("key", fetch))
		return kitex.Box(kitex.BoxProps{})
	})
	observe := kitex.FC("Observer", func(kitex.NoProps) kitex.Node {
		observer.set(Use[string, int]("key", nil))
		return kitex.Box(kitex.BoxProps{})
	})

	mountWindTest(t, client, query())
	if !waitFor(t, func() bool { return active.get().IsError }) {
		t.Fatal("query did not report the initial error")
	}
	mountWindTest(t, client, observe())
	if got := observer.get(); !got.IsError || !errors.Is(got.Error, failure) || got.IsFetching {
		t.Fatalf("observer did not preserve the cached error: %+v", got)
	}

	observer.get().Refetch()
	if !waitFor(t, func() bool { return active.get().Data == 42 && observer.get().Data == 42 }) {
		t.Fatal("shared refetch did not update both subscribers")
	}
}

type ChildProps struct {
	Key     string
	Fetcher func(context.Context, string) (string, error)
}

var ChildQueryComp = kitex.FC("ChildQueryComp", func(props ChildProps) kitex.Node {
	res := Use(props.Key, props.Fetcher)
	return kitex.Box(kitex.BoxProps{ID: "child"}, kitex.Text(res.Data))
})

func TestRequestDeduping(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	client := NewClient()

	sched := &queuedScheduler{}
	promise.SetScheduler(sched)
	defer promise.ClearSchedulerIf(sched)

	var fetchCount counter
	fetcher := func(context.Context, string) (string, error) {
		fetchCount.inc()
		return "data", nil
	}

	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		return kitex.Box(kitex.BoxProps{},
			ChildQueryComp.Props(ChildProps{Key: "same_key", Fetcher: fetcher}),
			ChildQueryComp.Props(ChildProps{Key: "same_key", Fetcher: fetcher}),
		)
	})

	kitex.Render(Provider(ProviderProps{Client: client}, app()), container)

	<-sched.startBackground()
	sched.Flush()

	if count := fetchCount.get(); count != 1 {
		t.Errorf("expected one shared fetch, got %d", count)
	}
}

func TestQueryInvalidation(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	client := NewClient()

	releaseRefetch := make(chan struct{}, 1)
	var fetchCount int
	var mu sync.Mutex

	fetcher := func(ctx context.Context, key string) (string, error) {
		mu.Lock()
		fetchCount++
		currentCount := fetchCount
		mu.Unlock()

		if currentCount == 2 {
			<-releaseRefetch
		}
		return "value_" + string(rune('0'+currentCount)), nil
	}

	var result capture[Result[string]]
	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		res := Use("test_key", fetcher)
		result.set(res)
		return kitex.Box(kitex.BoxProps{ID: "box"}, kitex.Text(res.Data))
	})

	// Render initially
	kitex.Render(Provider(ProviderProps{Client: client}, app()), container)

	if !waitFor(t, func() bool { return result.get().Data == "value_1" }) {
		t.Fatalf("expected initial data to be value_1, got %q", result.get().Data)
	}
	if result.get().IsFetching {
		t.Fatal("expected isFetching to be false after completion")
	}

	// Invalidate the query
	client.InvalidateQueries("test_key")

	// The query should transition to isFetching = true
	if !waitFor(t, func() bool { return result.get().IsFetching }) {
		t.Error("expected IsFetching to be true after InvalidateQueries")
	}

	releaseRefetch <- struct{}{}

	// Wait for the second fetch to complete
	if !waitFor(t, func() bool { return result.get().Data == "value_2" }) {
		t.Errorf("expected updated data to be value_2, got %q", result.get().Data)
	}
	if result.get().IsFetching {
		t.Error("expected IsFetching to be false after invalidation fetch completes")
	}
}

func TestMutation(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	client := NewClient()

	var success capture[mutationSuccess]

	mutOpts := MutationOptions[int, string]{
		OnSuccess: func(res string, vars int, ctx MutationContext) {
			success.set(mutationSuccess{result: res, variables: vars, client: ctx.Client})
		},
	}

	var mutation capture[MutationResult[int]]
	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		res := UseMutation(func(ctx context.Context, vars int) (string, error) {
			return "mut_res", nil
		}, mutOpts)
		mutation.set(res)
		return kitex.Box(kitex.BoxProps{})
	})

	kitex.Render(Provider(ProviderProps{Client: client}, app()), container)

	if mutation.get().IsPending {
		t.Fatal("expected mutation not to be pending initially")
	}

	mutation.get().Mutate(42)

	if !waitFor(t, func() bool { return success.get().client != nil }) {
		t.Fatal("expected onSuccess to fire")
	}
	if success.get().result != "mut_res" {
		t.Errorf("expected onSuccess result 'mut_res', got %q", success.get().result)
	}
	if success.get().variables != 42 {
		t.Errorf("expected onSuccess variables 42, got %d", success.get().variables)
	}
	if success.get().client != client {
		t.Errorf("expected onSuccess client to match, got %v", success.get().client)
	}
}

func BenchmarkClient_InvalidateQueries(b *testing.B) {
	for _, numSubs := range []int{1, 10, 100} {
		b.Run(fmt.Sprintf("%d_subscribers", numSubs), func(b *testing.B) {
			client := NewClient()
			entry := &queryEntry{
				key: "key",
				state: queryState{
					status: "success",
				},
				subscribers: make(map[int]func()),
			}
			entry.refetch = func() {
				entry.mu.Lock()
				entry.state.isFetching = true
				entry.mu.Unlock()
				entry.notifySubscribers()
				entry.mu.Lock()
				entry.state.isFetching = false
				entry.mu.Unlock()
			}
			client.cache["key"] = entry

			entry.mu.Lock()
			for i := range numSubs {
				entry.subscribers[i] = func() {}
			}
			entry.mu.Unlock()

			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				client.InvalidateQueries("key")
			}
		})
	}
}

func BenchmarkUseQuery(b *testing.B) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	defer kitex.Render(nil, container)

	client := NewClient()
	fetcher := func(ctx context.Context, key string) (string, error) {
		return "data", nil
	}

	comp := kitex.FC("Comp", func(_ kitex.NoProps) kitex.Node {
		res := Use("key", fetcher)
		return kitex.Box(kitex.BoxProps{ID: res.Data})
	})

	for b.Loop() {
		kitex.Render(Provider(ProviderProps{Client: client}, comp()), container)
	}
}

func BenchmarkUseMutation(b *testing.B) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	defer kitex.Render(nil, container)

	client := NewClient()
	mutationFn := func(ctx context.Context, val int) (string, error) {
		return "ok", nil
	}

	comp := kitex.FC("Comp", func(_ kitex.NoProps) kitex.Node {
		res := UseMutation(mutationFn)
		var char rune
		if res.IsPending {
			char = 'Y'
		} else {
			char = 'N'
		}
		return kitex.Box(kitex.BoxProps{}, kitex.Text(string(char)))
	})

	for b.Loop() {
		kitex.Render(Provider(ProviderProps{Client: client}, comp()), container)
	}
}

func TestQueryInitialLoadingState(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	client := NewClient()

	fetcher := func(ctx context.Context, key string) (string, error) {
		time.Sleep(10 * time.Millisecond)
		return "data", nil
	}

	var observed recorder[Result[string]]
	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		res := Use("test_loading_key", fetcher)
		observed.add(res)
		return kitex.Box(kitex.BoxProps{}, kitex.Text(res.Data))
	})

	// Render initially. On this very first render, the hook should report IsLoading as true.
	kitex.Render(Provider(ProviderProps{Client: client}, app()), container)

	first := observed.all()[0]
	if !first.IsLoading {
		t.Error("expected IsLoading to be true on the first render pass")
	}
	if first.Data != "" {
		t.Errorf("expected initial data to be empty, got %q", first.Data)
	}

	// After the fetch settles, a later render pass should report it complete.
	if !waitFor(t, func() bool {
		for _, r := range observed.all() {
			if r.Data == "data" {
				return true
			}
		}
		return false
	}) {
		t.Error("expected a render pass with settled data 'data'")
	}

	latestAll := observed.all()
	latest := latestAll[len(latestAll)-1]
	if latest.IsLoading {
		t.Error("expected IsLoading to be false after query settles")
	}
	if latest.Data != "data" {
		t.Errorf("expected settled data to be 'data', got %q", latest.Data)
	}
}

func TestStream_UnmountCancellation(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)

	client := NewClient()
	ctxCancelled := make(chan struct{})

	source := func(ctx context.Context, _ string) iter.Seq2[string, error] {
		return func(yield func(string, error) bool) {
			select {
			case <-ctx.Done():
				close(ctxCancelled)
				return
			case <-time.After(1 * time.Second):
				yield("data", nil)
			}
		}
	}

	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		res := UseStream("stream_cancel", Stream[string, string]{
			Source: source,
		})
		return kitex.Box(kitex.BoxProps{}, kitex.Text(res.Data))
	})

	// Mount
	kitex.Render(Provider(ProviderProps{Client: client}, app()), container)

	time.Sleep(10 * time.Millisecond)

	// Unmount
	kitex.Render(nil, container)

	select {
	case <-ctxCancelled:
		// Success!
	case <-time.After(1 * time.Second):
		t.Fatal("expected stream context to be cancelled on unmount")
	}
}

func TestStream_Deduplication(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	client := NewClient()
	var streamCount int
	var mu sync.Mutex

	source := func(ctx context.Context, _ string) iter.Seq2[string, error] {
		return func(yield func(string, error) bool) {
			mu.Lock()
			streamCount++
			mu.Unlock()
			yield("initial", nil)
		}
	}

	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		return kitex.Box(kitex.BoxProps{},
			ChildStreamComp.Props(ChildStreamProps{Key: "same_key", Source: source}),
			ChildStreamComp.Props(ChildStreamProps{Key: "same_key", Source: source}),
		)
	})

	kitex.Render(Provider(ProviderProps{Client: client}, app()), container)

	time.Sleep(20 * time.Millisecond)

	mu.Lock()
	count := streamCount
	mu.Unlock()

	if count != 1 {
		t.Errorf("expected stream to be created once, got %d", count)
	}
}

type ChildStreamProps struct {
	Key    string
	Source func(context.Context, string) iter.Seq2[string, error]
}

var ChildStreamComp = kitex.FC("ChildStreamComp", func(props ChildStreamProps) kitex.Node {
	res := UseStream(props.Key, Stream[string, string]{
		Source: props.Source,
	})
	return kitex.Box(kitex.BoxProps{}, kitex.Text(res.Data))
})

func TestStream_Coalescing(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	// Set test scheduler
	sched := &testScheduler{}
	promise.SetScheduler(sched)
	defer promise.SetScheduler(nil)

	client := NewClient()

	source := func(ctx context.Context, _ string) iter.Seq2[string, error] {
		return func(yield func(string, error) bool) {
			// Yield 10 values in a loop as fast as possible
			for i := range 10 {
				if !yield(fmt.Sprintf("val_%d", i), nil) {
					return
				}
			}
		}
	}

	var renderCount int
	var mu sync.Mutex
	var lastData string

	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		res := UseStream("coalesce_key", Stream[string, string]{
			Source: source,
		})
		mu.Lock()
		renderCount++
		lastData = res.Data
		mu.Unlock()
		return kitex.Box(kitex.BoxProps{}, kitex.Text(res.Data))
	})

	kitex.Render(Provider(ProviderProps{Client: client}, app()), container)

	// Wait for background events to queue their microtasks
	time.Sleep(30 * time.Millisecond)

	// Flush queued microtasks (coalesced pass)
	sched.Flush()

	// Wait a tiny bit more for layout effects if any
	time.Sleep(10 * time.Millisecond)

	mu.Lock()
	count := renderCount
	data := lastData
	mu.Unlock()

	// 1 for initial render (connecting/loading state), and up to 3 for update and cleanup passes.
	if count > 4 {
		t.Errorf("expected render count to be coalesced (<= 4 passes), got %d", count)
	}
	if data != "val_9" {
		t.Errorf("expected last data to be val_9, got %q", data)
	}
}

func TestStream_InvalidationCoalescing(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	// Set test scheduler
	sched := &testScheduler{}
	promise.SetScheduler(sched)
	defer promise.SetScheduler(nil)

	client := NewClient()
	var startCount int
	var mu sync.Mutex

	source := func(ctx context.Context, _ string) iter.Seq2[string, error] {
		return func(yield func(string, error) bool) {
			mu.Lock()
			startCount++
			mu.Unlock()
			yield("value", nil)
		}
	}

	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		res := UseStream("invalidate_key", Stream[string, string]{
			Source: source,
		})
		return kitex.Box(kitex.BoxProps{}, kitex.Text(res.Data))
	})

	kitex.Render(Provider(ProviderProps{Client: client}, app()), container)

	// Wait and flush initial connection
	time.Sleep(20 * time.Millisecond)
	sched.Flush()

	mu.Lock()
	initialStarts := startCount
	mu.Unlock()

	if initialStarts != 1 {
		t.Fatalf("expected stream to start once initially, got %d", initialStarts)
	}

	// Trigger invalidations 10 times in a tight loop
	for range 10 {
		client.InvalidateQueries("invalidate_key")
	}

	// Flush the coalesced invalidation microtask to trigger the reconnect/executeStream call
	sched.Flush()

	// Wait for the reconnected background stream to start and increment startCount
	time.Sleep(20 * time.Millisecond)

	mu.Lock()
	finalStarts := startCount
	mu.Unlock()

	// It should have connected exactly once initially, and exactly once for the coalesced invalidations.
	if finalStarts != 2 {
		t.Errorf("expected exactly 2 starts total (1 initial + 1 coalesced invalidation), got %d", finalStarts)
	}
}

func TestStream_ManualReconnection(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	client := NewClient()
	var startCount counter

	starts := startCount.get

	source := func(ctx context.Context, _ string) iter.Seq2[string, error] {
		return func(yield func(string, error) bool) {
			startCount.inc()
			yield("val", nil)
		}
	}

	var capturedResult capture[StreamResult[string]]
	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		res := UseStream("reconnect_key", Stream[string, string]{
			Source: source,
		})
		capturedResult.set(res)
		return kitex.Box(kitex.BoxProps{})
	})

	kitex.Render(Provider(ProviderProps{Client: client}, app()), container)

	if !waitFor(t, func() bool { return starts() == 1 }) {
		t.Fatalf("expected stream to connect initially, got %d", starts())
	}

	// Trigger manual refetch (reconnection)
	capturedResult.get().Refetch()

	if !waitFor(t, func() bool { return starts() == 2 }) {
		t.Errorf("expected stream to reconnect, total starts should be 2, got %d", starts())
	}
}

type testScheduler struct {
	mu         sync.Mutex
	microtasks []func()
}

func (s *testScheduler) RunBackground(task func(ctx context.Context)) {
	go task(context.Background())
}

func (s *testScheduler) Spawn(task func(ctx context.Context)) {
	go task(context.Background())
}

func (s *testScheduler) QueueMicrotask(task func()) {
	s.mu.Lock()
	s.microtasks = append(s.microtasks, task)
	s.mu.Unlock()
}

func (s *testScheduler) QueueMacrotask(task func()) {
	s.QueueMicrotask(task)
}

func (s *testScheduler) Flush() {
	for {
		s.mu.Lock()
		if len(s.microtasks) == 0 {
			s.mu.Unlock()
			break
		}
		tasks := s.microtasks
		s.microtasks = nil
		s.mu.Unlock()

		for _, t := range tasks {
			t()
		}
	}
}

func TestCacheEviction(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	client := NewClient()
	client.GcTime = 10 * time.Millisecond

	fetcher := func(ctx context.Context, key string) (string, error) {
		return "data", nil
	}

	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		res := Use("evict_key", fetcher)
		return kitex.Box(kitex.BoxProps{}, kitex.Text(res.Data))
	})

	// Mount & fetch
	kitex.Render(Provider(ProviderProps{Client: client}, app()), container)
	time.Sleep(20 * time.Millisecond)

	// Verify it's in the cache
	client.mu.Lock()
	_, foundBefore := client.cache["evict_key"]
	client.mu.Unlock()
	if !foundBefore {
		t.Fatal("expected query entry to be in cache after mount")
	}

	// Unmount
	kitex.Render(nil, container)

	// Verify that the entry is NOT removed immediately if GcTime is not yet elapsed
	client.mu.Lock()
	_, foundAfterImmediate := client.cache["evict_key"]
	client.mu.Unlock()
	if !foundAfterImmediate {
		t.Fatal("expected query entry to still be in cache immediately after unmount before GcTime")
	}

	// Wait for eviction timer to elapse
	time.Sleep(30 * time.Millisecond)

	// Verify it's evicted from the cache
	client.mu.Lock()
	_, foundAfterGc := client.cache["evict_key"]
	client.mu.Unlock()
	if foundAfterGc {
		t.Error("expected query entry to be evicted from cache after GcTime has passed")
	}
}

func TestInvalidateQueries_PrefixAndPredicateMatching(t *testing.T) {
	client := NewClient()

	var refetchCount1, refetchCount2, refetchCount3 int
	var mu sync.Mutex

	entry1 := &queryEntry{
		key:         [2]string{"todos", "list"},
		state:       queryState{status: "success"},
		subscribers: map[int]func(){1: func() {}},
	}
	entry1.refetch = func() {
		mu.Lock()
		refetchCount1++
		mu.Unlock()
	}

	entry2 := &queryEntry{
		key:         [2]string{"todos", "detail"},
		state:       queryState{status: "success"},
		subscribers: map[int]func(){1: func() {}},
	}
	entry2.refetch = func() {
		mu.Lock()
		refetchCount2++
		mu.Unlock()
	}

	entry3 := &queryEntry{
		key:         [2]string{"users", "list"},
		state:       queryState{status: "success"},
		subscribers: map[int]func(){1: func() {}},
	}
	entry3.refetch = func() {
		mu.Lock()
		refetchCount3++
		mu.Unlock()
	}

	client.cache[entry1.key] = entry1
	client.cache[entry2.key] = entry2
	client.cache[entry3.key] = entry3

	// 1. Invalidate with Prefix []string{"todos"}
	client.InvalidateQueries([]string{"todos"})
	time.Sleep(10 * time.Millisecond)

	mu.Lock()
	c1, c2, c3 := refetchCount1, refetchCount2, refetchCount3
	mu.Unlock()

	if c1 != 1 || c2 != 1 {
		t.Errorf("expected entry1 and entry2 to be refetched once, got c1=%d, c2=%d", c1, c2)
	}
	if c3 != 0 {
		t.Errorf("expected entry3 to not be refetched, got %d", c3)
	}

	// 2. Invalidate with Predicate
	var predCount1, predCount2, predCount3 int
	entry1.refetch = func() { mu.Lock(); predCount1++; mu.Unlock() }
	entry2.refetch = func() { mu.Lock(); predCount2++; mu.Unlock() }
	entry3.refetch = func() { mu.Lock(); predCount3++; mu.Unlock() }

	pred := func(k any) bool {
		arr, ok := k.([2]string)
		return ok && (arr[1] == "list")
	}

	client.InvalidateQueries(pred)
	time.Sleep(10 * time.Millisecond)

	mu.Lock()
	p1, p2, p3 := predCount1, predCount2, predCount3
	mu.Unlock()

	if p1 != 1 || p3 != 1 {
		t.Errorf("expected entry1 and entry3 (list keys) to be refetched once, got p1=%d, p3=%d", p1, p3)
	}
	if p2 != 0 {
		t.Errorf("expected entry2 (detail key) to not be refetched, got %d", p2)
	}
}

func TestInvalidateQueries_SequencesActiveFetch(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	client := NewClient()

	var fetchStarted = make(chan struct{}, 5)
	var fetchCount counter

	fetcher := func(ctx context.Context, key string) (string, error) {
		currentCount := fetchCount.inc()
		fetchStarted <- struct{}{}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(15 * time.Millisecond):
			return fmt.Sprintf("val_%d", currentCount), nil
		}
	}

	var result capture[Result[string]]
	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		res := Use("test_cancel_key", fetcher)
		result.set(res)
		return kitex.Box(kitex.BoxProps{}, kitex.Text(res.Data))
	})

	// Mount initially
	kitex.Render(Provider(ProviderProps{Client: client}, app()), container)

	// Wait for the first fetch to start in background
	<-fetchStarted

	// Call InvalidateQueries while the first fetch is in progress
	client.InvalidateQueries("test_cancel_key")

	// Wait for the second fetch to start (starts after the first fetch finishes)
	<-fetchStarted

	// Wait for the second fetch to land in the rendered result
	if !waitFor(t, func() bool { return result.get().Data == "val_2" }) {
		t.Errorf("expected final data to be 'val_2' from the second fetch, got %q", result.get().Data)
	}

	if count := fetchCount.get(); count != 2 {
		t.Fatalf("expected fetch to be triggered exactly 2 times, got %d", count)
	}
}

type singleSlotScheduler struct {
	sem        chan struct{}
	mu         sync.Mutex
	calls      int
	microtasks []func()
}

func newSingleSlotScheduler() *singleSlotScheduler {
	return &singleSlotScheduler{sem: make(chan struct{}, 1)}
}

func (s *singleSlotScheduler) RunBackground(task func(ctx context.Context)) {
	s.mu.Lock()
	s.calls++
	s.mu.Unlock()
	go func() {
		s.sem <- struct{}{}
		defer func() { <-s.sem }()
		task(context.Background())
	}()
}

func (s *singleSlotScheduler) Spawn(task func(ctx context.Context)) {
	go task(context.Background())
}

func (s *singleSlotScheduler) QueueMicrotask(task func()) {
	s.mu.Lock()
	s.microtasks = append(s.microtasks, task)
	s.mu.Unlock()
}

func (s *singleSlotScheduler) QueueMacrotask(task func()) {
	s.QueueMicrotask(task)
}

func (s *singleSlotScheduler) Flush() {
	for {
		s.mu.Lock()
		if len(s.microtasks) == 0 {
			s.mu.Unlock()
			return
		}
		tasks := s.microtasks
		s.microtasks = nil
		s.mu.Unlock()
		for _, task := range tasks {
			task()
		}
	}
}

func TestUse_SingleWorkerSlot_NoDeadlock(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	sched := newSingleSlotScheduler()
	promise.SetScheduler(sched)
	defer promise.ClearSchedulerIf(sched)

	client := NewClient()
	defer client.Close()

	var result capture[Result[string]]
	app := kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
		res := Use("single_slot_key", func(ctx context.Context, key string) (string, error) {
			return "ok:" + key, nil
		})
		result.set(res)
		return kitex.Box(kitex.BoxProps{}, kitex.Text(res.Data))
	})

	kitex.Render(Provider(ProviderProps{Client: client}, app()), container)

	if !waitFor(t, func() bool {
		sched.Flush()
		return result.get().Data == "ok:single_slot_key"
	}) {
		t.Fatalf("expected query to resolve with single worker slot, got %+v", result.get())
	}

	sched.mu.Lock()
	bgCalls := sched.calls
	sched.mu.Unlock()
	if bgCalls != 1 {
		t.Fatalf("expected exactly 1 worker-pool RunBackground call, got %d", bgCalls)
	}
}

func TestSetGetUpdateQueryData(t *testing.T) {
	t.Run("GetQueryData missing, present, wrong type, and nil/closed client", func(t *testing.T) {
		if got, ok := GetQueryData[string, int](nil, "k"); ok || got != 0 {
			t.Fatalf("expected (0, false) for nil client, got (%d, %v)", got, ok)
		}

		client := NewClient()
		t.Cleanup(client.Close)

		if got, ok := GetQueryData[string, string](client, "missing"); ok || got != "" {
			t.Fatalf("expected (\"\", false) for missing key, got (%q, %v)", got, ok)
		}
		client.mu.Lock()
		_, created := client.cache["missing"]
		client.mu.Unlock()
		if created {
			t.Fatal("GetQueryData must not create a cache entry for missing key")
		}

		SetQueryData(client, "typed_key", "hello")
		if got, ok := GetQueryData[string, string](client, "typed_key"); !ok || got != "hello" {
			t.Fatalf("expected (\"hello\", true), got (%q, %v)", got, ok)
		}
		if got, ok := GetQueryData[string, int](client, "typed_key"); ok || got != 0 {
			t.Fatalf("expected (0, false) for mismatched type, got (%d, %v)", got, ok)
		}

		client.Close()
		if got, ok := GetQueryData[string, string](client, "typed_key"); ok || got != "" {
			t.Fatalf("expected (\"\", false) after client.Close(), got (%q, %v)", got, ok)
		}
	})

	t.Run("SetQueryData seeds before mount, updates live subscriber, and GCs unsubscribed key", func(t *testing.T) {
		doc := dom.NewDocument()
		container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
		doc.AppendChild(container)
		defer kitex.Render(nil, container)

		client := NewClient()
		client.GcTime = 20 * time.Millisecond
		t.Cleanup(client.Close)

		// Unsubscribed key gets GC'd after GcTime
		SetQueryData(client, "unsub_seed", "ephemeral")
		if got, ok := GetQueryData[string, string](client, "unsub_seed"); !ok || got != "ephemeral" {
			t.Fatalf("expected seeded value immediately, got (%q, %v)", got, ok)
		}
		if !waitFor(t, func() bool {
			_, ok := GetQueryData[string, string](client, "unsub_seed")
			return !ok
		}) {
			t.Fatal("expected unsubscribed seeded entry to be garbage collected after GcTime")
		}

		// Seed before mount
		SetQueryData(client, "seeded_mount", "initial_seed")

		var fetchCalls counter
		fetcher := func(ctx context.Context, key string) (string, error) {
			fetchCalls.inc()
			return "from_network", nil
		}

		var observed recorder[Result[string]]
		app := kitex.FC("SeededApp", func(_ kitex.NoProps) kitex.Node {
			r := Use("seeded_mount", fetcher, Options{StaleTime: time.Minute})
			observed.add(r)
			return kitex.Box(kitex.BoxProps{}, kitex.Text(r.Data))
		})

		kitex.Render(Provider(ProviderProps{Client: client}, app()), container)

		first := observed.all()[0]
		if first.Data != "initial_seed" || first.IsLoading {
			t.Fatalf("expected seeded data on first render without loading, got %+v", first)
		}
		if fetchCalls.get() != 0 {
			t.Fatalf("expected 0 fetches within StaleTime for seeded entry, got %d", fetchCalls.get())
		}

		// Live subscriber update
		SetQueryData(client, "seeded_mount", "live_override")
		if !waitFor(t, func() bool {
			vals := observed.all()
			return len(vals) > 0 && vals[len(vals)-1].Data == "live_override"
		}) {
			t.Fatalf("expected live subscriber to render 'live_override', observed=%+v", observed.all())
		}
	})

	t.Run("SetQueryData coalesces burst notifications under scheduler", func(t *testing.T) {
		sched := &testScheduler{}
		promise.SetScheduler(sched)
		defer promise.ClearSchedulerIf(sched)

		doc := dom.NewDocument()
		container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
		doc.AppendChild(container)
		defer kitex.Render(nil, container)

		client := NewClient()
		t.Cleanup(client.Close)

		SetQueryData(client, "burst_seed", 0)
		var renders counter
		var latest capture[int]
		app := kitex.FC("BurstSeedApp", func(_ kitex.NoProps) kitex.Node {
			r := Use("burst_seed", func(ctx context.Context, k string) (int, error) {
				return 0, nil
			}, Options{StaleTime: time.Minute})
			renders.inc()
			latest.set(r.Data)
			return kitex.Box(kitex.BoxProps{})
		})

		kitex.Render(Provider(ProviderProps{Client: client}, app()), container)
		rendersBefore := renders.get()

		for i := 1; i <= 100; i++ {
			SetQueryData(client, "burst_seed", i)
		}
		sched.Flush()

		if latest.get() != 100 {
			t.Fatalf("expected latest data 100, got %d", latest.get())
		}
		if delta := renders.get() - rendersBefore; delta != 1 {
			t.Fatalf("expected 100 SetQueryData calls in one tick to coalesce into 1 render, got %d renders", delta)
		}
	})

	t.Run("UpdateQueryData optimistic update and 50 concurrent atomic updates", func(t *testing.T) {
		client := NewClient()
		t.Cleanup(client.Close)

		// Update missing key -> exists == false
		UpdateQueryData(client, "counter_key", func(prev int, exists bool) int {
			if exists {
				t.Fatalf("expected exists=false on missing key, got prev=%d", prev)
			}
			return 10
		})
		if got, ok := GetQueryData[string, int](client, "counter_key"); !ok || got != 10 {
			t.Fatalf("expected (10, true), got (%d, %v)", got, ok)
		}

		// 50 concurrent goroutines atomically incrementing
		const workers = 50
		var wg sync.WaitGroup
		wg.Add(workers)
		for range workers {
			go func() {
				defer wg.Done()
				UpdateQueryData(client, "counter_key", func(prev int, exists bool) int {
					if !exists {
						t.Errorf("expected exists=true")
					}
					return prev + 1
				})
			}()
		}
		wg.Wait()

		if got, ok := GetQueryData[string, int](client, "counter_key"); !ok || got != 10+workers {
			t.Fatalf("expected atomic sum %d, got (%d, %v)", 10+workers, got, ok)
		}
	})
}

func TestCancelQueries(t *testing.T) {
	t.Run("cancels active query and active stream by exact and prefix key", func(t *testing.T) {
		doc := dom.NewDocument()
		container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
		doc.AppendChild(container)
		defer kitex.Render(nil, container)

		client := NewClient()
		t.Cleanup(client.Close)

		queryStarted := make(chan struct{})
		queryCancelled := make(chan struct{})
		streamStarted := make(chan struct{})
		streamCancelled := make(chan struct{})
		otherStarted := make(chan struct{})
		otherRelease := make(chan struct{})

		queryKey := [2]string{"agent", "query"}
		streamKey := [2]string{"agent", "stream"}
		otherKey := [2]string{"other", "query"}

		var queryRes capture[Result[string]]
		var streamRes capture[StreamResult[string]]
		var otherRes capture[Result[string]]

		app := kitex.FC("CancelApp", func(_ kitex.NoProps) kitex.Node {
			q := Use(queryKey, func(ctx context.Context, _ [2]string) (string, error) {
				close(queryStarted)
				<-ctx.Done()
				close(queryCancelled)
				return "", ctx.Err()

			})
			queryRes.set(q)

			s := UseStream(streamKey, Stream[string, string]{
				Source: func(ctx context.Context, _ string) iter.Seq2[string, error] {
					return func(yield func(string, error) bool) {
						yield("chunk1", nil)
						close(streamStarted)
						<-ctx.Done()
						close(streamCancelled)
					}
				},
			})
			streamRes.set(s)

			o := Use(otherKey, func(ctx context.Context, _ [2]string) (string, error) {
				close(otherStarted)
				select {
				case <-otherRelease:
					return "other_ok", nil
				case <-ctx.Done():
					return "", ctx.Err()
				}
			})
			otherRes.set(o)

			return kitex.Box(kitex.BoxProps{})
		})

		kitex.Render(Provider(ProviderProps{Client: client}, app()), container)

		<-queryStarted
		<-streamStarted
		<-otherStarted
		if !waitFor(t, func() bool {
			return queryRes.get().IsFetching && streamRes.get().IsFetching && streamRes.get().Data == "chunk1" && otherRes.get().IsFetching
		}) {
			t.Fatalf("expected all ops fetching before cancel; q=%+v s=%+v o=%+v", queryRes.get(), streamRes.get(), otherRes.get())
		}

		// Cancel by prefix []string{"agent"} -> cancels both queryKey and streamKey, leaves otherKey running
		client.CancelQueries([]string{"agent"})

		select {
		case <-queryCancelled:
		case <-time.After(time.Second):
			t.Fatal("expected query context to be cancelled")
		}
		select {
		case <-streamCancelled:
		case <-time.After(time.Second):
			t.Fatal("expected stream context to be cancelled")
		}

		if !waitFor(t, func() bool {
			q := queryRes.get()
			s := streamRes.get()
			return !q.IsFetching && !s.IsFetching && s.Status == "closed"
		}) {
			t.Fatalf("expected cancelled entries to stop fetching; q=%+v s=%+v", queryRes.get(), streamRes.get())
		}

		// otherKey must still complete normally
		close(otherRelease)
		if !waitFor(t, func() bool { return otherRes.get().Data == "other_ok" && !otherRes.get().IsFetching }) {
			t.Fatalf("expected unmatched query to remain active and resolve, got %+v", otherRes.get())
		}

		// Exact key cancel on a fresh active query
		exactStarted := make(chan struct{})
		exactCancelled := make(chan struct{})
		var exactRes capture[Result[string]]
		exactApp := kitex.FC("ExactCancelApp", func(_ kitex.NoProps) kitex.Node {
			r := Use("exact_cancel", func(ctx context.Context, _ string) (string, error) {
				close(exactStarted)
				<-ctx.Done()
				close(exactCancelled)
				return "", ctx.Err()

			})
			exactRes.set(r)
			return kitex.Box(kitex.BoxProps{})
		})
		kitex.Render(Provider(ProviderProps{Client: client}, exactApp()), container)
		<-exactStarted
		client.CancelQueries("exact_cancel")
		select {
		case <-exactCancelled:
		case <-time.After(time.Second):
			t.Fatal("expected exact key query to cancel")
		}
		if !waitFor(t, func() bool { return !exactRes.get().IsFetching }) {
			t.Fatalf("expected exact key IsFetching=false, got %+v", exactRes.get())
		}
	})
}

func TestRefetch_WhileFetchInFlight_QueuesFollowUp(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	client := NewClient()
	t.Cleanup(client.Close)

	fetch1Started := make(chan struct{})
	releaseFetch1 := make(chan struct{})
	fetch2Started := make(chan struct{})
	var fetchCount counter

	fetcher := func(ctx context.Context, key string) (string, error) {
		n := fetchCount.inc()
		if n == 1 {
			close(fetch1Started)
			select {
			case <-releaseFetch1:
				return "stale_val_1", nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		if n == 2 {
			close(fetch2Started)
		}
		return fmt.Sprintf("fresh_val_%d", n), nil
	}

	var result capture[Result[string]]
	app := kitex.FC("RefetchInFlightApp", func(_ kitex.NoProps) kitex.Node {
		res := Use("refetch_in_flight_key", fetcher)
		result.set(res)
		return kitex.Box(kitex.BoxProps{}, kitex.Text(res.Data))
	})

	kitex.Render(Provider(ProviderProps{Client: client}, app()), container)

	select {
	case <-fetch1Started:
	case <-time.After(time.Second):
		t.Fatal("expected initial fetch #1 to start")
	}

	if !waitFor(t, func() bool { return result.get().IsFetching && result.get().Refetch != nil }) {
		t.Fatalf("expected IsFetching=true while fetch #1 is in flight, got %+v", result.get())
	}

	// Call Refetch while fetch #1 is still in flight.
	result.get().Refetch()

	// Release fetch #1; wind should automatically trigger fetch #2.
	close(releaseFetch1)

	select {
	case <-fetch2Started:
	case <-time.After(time.Second):
		t.Fatal("expected follow-up fetch #2 to start after fetch #1 completed")
	}

	if !waitFor(t, func() bool { return result.get().Data == "fresh_val_2" && !result.get().IsFetching }) {
		t.Fatalf("expected final data to be 'fresh_val_2' with IsFetching=false, got %+v", result.get())
	}

	if count := fetchCount.get(); count != 2 {
		t.Fatalf("expected exactly 2 fetches, got %d", count)
	}
}

func TestUse_RemountAfterError_ClearsStaleErrorDuringRetry(t *testing.T) {
	doc := dom.NewDocument()
	container := kitex.Div(kitex.BoxProps{}).Instantiate(doc)[0].(dom.Element)
	doc.AppendChild(container)
	defer kitex.Render(nil, container)

	client := NewClient()
	client.GcTime = 5 * time.Minute
	t.Cleanup(client.Close)

	errInitial := errors.New("E1")
	var attempt counter
	retryStarted := make(chan struct{})
	releaseRetry := make(chan struct{})

	fetcher := func(ctx context.Context, key string) (string, error) {
		n := attempt.inc()
		if n == 1 {
			return "", errInitial
		}
		if n == 2 {
			close(retryStarted)
			select {
			case <-releaseRetry:
				return "recovered_data", nil
			case <-ctx.Done():
				return "", ctx.Err()
			}
		}
		return "unexpected", nil
	}

	var firstMountRes capture[Result[string]]
	firstMountApp := kitex.FC("FirstMountApp", func(_ kitex.NoProps) kitex.Node {
		res := Use("remount_err_key", fetcher)
		firstMountRes.set(res)
		return kitex.Box(kitex.BoxProps{})
	})

	// 1. Mount and wait for initial error E1.
	kitex.Render(Provider(ProviderProps{Client: client}, firstMountApp()), container)
	if !waitFor(t, func() bool {
		r := firstMountRes.get()
		return r.IsError && errors.Is(r.Error, errInitial) && !r.IsFetching
	}) {
		t.Fatalf("expected initial mount to fail with E1, got %+v", firstMountRes.get())
	}

	// 2. Unmount within GcTime.
	kitex.Render(nil, container)

	// 3. Remount with a UseEffect watching res.Error and recording every non-nil error.
	var remountObserved recorder[Result[string]]
	var effectErrors recorder[error]
	remountApp := kitex.FC("RemountApp", func(_ kitex.NoProps) kitex.Node {
		res := Use("remount_err_key", fetcher)
		remountObserved.add(res)
		kitex.UseEffect(func() {
			if res.Error != nil {
				effectErrors.add(res.Error)
			}
		}, res.Error)
		return kitex.Box(kitex.BoxProps{}, kitex.Text(res.Data))
	})

	kitex.Render(Provider(ProviderProps{Client: client}, remountApp()), container)

	// Wait for retry fetch #2 to be in flight.
	select {
	case <-retryStarted:
	case <-time.After(time.Second):
		t.Fatal("expected retry fetch to start on remount")
	}

	if !waitFor(t, func() bool {
		all := remountObserved.all()
		return len(all) > 0 && all[len(all)-1].IsFetching
	}) {
		t.Fatalf("expected remounted component to observe IsFetching=true, observed=%+v", remountObserved.all())
	}

	// Verify no render pass on remount while retrying observed stale error E1.
	for i, r := range remountObserved.all() {
		if r.Error != nil || r.IsError {
			t.Fatalf("render %d on remount observed stale error: %+v", i, r)
		}
	}
	if errs := effectErrors.all(); len(errs) != 0 {
		t.Fatalf("expected UseEffect on remount not to observe stale errors, got %v", errs)
	}

	// 4. Allow retry fetch #2 to succeed.
	close(releaseRetry)

	if !waitFor(t, func() bool {
		all := remountObserved.all()
		return len(all) > 0 && all[len(all)-1].Data == "recovered_data" && !all[len(all)-1].IsFetching
	}) {
		t.Fatalf("expected remounted component to recover with 'recovered_data', observed=%+v", remountObserved.all())
	}

	if errs := effectErrors.all(); len(errs) != 0 {
		t.Fatalf("expected no errors recorded by UseEffect after recovery, got %v", errs)
	}
}
