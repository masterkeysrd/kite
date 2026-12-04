# `platform/clipboard`

Optional OS-native [`clipboard.Clipboard`](../../core/clipboard/clipboard.go) provider for Kite with multi-MIME support (`text/plain`, `text/html`, `image/png`, `image/jpeg`, `image/gif`, `image/webp`, `image/tiff`, and `text/uri-list`).

By default, Kite uses terminal OSC 52 via [`engine.ClipboardProxy`](../../internal/term/engine/terminal.go), which is SSH-safe but limited to `text/plain`. Local terminal applications that need rich clipboard formats (such as pasted images or HTML) can use `term.WithClipboard(clipboard.New())` when constructing the engine.

## Usage

```go
package main

import (
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/core/event"
)

func setup(textarea *element.TextAreaElement, attachImage func(string, []byte)) {
	textarea.AddEventListener(event.EventPaste, func(e event.Event) {
		ce, ok := e.(*event.ClipboardEvent)
		if !ok {
			return
		}

		for mime, data := range ce.Items {
			if mime == "image/png" || mime == "image/jpeg" || mime == "image/gif" || mime == "image/webp" {
				ce.PreventDefault() // cancels textarea's default text insertion
				attachImage(mime, data)
				return
			}
		}
		// No PreventDefault(): textarea inserts ce.Text() normally.
	})
}
```

## How It Works with Kite's Paste Pipeline

1. **`KeyDown` cancellation:** Calling `PreventDefault()` on a `Ctrl+V` / `Cmd+V` `KeyDown` event aborts `EventPaste`.
2. **Pre-dispatch multi-MIME loading:** Before dispatching `EventPaste` to the focused element, the engine calls `ListFormats()` and `Read(mime)` to populate `ce.Items` (and enriches `RawBracketedPaste` with any non-`text/plain` formats available).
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

## Direct API

`SystemClipboard` implements `terminal.Clipboard`:

- `ListFormats() *promise.Promise[[]string]`
- `Read(mime string) *promise.Promise[[]byte]`
- `ReadText() *promise.Promise[string]`
- `Write(mime string, data []byte) *promise.Promise[struct{}]`
- `WriteText(text string) *promise.Promise[struct{}]`
