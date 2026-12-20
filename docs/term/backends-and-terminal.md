---
title: Backends and terminal
description: Configure a terminal app, choose a backend, and access host services.
platforms: [Terminal]
---

> Looking for the GFX window and renderer? See [Windows, fonts, and services](../gfx/services.md).

`term.New(b, opts...)` takes a `backend.Backend` and returns a `*term.App`. The backend receives rendered frames and supplies raw terminal input. Use `backend/uv` for a real terminal; use `backend/headless` or the [test environment](testing.md) for deterministic headless interaction.

Choose full-screen or inline mode during backend setup, before `Start`. The app calls
`SetInline` at creation using `term.Options.Inline`. `BeginFrame()` starts a full-screen
frame and `BeginInlineFrame(size geom.CellSize)` requests an inline frame without resizing
the terminal. Neither method changes the mode or panics. Both lend a blank `backend.Surface`
until `EndFrame`. A full-screen backend ignores the inline size. On an inline backend,
`BeginFrame()` uses the last inline size, or the terminal size before the first inline request.

`backend.Buffer` implements the surface contract, including
absolute-coordinate clips, rectangle fills and row reads and writes. Clipped reads return
only the populated prefix of the destination slice.

Third-party backends should run `termtest.TestBackend` from their own test package.
Pass a factory that returns a fresh backend ready to draw, with a stable terminal size
of at least 5 columns by 3 rows. `termtest.BackendConfig{}` selects full-screen mode;
`cfg.Inline` requests inline mode. Register cleanup with `t.Cleanup`. The suite checks
blank frames, size handling, absolute and nested clips, cell operations, fills and row
transfers without committing frames.

```go
func TestBackend(t *testing.T) {
	termtest.TestBackend(t, func(t *testing.T, cfg termtest.BackendConfig) backend.Backend {
		b := mock.New(12, 6)
		b.SetInline(cfg.Inline)
		return b
	})
}
```

To run an application on a real terminal, pass the UV backend to `term.New`:

```go
b, err := uv.New()
if err != nil {
	return err
}

app := term.New(b,
	term.WithMouseMode(term.MouseModeTrack),
	term.WithClipboard(clipboard.New()),
)
```

`term.New` applies `term.AppOption` values in order. Pass `term.WithOptions` first when using a `term.Options` struct as a baseline (for example, to set `MacroTaskBudget` or `MacroTaskDuration`).

| Option (`kite`) | Purpose |
| --- | --- |
| `WithOptions(opts)` | Replace the baseline `term.Options` struct without changing mouse mode |
| `WithMouseMode(mode)` | Select mouse reporting (`MouseModeOff`, `MouseModeClick`, `MouseModeDrag`, `MouseModeTrack`) |
| `WithClipboard(cb)` | Override the default OSC 52 clipboard provider (e.g. `clipboard.New()`) |
| `WithStrictClipboard(strict)` | Apply the W3C clipboard permission policy: system focus, five seconds of user activation and sticky activation for `clipboardchange` (defaults to trusting the app) |
| `WithInline(enabled)` | Render inline at the current cursor position instead of the alternate screen |
| `WithProfiler(enabled)` | Enable phase profiling and tracing at startup |
| `WithClock(clk)` | Supply a custom `term.Clock` (defaults to `term.RealClock()`) |
| `WithWorkers(n)` | Set the background worker pool size (defaults to `engine.DefaultWorkers`) |
| `WithShutdownTimeout(d)` | Bound how long `Stop` waits for pending background jobs (defaults to 5s) |

## Custom I/O & SSH Embedding

Use one `uv.Backend` per session. `WithInput` accepts an `io.Reader` and `WithOutput` an `io.Writer`; omitted streams use standard input and output. `WithEnviron` replaces, rather than extends, the process environment. Pass an explicit slice (even an empty one) so one session cannot inherit or consume another terminal’s settings. Build it from trusted settings and the terminal hints your server accepts, not arbitrary client variables. For a remote color terminal without a local file descriptor, `CLICOLOR_FORCE=1` enables color detection from those hints.

`WithSize` sets the initial width and height in cells for non-TTY streams (or when a local TTY size cannot be queried); on a local TTY the backend queries the TTY first, falling back to `WithSize` and then 80×24. Only `NotifyResize` overrides a local TTY's size. Forward SSH window changes to `NotifyResize`; it ignores non-positive dimensions and can coalesce rapid updates. It is safe before startup or after shutdown, so the resize goroutine needs no special handshake.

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

	app := term.New(b)
	return app.Run(ctx)
}
```

For a pipe, pass its read end to `WithInput`. If a non-file reader can block indefinitely, supply an `io.ReadCloser` whose `Close` interrupts `Read`, or arrange for the read to finish before shutdown. `Restore` may close the input to unblock it; if input and output are the same SSH channel, this also ends the session. The backend does not separately close the output writer.

## Services on the document

Look up `doc.Host()` during setup or on the document loop. It returns nil for a standalone
document. With the host in hand, request or cancel a frame from any goroutine using
`RequestAnimationFrame`. Its one-shot callback runs on the document loop.

Obtain `term.TerminalFrom(doc)` on the document loop. From another goroutine use the
terminal's `Scheduler()` to queue work or `PostMacro` on the
concrete app to post a task. Register `OnStop` or `OnClose` on the app
before shutdown. With a `term.Terminal`, use `AddEventListener` for `stop` or `close`.

Use `term.TerminalFrom(doc)` rather than writing terminal escapes into standard output. Do not rely on host integration as the only way to show an important message, as terminals vary in which protocols they support.

| Method (`term.Terminal`) | Service |
| --- | --- |
| `Cursor()` | Per-frame hardware cursor control (`SetPosition`, `SetShape`, `Hide`) |
| `Clipboard()` | W3C asynchronous clipboard (`Read`, `ReadWith`, `ReadText`, `Write`, `WriteText`) that also fires `clipboardchange` |
| `ColorScheme()` | Effective terminal color scheme |
| `RequestFrame()` | Request a repaint |
| `RequestAnimationFrame(fn)` | Schedule a one-shot callback on the document loop |
| `Scheduler()` | Worker pool and main-thread queues (`RunBackground`, `Spawn`, `QueueMicrotask`, `QueueMacrotask`) |
| `SetTitle(title)` | Change the terminal window title (no-op if unsupported) |
| `Bell()` | Ring the terminal bell (no-op if unsupported) |
| `SetProgressBar(state, percentage)` | Update the terminal's native progress bar (`ProgressBarHide`, `ProgressBarNormal`, `ProgressBarError`, `ProgressBarIndeterminate`, `ProgressBarPaused`) |
| `SetProgramStatus(status)` | Report structured status via OSC 7501 (`*term.ProgramStatus`; pass `nil` to clear) |
| `SetProgramResume(resume)` | Register a restart command via OSC 7577 (`*term.ProgramResume`; pass `nil` to clear) |
| `ExecProcess(ctx, cmd)` | Suspend the backend, run an interactive subprocess, and resume rendering |
| `OnClose(fn)` / `IsClosed()` | Register a host shutdown callback and query shutdown state |

The default `Clipboard()` proxy submits `text/plain` once through the backend's
`Set` and keeps only that format. The result confirms submission, not delivery. UV
sends OSC 52, WASM stores text in memory, and the headless backend discards it. For
multi-format writes, install a [local clipboard provider](../platforms/clipboard.md).
In a Kitex component, `ui.UseClipboard()` returns this clipboard.

Bracketed paste keeps its own text and exposes it as `text/plain` in `ClipboardData()`.
A native provider can also offer `text/html`, `text/uri-list` and images, which a
`paste` listener reads from `ClipboardData()`; `Clipboard().Read()` lists them lazily.
`OnPasteCapture` or `OnPaste` can prevent insertion before the read completes.
For copy and cut the host writes the selection once, or the data a listener set when it
calls `PreventDefault()`.

## Running an interactive command

`ExecProcess` lends the terminal to a child and waits for it to exit. Call it from an event handler or a background goroutine. For example, to edit a file with an editor executable selected by the user:

```go
func edit(ctx context.Context, term term.Terminal, path string) error {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}
	return term.ExecProcess(ctx, exec.Command(editor, path))
}
```

Kite restores cooked input and the normal screen for the child, then resumes the UI and repaints it even if the command fails. Unset command streams inherit the session streams; explicit streams are preserved. Cancel `ctx` to terminate the child. Concurrent calls return `term.ErrExecBusy`. The backend must implement the optional `backend.Suspender` interface (`Suspend` and `Resume`); otherwise the call returns `term.ErrExecUnsupported`, as on the browser backend. In Kitex, obtain the terminal using the getter returned by `UseTerminal()`.

## Shutdown

Pass a cancellable context to `app.Run(ctx)` so the app can stop and restore the terminal. A frame-loop panic is logged, the terminal is restored, and the panic propagates: restoration is not error suppression. Avoid exiting the process directly from an event callback, which bypasses deferred cleanup.
