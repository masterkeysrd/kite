# `platform/clipboard`

Optional OS-native [`clipboard.Clipboard`](../../core/clipboard/clipboard.go) provider for Kite. The clipboard holds one item, and an item carries one piece of content in several formats (`text/plain`, `text/html`, `image/png`, `image/jpeg`, `image/gif`, `image/webp`, `image/tiff`, and `text/uri-list`).

The package is port-neutral. On the GFX port, windows and panels use this provider by default (`AppConfig.Clipboard` nil installs the operating system's clipboard), and `AppConfig.Clipboard` replaces it for every surface. On the Terminal port, Kite uses terminal OSC 52 via [`runtime.ClipboardProxy`](../../internal/term/runtime/terminal.go) by default, which is SSH-safe but limited to `text/plain`. Local terminal applications that need rich clipboard formats (such as pasted images or HTML) can use `term.WithClipboard(clipboard.New())` when constructing the app.

## Usage

Paste handling is the same on both ports: listen for `EventPaste` on any element.

```go
func setup(el dom.Element, attachImage func(string, []byte)) {
	el.AddEventListener(event.EventPaste, func(e event.Event) {
		ce, ok := e.(*event.ClipboardEvent)
		if !ok {
			return
		}

		if !slices.Contains(ce.Formats(), "image/png") {
			return
		}

		ce.PreventDefault() // skips the field's default text insertion
		ce.Read("image/png").Then(func(data []byte) {
			attachImage("image/png", data)
		}, nil)
	})
}
```

A paste event lists the formats on offer and carries the text. Any other format is read when the listener asks for it, and `Then` runs on the listener's loop.

## Examples

- [`examples/term/clipboard`](../../examples/term/clipboard/): copy and paste in the terminal (`go run ./examples/term/clipboard`).
- [`examples/gfx/capabilities`](../../examples/gfx/capabilities/): desktop capabilities, including the clipboard (`go run ./examples/gfx/capabilities`).

See also the [clipboard guide](../../docs/platforms/clipboard.md).

## How It Works with Kite's Paste Pipeline

1. **`KeyDown` cancellation:** On the Terminal port, calling `PreventDefault()` on a `Ctrl+V` / `Cmd+V` `KeyDown` event aborts `EventPaste`.
2. **Formats first, data on request:** Before dispatching `EventPaste` to the focused element, the host lists the clipboard's formats once and loads `text/plain` when the paste does not already carry text. A paste that arrives with content, such as a terminal bracketed paste, keeps it. No other format is read until a listener calls `ce.Read(mime)`.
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

`SystemClipboard` implements `clipboard.Clipboard` (also exposed as `term.Clipboard` and `gfx.Clipboard`):

- `ListFormats(ctx) *promise.Promise[[]string]`
- `Read(ctx, mime string) *promise.Promise[[]byte]`
- `ReadText(ctx) *promise.Promise[string]`
- `Write(ctx, item clipboard.Item) *promise.Promise[[]string]` replaces the clipboard with one item and resolves with the formats it kept. It rejects when nothing could be stored.
- `WriteText(ctx, text string) *promise.Void` writes an item with `text/plain` alone.
