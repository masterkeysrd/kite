package wind

import (
	"context"
	"fmt"
	"time"

	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/promise"
)

type Result[T any] struct {
	Data       T
	IsLoading  bool
	IsFetching bool
	IsError    bool
	Error      error
	Refetch    func()
}

type Options struct {
	Enabled   Optional[bool]
	StaleTime time.Duration
}

type fetchDeps[K comparable] struct {
	initialized bool
	key         K
	enabled     bool
	staleTime   time.Duration
}

func schedule[P, T any](
	ctx context.Context,
	kind string,
	fn func(context.Context, P) (T, error),
	props P,
) *promise.Promise[T] {
	run := promise.WrapWithProps(func(ctx context.Context, p P) (res T, err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("wind: %s panicked: %v", kind, r)
			}
		}()

		return fn(ctx, p)
	})

	return run(ctx, props)
}

func Use[K comparable, T any](
	key K,
	fetcher func(context.Context, K) (T, error),
	opts ...Options,
) Result[T] {
	client := UseClient()
	if client == nil {
		panic("wind.Use must be used inside a wind.Provider")
	}

	enabled := true
	staleTime := time.Duration(0)
	if len(opts) > 0 {
		enabled = opts[0].Enabled.UnwrapOr(true)
		staleTime = opts[0].StaleTime
	}

	_, setTick := kitex.UseState[uint64](0)
	tick := func() {
		setTick(hookTickSeq.Add(1))
	}

	depsRef := kitex.UseRef(fetchDeps[K]{})
	willRunFetchEffect := !depsRef.Current.initialized ||
		depsRef.Current.key != key ||
		depsRef.Current.enabled != enabled ||
		depsRef.Current.staleTime != staleTime

	entry, closed := client.getOrCreateEntry(key)

	var autoFetch func()

	// Stop gcTimer if it was running
	entry.mu.Lock()
	if entry.gcTimer != nil {
		entry.gcTimer.Stop()
		entry.gcTimer = nil
	}
	if fetcher != nil && !closed && !entry.closed {
		runner := func(
			ctx context.Context,
			onResolve func(any),
			onReject func(error),
			onFinally func(),
		) bool {
			p := schedule(ctx, "query", fetcher, key)
			go func() {
				_, _ = p.Await(context.Background())
				client.wg.Done()
			}()
			p.Then(func(data T) {
				onResolve(data)
			}, onReject).Finally(onFinally)
			return true
		}
		entry.refetch = func() {
			client.executeFetch(entry, runner, true)
		}
		autoFetch = func() {
			client.executeFetch(entry, runner, false)
		}
	}
	entry.mu.Unlock()

	var renderedVersion uint64

	// Subscribe to changes
	kitex.UseLayoutEffectCleanup(func() func() {
		entry.mu.Lock()
		if entry.closed {
			entry.mu.Unlock()
			return nil
		}
		id := entry.nextSubID
		entry.nextSubID++
		entry.subscribers[id] = tick
		stale := entry.version != renderedVersion
		entry.mu.Unlock()

		if stale {
			tick()
		}

		return func() {
			entry.mu.Lock()
			delete(entry.subscribers, id)
			if len(entry.subscribers) == 0 {
				if entry.cancel != nil {
					entry.cancel()
					entry.cancel = nil
				}
				if entry.throttleTimer != nil {
					entry.throttleTimer.Stop()
					entry.throttleTimer = nil
				}
				entry.updatePending = false
				entry.invalidatedDuringFetch = false
				if entry.state.isFetching {
					entry.state.isFetching = false
					entry.version++
				}
				entry.refetch = nil

				client.armGCTimerLocked(entry, key)
			}
			entry.mu.Unlock()
		}
	}, key, entry)

	// Trigger fetch if enabled and stale/first load
	kitex.UseLayoutEffect(func() {
		depsRef.Current = fetchDeps[K]{
			initialized: true,
			key:         key,
			enabled:     enabled,
			staleTime:   staleTime,
		}
		if !enabled {
			return
		}
		entry.mu.Lock()
		if entry.closed {
			entry.mu.Unlock()
			return
		}
		needsFetch := !entry.state.isFetching && (entry.state.status == "loading" || time.Since(entry.state.updatedAt) > staleTime)
		refetch := entry.refetch
		entry.mu.Unlock()

		if needsFetch && refetch != nil && autoFetch != nil {
			autoFetch()
		}
	}, key, entry, enabled, staleTime)

	// Prepare result
	entry.mu.Lock()
	defer entry.mu.Unlock()
	if willRunFetchEffect && enabled && fetcher != nil && !closed && !entry.closed &&
		!entry.state.isFetching && entry.state.status == "error" && time.Since(entry.state.updatedAt) > staleTime {
		entry.state.err = nil
		if !entry.state.hasData {
			entry.state.status = "loading"
		} else {
			entry.state.status = "success"
		}
		entry.version++
	}
	renderedVersion = entry.version

	var data T
	if entry.state.hasData {
		if typed, ok := entry.state.data.(T); ok {
			data = typed
		}
	}

	refetch := entry.refetch
	if refetch == nil {
		refetch = func() {}
	}

	return Result[T]{
		Data:       data,
		IsLoading:  entry.state.status == "loading",
		IsFetching: entry.state.isFetching,
		IsError:    entry.state.status == "error",
		Error:      entry.state.err,
		Refetch:    refetch,
	}
}

func (c *Client) executeFetch(entry *queryEntry, run func(ctx context.Context, onResolve func(any), onReject func(error), onFinally func()) bool, queueIfFetching bool) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return
	}
	rootCtx := c.rootCtx
	if rootCtx == nil {
		rootCtx = context.Background()
	}
	c.wg.Add(1)
	c.mu.Unlock()

	entry.mu.Lock()
	if entry.closed {
		entry.mu.Unlock()
		c.wg.Done()
		return
	}
	if entry.state.isFetching {
		if queueIfFetching {
			entry.invalidatedDuringFetch = true
		}
		entry.mu.Unlock()
		c.wg.Done()
		return
	}

	entry.state.err = nil
	if !entry.state.hasData {
		entry.state.status = "loading"
	} else if entry.state.status == "error" {
		entry.state.status = "success"
	}
	entry.state.isFetching = true
	entry.version++
	ctx, cancel := context.WithCancel(rootCtx)
	entry.cancel = cancel
	entry.mu.Unlock()

	// Notify observers that fetching has started
	entry.notifySubscribers()

	started := run(ctx, func(data any) {
		entry.mu.Lock()
		if ctx.Err() != nil || entry.closed {
			entry.mu.Unlock()
			return
		}

		entry.state.isFetching = false
		entry.cancel = nil
		entry.state.data = data
		entry.state.hasData = true
		entry.state.err = nil
		entry.state.status = "success"
		entry.state.updatedAt = time.Now()
		entry.version++

		shouldRefetch := entry.invalidatedDuringFetch
		entry.invalidatedDuringFetch = false
		refetch := entry.refetch
		entry.mu.Unlock()

		entry.notifySubscribers()

		if shouldRefetch && refetch != nil {
			refetch()
		}
	}, func(err error) {
		entry.mu.Lock()
		if ctx.Err() != nil || entry.closed {
			entry.mu.Unlock()
			return
		}

		entry.state.isFetching = false
		entry.cancel = nil
		entry.state.err = err
		entry.state.status = "error"
		entry.version++

		shouldRefetch := entry.invalidatedDuringFetch
		entry.invalidatedDuringFetch = false
		refetch := entry.refetch
		entry.mu.Unlock()

		entry.notifySubscribers()

		if shouldRefetch && refetch != nil {
			refetch()
		}
	}, cancel)

	if !started {
		entry.mu.Lock()
		if entry.state.isFetching {
			entry.state.isFetching = false
			entry.cancel = nil
			entry.version++
		}
		entry.mu.Unlock()
		entry.notifySubscribers()
		cancel()
		c.wg.Done()
		return
	}
}
