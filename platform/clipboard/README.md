# `platform/clipboard`

Optional OS-native [`clipboard.Provider`](../../core/clipboard/provider.go) for Kite: the raw system clipboard with no W3C logic. The clipboard holds one item, and an item carries one piece of content in several formats: the well-known `text/plain`, `text/html`, `image/png`, `text/uri-list` and `image/svg+xml`, plus up to 100 `"web "` custom formats. Other MIME types are rejected with `ErrUnsupported`.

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
| **macOS** | `NSPasteboard` via pure-Go AppKit bindings (`purego`) | `text/plain` (`public.utf8-plain-text`), `text/html` (`public.html`), `image/png` (`public.png`, with `public.tiff` → PNG transcoding), `text/uri-list` (`public.file-url`), `image/svg+xml` (`public.svg-image`) |
| **Linux (Wayland)** | `wl-paste` / `wl-copy` | `text/plain`, `text/html`, `image/png`, `text/uri-list`, `image/svg+xml` from `wl-paste --list-types` |
| **Linux (X11)** | `xclip` (or `xsel` for plain text) | The same formats from `xclip -t TARGETS`; `text/plain` also from `text/plain;charset=utf-8`, `UTF8_STRING`, `STRING` |
| **Windows** | Pure-Go Win32 bindings (`user32.dll` / `kernel32.dll`) | `text/plain`, `text/html`, `image/png`, `image/svg+xml`, `text/uri-list` (read only) |
| **Browser (js/wasm)** | `navigator.clipboard`; `ClipboardItem` and `Blob` for rich data | `text/plain` via text APIs; additional MIME types (such as `image/png`) depend on browser support |

Browsers normally require a secure context (HTTPS or localhost) and may require a user gesture or permission. Permission rejections propagate through the returned promise. If only `readText` is available, `ListFormats` reports `text/plain`.

`Snapshot` in the browser calls `navigator.clipboard.read()` and keeps the returned `ClipboardItem` objects, reading only their `types`. `ReadRepresentation` then calls `getType` on those items, so no payload is fetched until it is asked for. A `Write`, `Clear` or new `Snapshot` drops the retained items.

Other platforms compile cleanly and return `clipboard.ErrUnsupported`.

The table lists what can be read. A write replaces the clipboard with one item:

| OS | Formats a write keeps |
|---|---|
| **macOS** | Every supported format of the item, in one `clearContents` |
| **Windows** | `text/plain` (bare `\n` becomes `\r\n`), `text/html`, `image/png`, `image/svg+xml` |
| **Browser (js/wasm)** | Every format the browser's `ClipboardItem` accepts |
| **Linux** | Every supported format at once when `DISPLAY` reaches an X server; otherwise one format: `text/plain` when the item has it, otherwise the first by sorted MIME type (`xsel` writes plain text only) |

A terminal over OSC 52 keeps `text/plain` only.

## `"web "` custom formats

A `"web "` custom format (`coreclip.CustomPrefix`) is stored under the Appendix A format map: a JSON object that maps each MIME essence to an indexed slot. At most 100 formats are kept; excess formats are ignored on write and on read. A map read from the OS is untrusted: malformed JSON, invalid MIME keys, slot names outside the expected pattern and slots missing from the clipboard are dropped.

| OS | Map | Slots |
|---|---|---|
| **Windows** | `Web Custom Format Map` | `Web Custom Format0` … `Web Custom Format99` |
| **macOS** | `org.w3.web-custom-format.map` | `org.w3.web-custom-format.type-0` … `type-99` |
| **Linux** | `application/web;type="custom/formatmap"` | `application/web;type="custom/format0"` … `format99"` |
| **Browser (js/wasm)** | Native `"web <mime>"` types of `ClipboardItem` | |

## Linux multi-format writes

`wl-copy` and `xclip` serve one MIME type per process, so a multi-format item is served by an in-process X11 selection owner written in pure Go. It speaks the X11 wire protocol over the local socket (`DISPLAY`, `XAUTHORITY`), claims `CLIPBOARD` and answers `TARGETS`, `TIMESTAMP`, `MULTIPLE`, every MIME target and large payloads through `INCR`. The next `Write` or `Clear` stops it, and it also stops when another client takes the selection. The owner lives only as long as the process; a single-format write still goes through the external tool, which keeps serving after the process exits. Under a pure Wayland session without XWayland, multi-format items fall back to one format through `wl-copy`.

## Direct API

`SystemProvider` (returned by `New`) implements `clipboard.Provider`, the machinery behind `term.ClipboardProvider` and `gfx.ClipboardProvider`:

- `ChangeCount() uint64` is the native counter (`NSPasteboard.changeCount` on macOS, `GetClipboardSequenceNumber` on Windows) or a counter of this process's writes elsewhere. It reads no payload.
- `Snapshot(ctx)` lists the formats of the single system item with its change count.
- `ReadRepresentation(ctx, itemIndex, mime, isCustom)` reads one payload. Only item 0 exists.
- `Write(ctx, items)` replaces the clipboard with the first item, including its `"web "` custom formats.
- `Clear(ctx)` empties the clipboard.

Apps use the W3C `clipboard.Clipboard` from `win.Platform().Clipboard()` (GFX) or `term.TerminalFrom(doc).Clipboard()` (terminal), which wraps the provider with `clipboard.NewHost`.
