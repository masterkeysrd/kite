package wind

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/core/promise"
)

type Result[T any] struct {
	Data              T
	IsLoading         bool
	IsFetching        bool
	IsError           bool
	IsPlaceholderData bool
	Error             error
	Refetch           func()
}

type Options struct {
	Enabled          Optional[bool]
	StaleTime        time.Duration
	KeepPreviousData bool
	RefetchInterval  time.Duration
	Retry            int
	RetryDelay       func(attempt int) time.Duration
}

type previousData[T any] struct {
	has  bool
	data T
}

func queryOptions(opts []Options) Options {
	if len(opts) == 0 {
		return Options{}
	}
	o := opts[0]
	o.Retry = max(0, o.Retry)
	return o
}

func defaultRetryDelay(attempt int) time.Duration {
	return min(time.Second<<min(attempt, 5), 30*time.Second)
}

func queryAttempt[K comparable, T any](
	ctx context.Context,
	key K,
	fetcher func(context.Context, K) (T, error),
) (data T, err error, panicked bool) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("wind: query panicked: %v", r)
			panicked = true
		}
	}()

	data, err = fetcher(ctx, key)
	return data, err, false
}

func scheduleQuery[K comparable, T any](
	ctx context.Context,
	key K,
	fetcher func(context.Context, K) (T, error),
	retries int,
	retryDelay func(int) time.Duration,
) *promise.Promise[T] {
	if retryDelay == nil {
		retryDelay = defaultRetryDelay
	}

	run := promise.WrapWithProps(func(execCtx context.Context, k K) (T, error) {
		var zero T
		for attempt := 0; ; attempt++ {
			data, err, panicked := queryAttempt(execCtx, k, fetcher)
			if err == nil {
				return data, nil
			}
			if panicked || attempt >= retries || execCtx.Err() != nil {
				return zero, err
			}

			if delay := max(0, retryDelay(attempt)); delay > 0 {
				timer := time.NewTimer(delay)
				select {
				case <-execCtx.Done():
					timer.Stop()
					return zero, execCtx.Err()
				case <-timer.C:
				}
			}
			if err := execCtx.Err(); err != nil {
				return zero, err
			}
		}
	})
	return run(ctx, key)
}

type queryRunner func(context.Context, func(any), func(error), func())

func newQueryRunner[K comparable, T any](
	client *Client,
	key K,
	fetcher func(context.Context, K) (T, error),
	o Options,
) queryRunner {
	return func(ctx context.Context, resolve func(any), reject func(error), done func()) {
		p := scheduleQuery(ctx, key, fetcher, o.Retry, o.RetryDelay)
		go func() {
			_, _ = p.Await(context.Background())
			client.wg.Done()
		}()
		p.Then(func(data T) {
			defer done()
			resolve(data)
		}, func(err error) {
			defer done()
			reject(err)
		})
	}
}

func PrefetchQuery[K comparable, T any](
	client *Client,
	key K,
	fetcher func(context.Context, K) (T, error),
	opts ...Options,
) {
	if client == nil || fetcher == nil {
		return
	}
	entry, closed := client.getOrCreateEntry(key)
	if closed {
		return
	}

	o := queryOptions(opts)
	runner := newQueryRunner(client, key, fetcher, o)
	client.executeFetch(entry, runner, false, &o.StaleTime)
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

	o := queryOptions(opts)
	enabled := o.Enabled.UnwrapOr(true)
	staleTime := o.StaleTime
	prevDataRef := kitex.UseRef(previousData[T]{})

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
		runner := newQueryRunner(client, key, fetcher, o)
		entry.refetch = func() {
			client.executeFetch(entry, runner, true, nil)
		}
		autoFetch = func() {
			client.executeFetch(entry, runner, false, nil)
		}
	}
	entry.mu.Unlock()

	latest := kitex.UseMemo(func() *atomic.Pointer[func()] {
		return new(atomic.Pointer[func()])
	}, key, entry)
	polling := enabled && autoFetch != nil && o.RefetchInterval > 0
	if polling {
		latest.Store(&autoFetch)
	} else {
		latest.Store(nil)
	}
	kitex.UseEffectCleanup(func() func() {
		if !polling {
			return nil
		}
		return client.startPolling(o.RefetchInterval, latest)
	}, key, entry, polling, o.RefetchInterval)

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
		stale := staleTime <= 0 || time.Since(entry.state.updatedAt) >= staleTime
		needsFetch := !entry.state.isFetching && (entry.state.status == "loading" || stale)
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
		!entry.state.isFetching && entry.state.status == "error" &&
		(staleTime <= 0 || time.Since(entry.state.updatedAt) >= staleTime) {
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
		prevDataRef.Current = previousData[T]{has: true, data: data}
	}
	placeholder := o.KeepPreviousData && !entry.state.hasData &&
		entry.state.status == "loading" && prevDataRef.Current.has
	if placeholder {
		data = prevDataRef.Current.data
	}

	refetch := entry.refetch
	if refetch == nil {
		refetch = func() {}
	}

	return Result[T]{
		Data:              data,
		IsLoading:         entry.state.status == "loading" && !placeholder,
		IsPlaceholderData: placeholder,
		IsFetching:        entry.state.isFetching,
		IsError:           entry.state.status == "error",
		Error:             entry.state.err,
		Refetch:           refetch,
	}
}

func (c *Client) startPolling(
	interval time.Duration,
	latest *atomic.Pointer[func()],
) func() {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	root := c.rootCtx
	c.wg.Add(1)
	c.mu.Unlock()

	done := make(chan struct{})
	ticker := time.NewTicker(interval)
	go func() {
		defer c.wg.Done()
		defer ticker.Stop()
		for {
			select {
			case <-done:
				return
			case <-root.Done():
				return
			case <-ticker.C:
				if fetch := latest.Load(); fetch != nil {
					(*fetch)()
				}
			}
		}
	}()
	return func() {
		ticker.Stop()
		close(done)
	}
}

func (c *Client) executeFetch(
	entry *queryEntry,
	run queryRunner,
	queueIfFetching bool,
	prefetchStaleTime *time.Duration,
) {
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
	fresh := prefetchStaleTime != nil && *prefetchStaleTime > 0 &&
		entry.state.hasData &&
		entry.state.status == "success" &&
		time.Since(entry.state.updatedAt) < *prefetchStaleTime
	orphanPoll := prefetchStaleTime == nil && !queueIfFetching &&
		len(entry.subscribers) == 0
	if entry.closed || fresh || orphanPoll {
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

	if entry.gcTimer != nil {
		entry.gcTimer.Stop()
		entry.gcTimer = nil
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

	settle := func(data any, err error) {
		entry.mu.Lock()
		if ctx.Err() != nil || entry.closed {
			entry.mu.Unlock()
			return
		}

		shouldRefetch := entry.invalidatedDuringFetch
		entry.invalidatedDuringFetch = false
		refetch := entry.refetch

		entry.state.isFetching = false
		entry.cancel = nil
		entry.state.err = err
		if err == nil {
			entry.state.data = data
			entry.state.hasData = true
			entry.state.status = "success"
			entry.state.updatedAt = time.Now()
		} else {
			entry.state.status = "error"
		}
		if shouldRefetch && refetch == nil {
			entry.state.updatedAt = time.Time{}
		}
		entry.version++
		entry.mu.Unlock()

		entry.notifySubscribers()
		if shouldRefetch && refetch != nil {
			refetch()
		}
	}
	run(ctx, func(data any) { settle(data, nil) }, func(err error) {
		settle(nil, err)
	}, func() {
		cancel()
		if prefetchStaleTime == nil {
			return
		}
		entry.mu.Lock()
		defer entry.mu.Unlock()
		if !entry.closed && !entry.state.isFetching && len(entry.subscribers) == 0 {
			c.armGCTimerLocked(entry, entry.key)
		}
	})
}
