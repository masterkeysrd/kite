# `platform/clipboard`

Optional OS-native [`clipboard.Provider`](../../core/clipboard/provider.go) for Kite: the raw system clipboard with no W3C logic. The clipboard holds one item, and an item carries one piece of content in several formats (`text/plain`, `text/html`, `image/png`, `image/jpeg`, `image/gif`, `image/webp`, `image/tiff`, and `text/uri-list`).

The package is port-neutral. On the GFX port, the app shares one provider (`AppConfig.Clipboard` nil installs `clipboard.New()`), and each window wraps it in its own W3C `clipboard.Clipboard`. On the Terminal port, Kite uses terminal OSC 52 via [`runtime.ClipboardProxy`](../../internal/term/runtime/terminal.go) by default, which is SSH-safe but limited to `text/plain`. Local terminal applications that need rich clipboard formats (such as pasted images or HTML) can use `term.WithClipboard(clipboard.New())` when constructing the app.

## Examples

- [`examples/term/clipboard`](../../examples/term/clipboard/): copy and paste in the terminal (`go run ./examples/term/clipboard`).
- [`examples/gfx/capabilities`](../../examples/gfx/capabilities/): desktop capabilities, including the clipboard (`go run ./examples/gfx/capabilities`).

See also the [clipboard guide](../../docs/platforms/clipboard.md).

## How It Works with Kite's Paste Pipeline

1. **`KeyDown` cancellation:** On the Terminal port, calling `PreventDefault()` on a `Ctrl+V` / `Cmd+V` `KeyDown` event aborts `EventPaste`.
2. **Formats first, data on request:** Before dispatching `EventPaste` to the focused element, the host snapshots the clipboard's formats once and loads `text/plain` when the paste does not already carry text. A paste that arrives with content, such as a terminal bracketed paste, keeps it. No other format is read until a listener calls `ce.Read(mime)`.
3. **Cancelable default action:** `<input>` and `<textarea>` insert `ce.Text()` as a post-dispatch default action only when `!ce.DefaultPrevented()`.

## Platform Support

| OS | Mechanism | Supported Formats |
|---|---|---|
| **macOS** | `NSPasteboard` via pure-Go AppKit bindings (`purego`) | `text/plain`, `text/html`, `image/png` (including `public.tiff` → PNG transcoding), `image/jpeg`, `image/gif`, `image/webp`, `image/tiff`, `text/uri-list` |
| **Linux (Wayland)** | `wl-paste` / `wl-copy` | All MIME types reported by `wl-paste --list-types` |
| **Linux (X11)** | `xclip` (or `xsel` for plain text) | All MIME types reported by `xclip -t TARGETS` |
| **Windows** | Pure-Go Win32 bindings (`user32.dll` / `kernel32.dll`) | `text/plain`, `text/html`, `image/png`, `text/uri-list` (read only) |
| **Browser (js/wasm)** | `navigator.clipboard`; `ClipboardItem` and `Blob` for rich data | `text/plain` via text APIs; additional MIME types (such as `image/png`) depend on browser support |

Browsers normally require a secure context (HTTPS or localhost) and may require a user gesture or permission. Permission rejections propagate through the returned promise. If only `readText` is available, `ListFormats` reports `text/plain`.

Other platforms compile cleanly and return `clipboard.ErrUnsupported`.

The table lists what can be read. A write replaces the clipboard with one item:

| OS | Formats a write keeps |
|---|---|
| **macOS** | Every supported format of the item |
| **Windows** | `text/plain`, `text/html` and `image/png` |
| **Browser (js/wasm)** | Every format the browser's `ClipboardItem` accepts |
| **Linux** | One format: `text/plain` when the item has it, otherwise the first by sorted MIME type (`xsel` writes plain text only) |

A terminal over OSC 52 keeps `text/plain` only.

## Direct API

`SystemProvider` (returned by `New`) implements `clipboard.Provider`, the machinery behind `term.ClipboardProvider` and `gfx.ClipboardProvider`:

- `ChangeCount() uint64` is the native counter (`NSPasteboard.changeCount` on macOS, `GetClipboardSequenceNumber` on Windows) or a counter of this process's writes elsewhere. It reads no payload.
- `Snapshot(ctx)` lists the formats of the single system item with its change count.
- `ReadRepresentation(ctx, itemIndex, mime, isCustom)` reads one payload. Only item 0 and well-known formats exist.
- `Write(ctx, items)` replaces the clipboard with the first item; `"web "` custom formats fail with `ErrUnsupported`.
- `Clear(ctx)` empties the clipboard.

Apps use the W3C `clipboard.Clipboard` from `win.Platform().Clipboard()` (GFX) or `term.TerminalFrom(doc).Clipboard()` (terminal), which wraps the provider with `clipboard.NewHost`.
