---
title: "Clipboard: choose the richest paste you can handle"
---

Where the clipboard comes from depends on the port. Both ports share the same `core/clipboard` contract, so the paste handling and explicit reads below work unchanged.

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

A terminal app normally uses OSC 52 for plain text. That's a useful default over SSH: the terminal and the Go process may be on different machines. For a **local** app that accepts images or formatted text, install the optional `platform/clipboard` provider on the app:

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

Listen for `event.EventPaste` on the editing target. The event's `Item` holds the available formats of one piece of content. Pick in an explicit order: a clipboard can contain both HTML and plain text, and Go map iteration doesn't express a preference.

```go
func handlePaste(e event.Event, attach func(string, []byte)) {
	paste, ok := e.(*event.ClipboardEvent)
	if !ok {
		return
	}
	for _, mime := range []string{"image/png", "text/html"} {
		if data, ok := paste.Item[mime]; ok {
			attach(mime, data)
			paste.PreventDefault()
			return
		}
	}
}
```

Register it with `editor.AddEventListener(event.EventPaste, func(e event.Event) { handlePaste(e, attach) })`. Here `attach` is your application's attachment handler. Treat HTML as untrusted data; don't execute it. Only call `PreventDefault()` when taking responsibility for the paste. Otherwise a focused text control (`<input>` or `<textarea>` in the terminal port, `TextInput` in GFX) inserts `text/plain` via `paste.Text()` as its normal default action. Canceling the earlier paste keydown instead can prevent the paste event entirely.

## Read or write explicitly

For plain text use `WriteText(ctx, text)`. It replaces the entire clipboard with
text alone and resolves with `promise.None`. To offer multiple representations
of the same content, import `github.com/masterkeysrd/kite/core/clipboard` as
`coreclip` and submit them together from an asynchronous handler:

```go
item := coreclip.Item{
    "text/plain": []byte("Kite"),
    "text/html":  []byte("<strong>Kite</strong>"),
}
kept, err := cb.Write(ctx, item).Await(ctx)
if err != nil {
    logClipboardError(err)
    return
}
showFormats(kept)
```

`Write` snapshots the bytes and returns a promise on the caller's loop. It
replaces the previous item, never appends to it. The result lists the formats
kept in lexical order, not preference order. If none can be stored, the promise
rejects. An empty item is not a clear command; an empty plain string is valid.
Use `ListFormats(ctx)` and `Read(ctx, mime)` to inspect the current item.

| Provider | What one write keeps |
| --- | --- |
| macOS | Plain text, HTML, PNG, JPEG, GIF, WebP, TIFF, file URLs and custom pasteboard types accepted by AppKit |
| Windows | Plain text, HTML and PNG; file lists are read-only |
| Browser | One `ClipboardItem` with the supported types, or plain text with `writeText` on text-only implementations |
| Linux | `wl-copy` or `xclip` stores plain text if supplied, otherwise the lexically first MIME type. `xsel` accepts only plain text. |
| Terminal proxy | Only `text/plain`; success means submitted, not confirmed by the remote terminal |

Windows and macOS prepare the supported formats before clearing once. If every
set fails after clearing, the clipboard can be empty. A partial success reports
only the formats stored. The browser and Linux tools control their own replacement;
Kite never issues a separate clear there.
