# Promise Package

The `promise` package provides a Go-idiomatic, chainable async primitive for Kite applications. It replaces ad-hoc goroutines and ensures that callbacks are executed safely on the main UI thread.

## Usage

Promises are created using `promise.New`, which takes an executor function returning `(T, error)`. The executor receives a context managed by the scheduler.

```go
p := promise.New(func(ctx context.Context) (string, error) {
    // This runs in a background worker pool.
    // The ctx is automatically injected by the scheduler.
    return fetchData(ctx)
})

p.Then(func(data string) {
    // This runs on the main UI thread.
    element.SetText(data)
}, func(err error) {
    // This also runs on the main UI thread.
    log.Error(err)
})
```

## Wrapping Synchronous Functions

If you have existing synchronous functions, you can easily convert them into asynchronous functions that return a `*Promise` using the `Wrap` and `WrapWithProps` utility functions. This is especially useful for creating reusable fetchers for the `wind` package.

```go
// 1. A function that only takes a context
func fetchConfigSync(ctx context.Context) (Config, error) { /* ... */ }
var FetchConfigAsync = promise.Wrap(fetchConfigSync)

// 2. A function that takes a context and an arguments/properties struct
type UserProps struct { ID int }
func fetchUserSync(ctx context.Context, props UserProps) (User, error) { /* ... */ }
var FetchUserAsync = promise.WrapWithProps(fetchUserSync)
```

Both wrappers preserve the supplied context's values, deadline, and cancellation,
and also cancel the execution context when the scheduler shuts down. A call
canceled before execution is rejected without invoking the wrapped function.
Once execution starts, the function must honor its context (for example, by
passing it to `http.NewRequestWithContext`).

`promise.New` still supplies only the scheduler's context. Calling `Await(ctx)`
limits the wait; it does not cancel the underlying operation. Use a wrapper or
explicitly propagate your request context when operation cancellation matters.

## Thread Safety

- **Background Execution**: The executor function runs in the engine's background worker pool, preventing UI freezes during expensive operations.
- **Main-Thread Callbacks**: `.Then()`, `.Catch()`, and `.Finally()` callbacks are automatically queued as microtasks on the main thread. This makes it safe to mutate the DOM or component state directly within these callbacks.
- **State Management**: The promise state machine is internally synchronized using a `sync.Mutex`, making it safe to register callbacks from any goroutine.

## Integration

The `promise` package is automatically integrated with the Kite engine. When you mount a tree with `term.Render` or `gfx.Render` (or `CreateRoot` on either port), the scheduler is automatically wired, and any promises created thereafter will use the engine's bounded worker pool.
