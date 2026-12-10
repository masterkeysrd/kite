# 🌀 Wind

Wind is an async data fetching, caching, and state management library for Kitex inspired by React Query. It simplifies async state management (`IsLoading`, `IsFetching`, `IsError`), automates request deduping, cancels outstanding fetchers when components unmount, and provides an ergonomic mutation API with built-in query invalidation. Wind is port-neutral: queries and mutations run unchanged on the Terminal and GFX ports, and only the provider mount and the element tags differ.

## ✨ Features

- 🌀 **Declarative Queries**: Fetch async data easily inside functional components with `wind.Use`.
- 📦 **Thread-Safe Caching**: Cache query results with strict `K comparable` keys for zero-reflection map lookups.
- 🏎️ **Request Deduping**: If multiple components mount simultaneously and request the same key, only a single background request is dispatched.
- 🛑 **Automatic Unmount Cancellation**: Instantly cancels the fetcher's `context.Context` when the number of subscribing components for a key drops to zero.
- ⚡ **Cache Invalidation**: Force active queries to refetch in the background via `Client.InvalidateQueries`.
- 🪓 **Ergonomic Mutations**: Execute mutations with state tracking (`IsPending`, `Error`) and context-based invalidation callbacks.
- 🔗 **Bounded Async**: Leverages the `promise` package and the engine's background worker pool for all async operations, ensuring thread safety and main-thread callback routing.

## 🚀 Getting Started

### 1. Setup the Client Provider

Before starting the engine, mount your views inside `wind.Provider`. Keep one client for the lifetime of the app:

```go
package main

import (
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/wind"
)

// mountTerm hosts the client on the Terminal port.
func mountTerm(app *term.Engine, view kitex.Node) {
	client := wind.NewClient()
	app.OnStop(client.Close)

	term.CreateRoot(app).
        Render(wind.Provider(wind.ProviderProps{Client: client}, view))
}

// mountGFX hosts the client in a GFX window, for example from the
// gfx.Run callback.
func mountGFX(w *gfx.WindowHandle, view kitex.Node) {
	client := wind.NewClient()
	w.Engine().OnStop(client.Close)

	gfx.CreateRoot(w.Engine()).
        Render(wind.Provider(wind.ProviderProps{Client: client}, view))
}
```

### 2. Fetch Data with `wind.Use`

Use the query hook by passing a `comparable` cache key and a plain Go fetch function:

```go
type PodKey struct {
	Namespace string
	PodName   string
}

type PodInfo struct {
	Status string
	CPU    string
}

var PodViewer = kitex.FC("PodViewer", func(props PodKey) kitex.Node {
	// res holds Data, IsLoading, IsFetching, IsError, Error, and Refetch()
	res := wind.Use(props,
		func(ctx context.Context, key PodKey) (PodInfo, error) {
			return fetchPodDetails(ctx, key.Namespace, key.PodName)
		},
	)

	if res.IsLoading {
		return kitex.Text("Loading pod details...")
	}
	if res.IsError {
		return kitex.Text("Error: " + res.Error.Error())
	}

	// Only kitex is used, so this component runs on any port. Call
	// res.Refetch() from any handler to refresh manually.
	return kitex.Fragment(
		kitex.Text("Status: "+res.Data.Status),
		kitex.Text("CPU Usage: "+res.Data.CPU),
	)
})
```

### 3. Mutate and Invalidate with `wind.UseMutation`

Mutate remote data and invalidate cached queries to trigger automated background refetches:

```go
type DeletePodVariables struct {
	Namespace string
	PodName   string
}

// useDeletePod returns the mutation shared by both ports' delete buttons.
func useDeletePod() wind.MutationResult[DeletePodVariables] {
	return wind.UseMutation(
		func(ctx context.Context, vars DeletePodVariables) (string, error) {
			return apiDeletePod(ctx, vars.Namespace, vars.PodName)
		},
		wind.MutationOptions[DeletePodVariables, string]{
			OnSuccess: func(result string, vars DeletePodVariables, ctx wind.MutationContext) {
				// Invalidate the query key to auto-trigger a background refetch
				ctx.Client.InvalidateQueries(PodKey{
					Namespace: vars.Namespace,
					PodName:   vars.PodName,
				})
			},
		},
	)
}

// DeletePodButton deletes a pod from a terminal button.
var DeletePodButton = kitex.FC("DeletePodButton", func(props PodKey) kitex.Node {
	mutation := useDeletePod()

	label := "Delete Pod"
	if mutation.IsPending {
		label = "Deleting..."
	}

	remove := func() {
		mutation.Mutate(DeletePodVariables{
			Namespace: props.Namespace,
			PodName:   props.PodName,
		})
	}

	return term.Button(term.ButtonProps{OnPress: remove},
		kitex.Text(label),
	)
})
```

On GFX, the same `useDeletePod` backs a `gfx.Button`; only the tag changes:

```go
// DeletePodButton deletes a pod from a GFX button.
var DeletePodButton = kitex.FC("DeletePodButton", func(props PodKey) kitex.Node {
	mutation := useDeletePod()

	label := "Delete Pod"
	if mutation.IsPending {
		label = "Deleting..."
	}

	remove := func() {
		mutation.Mutate(DeletePodVariables{
			Namespace: props.Namespace,
			PodName:   props.PodName,
		})
	}

	return gfx.Button(gfx.ButtonProps{OnPress: remove},
		kitex.Text(label),
	)
})
```

### 4. Optimistically mark a cached pod as deleting

Use the previous value as this option's rollback. Refresh the affected namespace after either outcome:

```go
opts := wind.MutationOptions[PodKey, string]{
	OnMutate: func(k PodKey, ctx wind.MutationContext) (any, error) {
		prev, ok := wind.GetQueryData[PodKey, PodInfo](ctx.Client, k)
		if !ok {
			return nil, nil
		}
		next := prev
		next.Status = "Deleting"
		wind.SetQueryData(ctx.Client, k, next)
		return prev, nil
	},
	OnError: func(_ error, k PodKey, ctx wind.MutationContext) {
		if prev, ok := ctx.Rollback.(PodInfo); ok {
			wind.SetQueryData(ctx.Client, k, prev)
		}
	},
	OnSettled: func(_ string, _ error, k PodKey, ctx wind.MutationContext) {
		wind.InvalidateQueriesOf(ctx.Client, func(other PodKey) bool {
			return other.Namespace == k.Namespace
		})
	},
}
```

`InvalidateQueriesOf` skips other key types. For mixed keys, use `client.InvalidateQueriesWhere(func(k any) bool { return k == "pods" || k == podKey })`. Use `CancelQueriesOf` or `CancelQueriesWhere` with the same predicates to stop requests instead of refreshing them.

## 🛠 API Reference

### Caching Client & Imperative Cache Helpers

- **`NewClient() *Client`**: Instantiates a thread-safe cache store.
- **`GetQueryData[K comparable, T any](client *Client, key K) (T, bool)`**: Reads cached data for `key` if present, populated, and assignable to `T` without creating a cache entry on a miss.
- **`SetQueryData[K comparable, T any](client *Client, key K, data T)`**: Seeds or replaces cached data for `key`, arming the GC timer when unsubscribed and coalescing subscriber notifications on the main thread.
- **`UpdateQueryData[K comparable, T any](client *Client, key K, updater func(prev T, exists bool) T)`**: Atomically reads and updates cached data under the entry lock (ideal for optimistic updates and concurrent mutations) and coalesces subscriber notifications.
- **`Client.InvalidateQueries(key any)`**: Invalidates matching queries. Subscribed components immediately begin background refetches.
- **`Client.CancelQueries(key any)`**: Cancels in-flight queries and streams matching `key` (exact, prefix, or predicate), stops pending throttle timers, clears `IsFetching`, and notifies subscribers.
- **`Client.InvalidateQueriesWhere(match func(any) bool)`**: Invalidates cached entries whose keys satisfy `match`.
- **`InvalidateQueriesOf[K comparable](client *Client, match func(K) bool)`**: Invalidates matching entries, passing only keys assignable to `K` to the predicate.
- **`Client.CancelQueriesWhere(match func(any) bool)`**: Cancels in-flight queries and streams whose keys satisfy `match`.
- **`CancelQueriesOf[K comparable](client *Client, match func(K) bool)`**: Cancels matching work, passing only keys assignable to `K` to the predicate.
- **`Client.Close()`**: Idempotently cancels all active queries, streams, and client-bound mutations, stops pending GC/throttle timers, clears the cache, and waits for background work to drain.

### Options & Helpers

- **`Optional[T]` (`Some`, `None`)**: Zero-allocation wrapper used for optional configuration fields (`Options.Enabled`, `Stream.Enabled`, `Stream.Throttle`) so leaving a field unset preserves its default (`Enabled` defaults to `true`, `Throttle` defaults to `16ms`).
- **`Latest[T](_ T, next T) T`**: Convenience reducer for `Stream.Reduce` that replaces previous state with the latest event.

### Hooks

Wind runs query and mutation functions on the background scheduler. Pass the
supplied context to the underlying request: it links Wind's cancellation to
scheduler shutdown. Panics surface as errors through the normal result path.

- **`Use[K comparable, T any](key K, fetcher func(context.Context, K) (T, error), opts ...Options) Result[T]`**:
  - `Options.Enabled` (`Optional[bool]`): Defaults to `true`; set to `wind.Some(false)` to disable automatic fetching on mount.
  - `Options.StaleTime`: Max age before the cache entry is considered stale and re-fetched on mount/dependency change.
  - `Options.KeepPreviousData`: Show the previous key's data while a new key loads. `IsPlaceholderData` distinguishes that value; `IsLoading` is false. An error on the new key ends the placeholder.
  - `Options.RefetchInterval`: A positive interval polls while enabled and mounted. Busy ticks are skipped. Closing the client stops polling.
  - `Options.Retry`: Additional attempts after returned errors (default zero); panics are never retried. `RetryDelay(attempt)` overrides the cancellable exponential delay (1 second up to 30 seconds). Attempts start at zero; nonpositive delays retry immediately.
- **`PrefetchQuery(client, key, fetcher, opts...)`**: Warm missing or stale data without mounting a hook. Shares in-flight work with `Use`, honors `StaleTime` and retry settings, and expires unused entries after `GcTime`. Pass a positive `StaleTime` to `Use` to reuse fresh data without a background refresh.
- **`UseStream[K comparable, E, S any](key K, spec Stream[E, S]) StreamResult[S]`**:
  - Subscribes to a declarative streaming query via `promise.Spawn` (scheduler-managed lifecycle outside the bounded worker pool) and exposes `Status` (`"connecting"`, `"open"`, `"closed"`, `"error"`). Stopping the engine scheduler or calling `Client.Close()` cancels active streams.
  - `Stream[E, S].Initial`: Seeds state `S` before the first `Fetch` or `Source` emission.
  - `Stream[E, S].Fetch`: Optional snapshot loader executed on connect/reconnect before `Source` opens. If `Fetch` fails, `Source` is not invoked.
  - `Stream[E, S].Source`: State-aware `func(ctx context.Context, state S) iter.Seq2[E, error]` stream producer receiving the current state (seeded from `Initial`, cached `RefetchAppend` state, or `Fetch`) so cursors like `LastEventID` can be forwarded across reconnects.
  - `Stream[E, S].Reduce`: Folds every yielded event `E` into accumulated state `S` synchronously so throttled UI updates never drop events (when `nil` and `E` is assignable to `S`, events replace state directly).
  - `Stream[E, S].Enabled` (`Optional[bool]`): Defaults to `true`; toggling `Some(true)` -> `Some(false)` cancels when no other enabled consumer remains, and `Some(false)` -> `Some(true)` reconnects.
  - `Stream[E, S].Throttle` (`Optional[time.Duration]`): Defaults to `16ms`; values `<= 0` disable timer throttling and coalesce via microtasks.
  - `Stream[E, S].RefetchMode`: `RefetchReplace` (default, keeps cached data visible until first event), `RefetchReset` (resets to `Initial` immediately), or `RefetchAppend` (folds onto existing cached data).
- **`UseMutation[V, R any](mutationFn func(context.Context, V) (R, error), opts ...MutationOptions[V, R]) MutationResult[V]`**:
  - State fields: `IsPending`, `IsError`, `Error`.
  - `Mutate(vars V)`: Triggers mutation function.
  - `OnMutate(variables V, ctx MutationContext) (rollback any, err error)`: Runs synchronously before scheduling `mutationFn`, for example to apply an optimistic update. Returning an error skips the mutation and any remaining options.
  - `MutationContext.Rollback`: The value returned by the same option's `OnMutate`, passed to its later callbacks. Use it in `OnError` to undo an optimistic update; Wind does not roll back automatically.
  - `OnSuccess(result R, variables V, ctx MutationContext)`: Fires when `mutationFn` succeeds.
  - `OnError(err error, variables V, ctx MutationContext)`: Fires when `mutationFn` returns an error or panics, or when `OnMutate` aborts with an error. Panics recovered from `mutationFn` are reported as errors.
  - `OnSettled(result R, err error, variables V, ctx MutationContext)`: Runs after the same option's `OnSuccess` or `OnError`, including on preparation errors for options up to and including the one that aborted.
  - Unmounting cancels all outstanding mutation contexts and suppresses later
    callbacks. This is cooperative cancellation, not a rollback of server-side
    changes. A retained `Mutate` function does not start work after unmount.
