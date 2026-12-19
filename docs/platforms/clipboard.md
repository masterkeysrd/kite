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

A GFX window already uses the OS clipboard: a `gfx.App` installs `platform/clipboard`, so images and formatted text work with no setup. See [Windows, fonts, and services](../gfx/services.md#clipboard) for details.

</kite-platforms>

The native provider reads the clipboard of the machine running the app. Formats vary by platform and available tools. On Linux, for example, Wayland needs `wl-paste`/`wl-copy`; X11 can use `xclip`, whereas `xsel` is text-only. Don't assume that a listed rich format is always present.

## Test without touching the system clipboard

The [GFX harness](../gfx/testing.md) installs a private `core/clipboard.Memory`
that keeps all formats, just like the zero value. The [terminal harness](../term/testing.md)
uses `clipboard.NewMemory(clipboard.SingleFormat)`: writes keep `text/plain` if
present, otherwise the first MIME type in lexical order. A supplied provider wins.

Use `Seed(item)` to simulate another program copying an entire item without
logging a call. `Item()` and `Calls()` return snapshots. For example, to test
an unavailable image while plain text still works:

```go
board := env.Window.Clipboard()
board.Seed(clipboard.Item{"text/plain": []byte("photo"), "image/png": png})
board.Fail(clipboard.OpRead, "image/png", errors.ErrUnsupported)
```

Pass `nil` as the error to clear that failure. Use an empty MIME type to fail
an entire operation. Failed calls appear in order in `Calls()`; calls with an
already cancelled context do not. Callbacks run on the caller's context loop.
`Write` reports sorted formats and rejects an empty item with `clipboard.ErrEmptyItem`
without replacing the previous item. `WriteText(ctx, "")` is valid.

## Customize copy and cut

`copy`, `cut`, and `paste` bubble as `*event.ClipboardEvent`. After a user copy or cut,
the host writes once. If a listener called `PreventDefault()`, the host writes all formats
in `Item` together. Otherwise it ignores listener data and writes the document selection as
`text/plain`. An empty item or empty default selection leaves the clipboard alone. The
focused editable handles deleting cut text. Do not also call `Write` from the listener.

```go
editor.AddEventListener(event.EventCopy, func(e event.Event) {
    copyEvent := e.(*event.ClipboardEvent)
    copyEvent.SetText("Hello")
    copyEvent.Item["text/html"] = []byte("<b>Hello</b>")
    copyEvent.PreventDefault()
})
```

## Handle paste, not the shortcut

The host lists the clipboard formats once before dispatch. For a shortcut it loads
only `text/plain`, if offered. Terminal bracketed paste and GFX raw paste keep their
own text without reading it again. `Formats()` returns the sorted union of the
advertised formats and the data already in `Item`. `Text()` returns the loaded text.

Decide during dispatch whether to take the paste. For example, use `slices.Contains`
to check for a PNG, prevent text insertion, then read the image on demand:

```go
editor.AddEventListener(event.EventPaste, func(e event.Event) {
    paste := e.(*event.ClipboardEvent)
    if !slices.Contains(paste.Formats(), "image/png") {
        return
    }

    paste.PreventDefault()
    paste.Read("image/png").Then(func(data []byte) {
        attach("image/png", data)
    }, nil)
})
```

`Then` runs on the dispatching loop. Without `PreventDefault()`, the focused text
control inserts `Text()` after bubbling. `Read` returns a copy of data already in
`Item`. Otherwise it reads that one format from the current clipboard, which may
have changed if you call it after dispatch. A missing format on an event made
without a provider rejects the promise.

With no input data, an empty or failed listing produces no event. If listing fails
with input data, the event still offers that data. A failed text read leaves text
absent but other formats readable. A failed listener read rejects only that promise.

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
