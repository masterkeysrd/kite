---
title: "Wind: own the lifetime of async data"
---

Use `extras/wind` for three different jobs: **query** a snapshot, **stream** a changing value, or **mutate** a resource on demand. Give each distinct resource and result type its own comparable key. A struct containing a workspace ID and task ID makes a useful detail key.

## Mount a cache and load a snapshot

```go
client := wind.NewClient()
app.OnStop(client.Close)
root.Render(wind.Provider(wind.ProviderProps{Client: client}, view))
```

Inside a component, adapt a function such as `load(ctx context.Context, key string) ([]string, error)` with the `promise` package. The same client and key identify the shared cache entry.

```go
q := wind.Use("titles", promise.WrapWithProps(load), wind.Options{
    StaleTime: time.Minute,
    Enabled:   wind.Some(true),
})
if q.IsError { return kitex.Text(q.Error.Error()) }
if q.IsLoading { return kitex.Text("Loading…") }
return kitex.Textf("%d titles", len(q.Data))
```

`IsFetching` also covers background refreshes: keep showing cached data while refreshing. Call `q.Refetch()` to retry. For optional fields, unset `Optional[T]` means use the default; `wind.Some(false)` disables the query explicitly. `Get()` on an optional returns both the value and whether it was set.

## Connect a stream

Suppose `watch` has signature `func(context.Context, int) iter.Seq2[int, error]` and emits a complete count each time it changes:

```go
counts := wind.UseStream("counts", wind.Stream[int, int]{
    Initial:     0,
    Source:      watch,
    Reduce:      wind.Latest[int],
    RefetchMode: wind.RefetchReplace,
})
```

`Stream[E, S]` folds events of type `E` into state `S`. Use `Latest` for snapshots; for deltas, write a reducer instead. Optional `Fetch` loads a snapshot before `Source` starts. The source receives the starting state so it can resume from a cursor. Honor context cancellation and stop when the iterator consumer returns false.

| Reconnect mode | What happens to the previous result? |
| --- | --- |
| `RefetchReplace` (default) | Keep it visible until new data replaces it; reduction starts fresh. |
| `RefetchReset` | Reset to `Initial` immediately and show loading again. |
| `RefetchAppend` | Reduce onto the cached state when available. Use a cursor to avoid replaying duplicates. |

## Write, then refresh readers

For `save(ctx context.Context, title string) (int, error)`, use a mutation rather than treating a button press as a new query key:

```go
m := wind.UseMutation(promise.WrapWithProps(save),
    wind.MutationOptions[string, int]{
        OnSuccess: func(_ int, _ string, ctx wind.MutationContext) {
            ctx.Client.InvalidateQueries("titles")
        },
    },
)
return kitex.Button(kitex.ButtonProps{
    Disabled: m.IsPending,
    OnPress:  func() { m.Mutate("Review notes") },
}, kitex.Text("Save"))
```

Read `m.Error` when `m.IsError`. Unmounting cancels the mutation context and suppresses subsequent callbacks; your write function must honor the context.

## Work with the cache outside render

```go
wind.SetQueryData(client, "total", 3)
wind.UpdateQueryData(client, "total", func(prev int, exists bool) int {
    return prev + 1
})
n, found := wind.GetQueryData[string, int](client, "total")
```

A read miss doesn't create an entry. The updater runs under the entry lock: return the new value instead of calling back into the same entry. Use `client.CancelQueries(key)` to stop matching in-flight reads or streams without destroying the client. `client.Close()` cancels work, clears the cache, and drains it; use it at shutdown, not on every render.

To inspect active entries, register `winddt.Register(insp, client)` from `extras/wind/winddt` with the [DevTools inspector](../tooling/devtools.md). [Try async loading in the Task Manager tutorial →](../../website/src/content/docs/learn/tutorial-task-manager.mdx#step-5-load-async-data-with-wind)
