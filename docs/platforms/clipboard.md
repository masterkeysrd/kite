---
title: "Clipboard: choose the richest paste you can handle"
---

Where the clipboard comes from depends on the port. Both ports share the same `core/clipboard` contract, so the paste handling and explicit reads below work unchanged.

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

A terminal app normally uses OSC 52 for plain text. That's a useful default over SSH: the terminal and the Go process may be on different machines. For a **local** app that accepts images or formatted text, install the optional `platform/clipboard` provider on the engine:

```go
app := term.New(b, term.WithClipboard(clipboard.New()))
```

<kite-platform label="GFX"></kite-platform>

A GFX window already uses the OS clipboard: a `gfx.App` installs `platform/clipboard`, so images and formatted text work with no setup. Test windows from `gfxtest.NewWindow` have no clipboard. Pass a provider when you want one there, such as a fake in tests:

```go
eng := gfxtest.NewWindow(t, gfxtest.WindowConfig{Width: 400, Height: 300, Clipboard: fake})
```

Here `fake` is any `core/clipboard.Clipboard`. See [Windows, fonts, and services](../gfx/services.md#clipboard) for details.

</kite-platforms>

The native provider reads the clipboard of the machine running the app. Formats vary by platform and available tools. On Linux, for example, Wayland needs `wl-paste`/`wl-copy`; X11 can use `xclip`, whereas `xsel` is text-only. Don't assume that a listed rich format is always present.

## Handle paste, not the shortcut

Listen for `event.EventPaste` on the editing target. The engine loads available formats into `Items` before dispatch. Pick in an explicit order: a clipboard can contain both HTML and plain text, and Go map iteration doesn't express a preference.

```go
func handlePaste(e event.Event, attach func(string, []byte)) {
	paste, ok := e.(*event.ClipboardEvent)
	if !ok {
		return
	}
	for _, mime := range []string{"image/png", "text/html"} {
		if data, ok := paste.Items[mime]; ok {
			attach(mime, data)
			paste.PreventDefault()
			return
		}
	}
}
```

Register it with `editor.AddEventListener(event.EventPaste, func(e event.Event) { handlePaste(e, attach) })`. Here `attach` is your application's attachment handler. Treat HTML as untrusted data; don't execute it. Only call `PreventDefault()` when taking responsibility for the paste. Otherwise a focused text control (`<input>` or `<textarea>` in the terminal port, `TextInput` in GFX) inserts `text/plain` via `paste.Text()` as its normal default action. Canceling the earlier paste keydown instead can prevent the paste event entirely.

## Read or write explicitly

For a Copy button use `WriteText(ctx, text)`. For an attachment workflow use
`ListFormats(ctx)`, `Read(ctx, mime)` and `Write(ctx, mime, data)`. Each operation
returns a promise bound to the caller's loop. Writes resolve with `promise.None`.
Handle failures separately from a successful empty text result. If rich content is
optional, keep plain text as the fallback rather than failing the whole edit.
