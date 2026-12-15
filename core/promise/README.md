# Promises

`promise.New(ctx, executor)` runs work in the background. `Then`, `Catch` and `Finally`
run on the creator's loop, or inline when the context has no loop. `promise.None` represents
success without a value. `Wrap` and `WrapWithProps` convert synchronous operations into
context-aware promise factories.

```go
refresh := kitex.UseAsync(func(ctx context.Context) {
    data, err := promise.New(ctx, fetchData).Await(ctx)
    if err == nil {
        setData(data)
    }
})
```

`Await(ctx)` blocks the calling goroutine until completion or cancellation. Cancelling
one wait does not cancel a separately created operation. A loop task context returns
`promise.ErrAwaitOnLoop` immediately, even for a completed result.

Use `promise.Go(ctx, worker)` for a dedicated goroutine outside the bounded pool. Its
`*promise.Promise[promise.None]` reports the worker's error. A stopped loop rejects the
request. `Go` and `New` keep caller values, cancellation and callback affinity. For a
callback or event, `p, complete := promise.Deferred[T](ctx)` gives you a promise and a
completion function; the first `complete(value, err)` wins.

See [Windows and platform services](../../docs/gfx/services.md) and the
[Wind guide](../../docs/ecosystem/wind.md).
