---
title: Backends and terminal
description: Configure an engine, choose a backend, and access host services.
---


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

## Custom I/O & SSH Embedding

Use one `uv.Backend` per session. `WithInput` accepts an `io.Reader` and `WithOutput` an `io.Writer`; omitted streams use standard input and output. `WithEnviron` replaces, rather than extends, the process environment. Pass an explicit slice (even an empty one) so one session cannot inherit or consume another terminal’s settings. Build it from trusted settings and the terminal hints your server accepts, not arbitrary client variables. For a remote color terminal without a local file descriptor, `CLICOLOR_FORCE=1` enables color detection from those hints.

`WithSize` sets the initial width and height in cells. Without it the backend queries a local TTY, or uses 80×24 for non-TTY streams. Forward SSH window changes to `NotifyResize`; it ignores non-positive dimensions and can coalesce rapid updates. It is safe before startup or after shutdown, so the resize goroutine needs no special handshake.

For example, in a Wish handler using `github.com/charmbracelet/ssh`:

```go
func runSession(s ssh.Session) error {
    pty, windows, ok := s.Pty()
    if !ok {
        return fmt.Errorf("this application requires a PTY")
    }

    b, err := uv.New(
        uv.WithInput(s),
        uv.WithOutput(s),
        uv.WithEnviron([]string{"TERM=" + pty.Term, "CLICOLOR_FORCE=1"}),
        uv.WithSize(pty.Window.Width, pty.Window.Height),
    )
    if err != nil {
        return err
    }

    ctx, cancel := context.WithCancel(s.Context())
    defer cancel()
    go func() {
        for {
            select {
            case <-ctx.Done():
                return
            case win, ok := <-windows:
                if !ok {
                    return
                }
                b.NotifyResize(win.Width, win.Height)
            }
        }
    }()

    app := kite.New(b)
    return app.Run(ctx)
}
```

For a pipe, pass its read end to `WithInput`. If a non-file reader can block indefinitely, supply an `io.ReadCloser` whose `Close` interrupts `Read`, or arrange for the read to finish before shutdown. `Restore` may close the input to unblock it; if input and output are the same SSH channel, this also ends the session. The backend does not separately close the output writer.

## Services on the document

Use `doc.Terminal()` rather than writing terminal escapes into standard output. `Cursor()` controls the hardware cursor, `Clipboard()` transfers data, `Window()` exposes window information, and `Scheduler()` provides scheduled work. Call `SetTitle(title)` or `Bell()` for simple notifications. `SetProgressBar(state, percentage)`, `SetProgramStatus(status)`, and `SetProgramResume(resume)` publish richer state on supporting terminals. Do not rely on host integration as the only way to show an important message.

## Running an interactive command

`ExecProcess` lends the terminal to a child and waits for it to exit. Call it from an event handler or a background goroutine. For example, to edit a file with an editor executable selected by the user:

```go
func edit(ctx context.Context, term terminal.Terminal, path string) error {
    editor := os.Getenv("EDITOR")
    if editor == "" {
        editor = "vi"
    }
    return term.ExecProcess(ctx, exec.Command(editor, path))
}
```

Kite restores cooked input and the normal screen for the child, then resumes the UI and repaints it even if the command fails. Unset command streams inherit the session streams; explicit streams are preserved. Cancel `ctx` to terminate the child. Concurrent calls return `engine.ErrExecBusy`. The backend must implement the optional `backend.Suspender` interface (`Suspend` and `Resume`); otherwise the call returns `engine.ErrExecUnsupported`, as on the browser backend. In Kitex, obtain the terminal using the getter returned by `UseTerminal()`.

## Shutdown

Pass a cancellable context to `app.Run(ctx)` so the engine can stop and restore the terminal. A frame-loop panic is logged, the terminal is restored, and the panic propagates: restoration is not error suppression. Avoid exiting the process directly from an event callback, which bypasses deferred cleanup.
