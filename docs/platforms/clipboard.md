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

`copy`, `cut` and `paste` bubble as `*event.ClipboardEvent`. A shortcut runs the action
only after its `keydown` goes unprevented: `Cmd+C`, `Cmd+X` and `Cmd+V` on macOS, and
`Ctrl+C`, `Ctrl+Insert`, `Ctrl+X`, `Shift+Delete`, `Ctrl+V` and `Shift+Insert` elsewhere.
Calling `PreventDefault()` on that `keydown` suppresses the action.

The host fires the event with an empty read-write `ClipboardData()`. After dispatch the
data is disabled. If no listener called `PreventDefault()`, the host reads the selection
as the listeners left it and writes it as `text/plain`. An empty selection and a masked
password field leave the clipboard alone. If a listener prevented the event, the host
writes the data it set instead, and `ClearData("")` empties the clipboard. A prevented
`cut` also keeps the selection in the control.

```go
editor.AddEventListener(event.EventCopy, func(e event.Event) {
    data := e.(*event.ClipboardEvent).ClipboardData()
    data.SetData("text/plain", "Hello")
    data.SetData("text/html", "<b>Hello</b>")
    e.PreventDefault()
})
```

Events you build with `event.NewClipboardEvent` are untrusted. Dispatching them only runs
listeners; they never read or write the clipboard and never edit a control.

## Handle paste, not the shortcut

`paste` always fires, including on an empty clipboard and on a target that cannot be
edited. Its `ClipboardData()` is read-only and lists `text/plain`, `text/html` and
`text/uri-list` as strings, and `image/png` as a file. `SetData` is a no-op. If the
system clipboard changes during dispatch, the payloads are hidden and only `Types()`
remains. Terminal bracketed paste exposes only its own text as `text/plain`.

Read what you need during dispatch, because the data is disabled afterwards. For
example, take a pasted PNG and keep it out of the text control:

```go
editor.AddEventListener(event.EventPaste, func(e event.Event) {
    for _, file := range e.(*event.ClipboardEvent).ClipboardData().Files() {
        if file.Type() != "image/png" {
            continue
        }

        e.PreventDefault()
        attach(file)

        return
    }
})
```

Without `PreventDefault()`, an enabled text control inserts the `text/plain` data. A
single-line control drops line breaks and a multi-line one converts them to `\n`; neither
changes `ClipboardData()`.

## Read or write explicitly

For plain text use `WriteText(text)`. It replaces the entire clipboard with
text alone and resolves with `promise.None`. To offer multiple representations
of the same content, import `github.com/masterkeysrd/kite/core/clipboard` and
submit them together from an asynchronous handler:

```go
item, err := clipboard.NewItem(map[string]clipboard.ItemData{
    "text/plain": clipboard.StringData("Kite"),
    "text/html":  clipboard.StringData("<strong>Kite</strong>"),
})
if err != nil {
    logClipboardError(err)
    return
}
if err := cb.Write(item).Wait(ctx); err != nil {
    logClipboardError(err)
    return
}
```

`Write` takes any number of items, snapshots their bytes and returns a promise
on the caller's loop. `Wait` blocks until it settles and returns the rejection,
if any. Writing replaces the previous contents, never appends to them, and
writing no items clears the clipboard. Use `NewItemWithOptions` to set a
presentation style. Any MIME type outside the well-known ones travels as a
`"web "` custom format: `clipboard.CustomType(mime)` adds the prefix and
`clipboard.ParseCustomType(typ)` removes it.

`Read()` resolves with lazy sanitized items; `ReadWith(clipboard.ReadOptions{
Unsanitized: []string{"text/html"}})` reads HTML unsanitized. Use
`item.HasType(name)` to test for a representation and `item.GetType(name)` to
read its blob:

```go
items, err := cb.Read().Await(ctx)
if err != nil {
    logClipboardError(err)
    return
}
for _, item := range items {
    if item.HasType("text/html") {
        html, _ := item.GetType("text/html").Await(ctx)
        showHTML(html)
    }
}
```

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
