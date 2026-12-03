// Package wind implements an asynchronous data fetching and caching library for Kitex applications,
// inspired by React Query.
//
// It provides automated cache management, request deduping, background updates, and cache
// invalidation.
//
// # Cache Architecture
//
// Cache state is managed by the Client. The Client maintains a thread-safe map of query keys.
// When a component initiates a query using Use, it retrieves the client instance from the
// context Provider. If the query does not exist in the cache, or is considered stale, the scheduler
// runs the fetcher on a background worker. Callers can also read, seed, and atomically update
// cached values imperatively via GetQueryData, SetQueryData, and UpdateQueryData, or cancel
// in-flight queries and streams via Client.CancelQueries. Call Client.Close on shutdown to cancel
// active queries and streams, stop pending timers, and wait for background goroutines to finish.
//
// PrefetchQuery warms a missing or stale key without subscribing. Use joins
// an in-flight prefetch or reads its result immediately. StaleTime determines
// freshness; unused prefetched entries expire after Client.GcTime.
//
// KeepPreviousData displays the last real result while a new key loads.
// IsPlaceholderData identifies it; errors are never hidden by a placeholder.
// RefetchInterval polls enabled, mounted hooks without queuing busy ticks.
// Retry counts additional attempts on errors, not panics. RetryDelay receives
// a zero-based retry index; the default backoff doubles from 1s up to 30s.
// Cancellation interrupts backoff, and Client.Close also stops polling.
//
// # Streaming & Accumulation
//
// UseStream subscribes to declarative streams configured by Stream[E, S] on dedicated goroutines
// outside the bounded promise worker pool so long-lived streams never starve short-lived queries.
// A Stream can optionally load an initial snapshot via Fetch before opening a state-aware Source
// iter.Seq2[E, error] iterator (which receives the current state so cursors such as LastEventID can
// be forwarded across connects and reconnects). Incoming events are folded into state S via Reduce
// (or Latest when replacing state directly) before UI notification throttling, ensuring rapid event
// bursts are never dropped. Stream supports Optional[bool] Enabled, Optional[time.Duration] Throttle,
// and RefetchMode (RefetchReplace, RefetchReset, RefetchAppend).
//
// # Request Deduping
//
// If multiple components mount simultaneously with the exact same cache key, they subscribe to
// the same cache entry. Only a single fetcher goroutine is fired. Once the fetch completes,
// all subscribed components are notified and re-render with the fetched data.
//
// # Comparable Keys
//
// The Use hook enforces a comparable constraint on cache keys (K comparable). This enables
// zero-reflection, fast O(1) map lookups, while internally storing keys under type-erased "any"
// values in the Client.
//
// # Mutations and Invalidation
//
// OnMutate runs synchronously before the request. Its return value is private
// to that option and mutation call. OnSettled follows OnSuccess or OnError.
// For example, optimistically rename a cached title and refresh list views:
//
//	opts := wind.MutationOptions[string, int]{
//		OnMutate: func(v string, ctx wind.MutationContext) (any, error) {
//			old, ok := wind.GetQueryData[string, string](ctx.Client, "title")
//			if ok {
//				wind.SetQueryData(ctx.Client, "title", v)
//				return old, nil
//			}
//			return nil, nil
//		},
//		OnError: func(_ error, _ string, ctx wind.MutationContext) {
//			if old, ok := ctx.Rollback.(string); ok {
//				wind.SetQueryData(ctx.Client, "title", old)
//			}
//		},
//		OnSettled: func(_ int, _ error, _ string, ctx wind.MutationContext) {
//			wind.InvalidateQueriesOf(ctx.Client, func(k ListKey) bool {
//				return k.Filter == "open"
//			})
//		},
//	}
//
// For mixed key types, use Client.InvalidateQueriesWhere with a func(any) bool.
// Both predicate forms run outside the cache lock and may read cached data.
//
// Unmounting cancels the contexts of outstanding mutations and suppresses later
// callbacks. Use and UseMutation take plain func(context.Context, K) (T, error)
// functions. Wind runs them on the background scheduler and links their context
// to scheduler shutdown. Pass that context to the underlying request.
package wind
