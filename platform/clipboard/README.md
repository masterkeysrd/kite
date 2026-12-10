# `platform/clipboard`

Optional OS-native [`clipboard.Clipboard`](../../core/clipboard/clipboard.go) provider for Kite with multi-MIME support (`text/plain`, `text/html`, `image/png`, `image/jpeg`, `image/gif`, `image/webp`, `image/tiff`, and `text/uri-list`).

The package is port-neutral. On the GFX port, windows and panels use this provider by default (`AppConfig.Clipboard` nil installs the operating system's clipboard), and `AppConfig.Clipboard` replaces it for every surface. On the Terminal port, Kite uses terminal OSC 52 via [`engine.ClipboardProxy`](../../internal/term/engine/terminal.go) by default, which is SSH-safe but limited to `text/plain`. Local terminal applications that need rich clipboard formats (such as pasted images or HTML) can use `term.WithClipboard(clipboard.New())` when constructing the engine.

## Usage

Paste handling is the same on both ports: listen for `EventPaste` on any element.

```go
package main

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
)

// setup attaches an image-aware paste handler to any element, on any port.
func setup(el dom.Element, attachImage func(string, []byte)) {
	el.AddEventListener(event.EventPaste, func(e event.Event) {
		ce, ok := e.(*event.ClipboardEvent)
		if !ok {
			return
		}

		for mime, data := range ce.Items {
			if isImage(mime) {
				ce.PreventDefault() // cancels the field's default text insertion
				attachImage(mime, data)
				return
			}
		}
		// No PreventDefault(): the field inserts ce.Text() normally.
	})
}

func isImage(mime string) bool {
	switch mime {
	case "image/png", "image/jpeg", "image/gif", "image/webp":
		return true
	}
	return false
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

`SystemClipboard` implements `clipboard.Clipboard` (also exposed as `term.Clipboard` and `gfx.Clipboard`):

- `ListFormats() *promise.Promise[[]string]`
- `Read(mime string) *promise.Promise[[]byte]`
- `ReadText() *promise.Promise[string]`
- `Write(mime string, data []byte) *promise.Promise[struct{}]`
- `WriteText(text string) *promise.Promise[struct{}]`
