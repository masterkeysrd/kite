---
title: Backends and terminal
description: Configure an engine, choose a backend, and access host services.
---

# Connect to a terminal

`kite.New(b, opts...)` takes a `backend.Backend` and returns an engine. The backend receives frames and supplies input. Use `backend/uv` for a real terminal; use `backend/mock` or the [test environment](../tooling/testing.md) for deterministic headless interaction.

```go
b, err := uv.New()
if err != nil {
    return err
}

app := kite.New(b,
    kite.WithMouseMode(kite.MouseModeTrack),
    kite.WithClipboard(clipboard.New()),
)
```

Options apply in order. Pass `WithOptions` first when using an options struct as a baseline. Use `WithInline` instead of the alternate screen, `WithProfiler` for startup profiling, `WithClock` for a custom clock, and `WithWorkers` and `WithShutdownTimeout` to bound background work and shutdown.

## Services on the document

Use `doc.Terminal()` rather than writing terminal escapes into standard output. `Cursor()` controls the hardware cursor, `Clipboard()` transfers data, `Window()` exposes window information, and `Scheduler()` provides scheduled work. Call `SetTitle(title)` or `Bell()` for simple notifications. `SetProgressBar(state, percentage)`, `SetProgramStatus(status)`, and `SetProgramResume(resume)` publish richer state on supporting terminals. Do not rely on host integration as the only way to show an important message.

## Shutdown

Pass a cancellable context to `app.Run(ctx)` so the engine can stop and restore the terminal. A frame-loop panic is logged, the terminal is restored, and the panic propagates: restoration is not error suppression. Avoid exiting the process directly from an event callback, which bypasses deferred cleanup.
