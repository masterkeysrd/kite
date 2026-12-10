# trail

`trail` is terminal-only by design: an Ink-like inline CLI framework for the Terminal port (`term`), built on [Kite](https://github.com/masterkeysrd/kite), its rendering `engine`, and the `kitex` reactive Virtual DOM framework.

<p align="center">
  <img width="960" height="540" alt="trail_demo" src="https://github.com/user-attachments/assets/2adc3681-c760-4707-84b4-896a47b298fe" />
</p>

```go
func main() {
	inst, err := trail.Render(context.Background(), App())
	if err != nil {
		panic(err)
	}
	if err := inst.WaitUntilExit(); err != nil {
		panic(err)
	}
}
```

## Features

- **Inline execution**: runs in the normal terminal scrollback without taking over the screen or entering an alternate screen buffer.
- **Dynamic content height**: the active viewport always matches the rendered content height.
- **Contiguous inline output**: starts at the current cursor and keeps the active frame right after `Static` output. Growth scrolls when needed; shrinking clears the freed rows below the frame. `Clear()` repaints from row 0.
- **`Static` output**: permanently write completed logs, tasks and items above the live frame into native scrollback.
- **Ink-compatible mental model**: lifecycle controls (`Render`, `WaitUntilExit`, `Rerender`, `Unmount`, `Clear`), hooks (`UseApp`, `UseInput`, `UseFocus`, `UseFocusManager`, `UseStdout`, `UseStderr`) and primitives (`Static`, `Newline`, `Spacer`, `Transform`).
- **Log interception**: `WithInterceptLog(true)` or `inst.LogWriter()` routes `log` and `slog` output into scrollback above the active frame.
- **Full `kitex` interoperability**: components, state, effects, timers and refs work as on any port.

## Instance lifecycle

`trail.Render` returns an `*Instance`:

- **`inst.WaitUntilExit() error`**: blocks until the app exits and returns the recorded exit error.
- **`inst.Rerender(newApp kitex.Node)`**: replaces the root component tree.
- **`inst.Clear()` / `app.Clear()`**: clears the terminal and scrollback and repaints from row 0 without resetting component state.
- **`inst.Unmount()`**: runs all effect cleanups and halts the engine.
- **`inst.LogWriter() io.Writer`**: writes log messages into scrollback above the live frame.

## Examples

- [`examples/term/trail`](../examples/term/trail/): an inline CLI with `Static` output, input and focus (`go run ./examples/term/trail`).

Features without a dedicated example yet: `UseStdout` / `UseStderr`, `MeasureElement` and `Transform`.

## Learn more

- [Trail guide](../docs/term/trail.md)
- [Terminal backends](../docs/term/backends-and-terminal.md)
- [Kitex components](../docs/kitex/components.md)
