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

Inside a Kitex component, `ui.UseClipboard()` returns the host's clipboard. It is the same object on every render, and `nil` while the component is unmounted.

<kite-platform label="GFX"></kite-platform>

A GFX window already uses the OS clipboard: a `gfx.App` installs `platform/clipboard`, so images and formatted text work with no setup. See [Windows, fonts, and services](../gfx/services.md#clipboard) for details. Inside a Kitex component, `ui.UseClipboard()` returns the clipboard of the current window or panel.

</kite-platforms>

The native provider reads the clipboard of the machine running the app. Formats vary by platform and available tools. On Linux, Wayland needs `wl-paste`/`wl-copy`. With an X server, Kite serves every format of one write itself, so a paste in another program sees them all. Without one, `xclip` stores a single format, and `xsel` is text-only. Don't assume that a listed rich format is always present.

## Choose a permission policy

By default an app is trusted, like any native program: every clipboard call is granted. Opt in to the W3C web permission model to see how the app behaves under it:

```go
app, err := gfx.New(backend, gfx.AppConfig{StrictClipboard: true})
```

```go
app := term.New(b, term.WithStrictClipboard(true))
```

A strict clipboard:

- needs system focus for every call;
- grants `Read`, `ReadWith`, `ReadText`, `Write` and `WriteText` for five seconds after a trusted key or pointer press (transient user activation);
- fires `clipboardchange` only after the user has pressed a key or the pointer in the window at least once (sticky activation);
- rejects a refused call with `dom.NotAllowedError`, for example `NotAllowedError: reading needs user activation`.

The `copy`, `cut` and `paste` shortcut actions below are not affected by the policy. It is chosen when the app is created and covers every window and panel.

## Test without touching the system clipboard

The [GFX harness](../gfx/testing.md) installs a private `core/clipboard.Memory`
that keeps all formats, just like the zero value. The [terminal harness](../term/testing.md)
uses `clipboard.NewMemory(clipboard.SingleFormat)`: writes keep `text/plain` if
present, otherwise the first MIME type in lexical order. A supplied provider wins.

`Seed(items...)` simulates another program copying whole items, one map of type to bytes
per item, without logging a call. `SeedText` seeds plain text. `RawItems()` returns the
stored items, with the `"web "` prefix on custom formats, and `Calls()` returns the
ordered call log. For example, to test an unavailable image while plain text still works:

```go
board := env.Window.Clipboard()
board.Seed(map[string][]byte{"text/plain": []byte("photo"), "image/png": png})
board.Fail(clipboard.OpReadRepresentation, "image/png", errors.ErrUnsupported)
```

Pass `nil` as the error to clear a failure. For `OpReadRepresentation`, a non-empty MIME
type limits the failure to that type; other operations (`OpSnapshot`, `OpWrite`, `OpClear`)
ignore it. Failed calls appear in order in `Calls()`; calls with an already canceled
context do not. A read lists the items with one `OpSnapshot` and loads a payload with
`OpReadRepresentation` only when you call `GetType`.

To test the strict policy, set `gfxtest.WindowConfig.App.StrictClipboard` and give the
window a frozen clock with `WindowConfig.Start`. `env.SetActive(true)` gives the window
focus, user input counts as a gesture, and `env.Window.Driver.Advance(d)` moves the
clock past the five second window without sleeping.

## Customize copy and cut

`copy`, `cut` and `paste` bubble as `*event.ClipboardEvent`. A shortcut runs the action
only after its `keydown` goes unprevented: `Cmd+C`, `Cmd+X` and `Cmd+V` on macOS, and
`Ctrl+C`, `Ctrl+Insert`, `Ctrl+X`, `Shift+Delete`, `Ctrl+V` and `Shift+Insert` elsewhere.
Calling `PreventDefault()` on that `keydown` suppresses the action.

The host fires the event with an empty read-write `ClipboardData()`. After dispatch the
data is disabled. If no listener called `PreventDefault()`, the host reads the selection
as the listeners left it and writes it as `text/plain`. A selection with bold, italic,
underline, strikethrough or block formatting also writes a `text/html` form of the
same item; it carries no colors, backgrounds or fonts, so a theme never leaks into the
destination app, and text excluded with `UserSelect: none` is skipped. An empty
selection and a masked password field leave the clipboard alone. If a listener prevented
the event, the host writes the data it set instead, and `ClearData("")` empties the
clipboard. A prevented `cut` also keeps the selection in the control.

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
writing no items clears the clipboard. A representation may be a string, a blob or a
promise of either, so a slow payload can be produced after the call. Use
`NewItemWithOptions` to set a presentation style.

Only some types are portable. `clipboard.Supports(typ)` reports whether an item can carry
`typ`: `text/plain`, `text/html` and `image/png` always, `text/uri-list` and
`image/svg+xml` optionally, and any MIME type behind the `"web "` prefix. Any other MIME
type travels as a `"web "` custom format: `clipboard.CustomType(mime)` adds the prefix and
`clipboard.ParseCustomType(typ)` removes it.

```go
typ := "application/json"
if !clipboard.Supports(typ) {
    typ = clipboard.CustomType(typ) // "web application/json"
}
```

`Read()` resolves with lazy items. Listing them reads no payload; `item.Types()`
and `item.HasType(name)` answer from the snapshot and `item.GetType(name)` loads one
representation as a blob:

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

`GetType` rejects with `dom.InvalidStateError` if the clipboard changed after the read.
`ReadText()` resolves with the first `text/plain` and rejects with `dom.NotFoundError`
when there is none.

## Sanitized HTML

`text/html` is sanitized on the way in and on the way out. A write stores a cleaned copy.
`Read()` returns the clipboard's HTML with scripting and embedding elements removed
together with their content, comments dropped, event handlers and unknown attributes
removed, URLs reduced to safe schemes and `url()` or `expression()` removed from styles.
Rich text such as `<b>`, `<i>`, `<a href>`, `<table>` and `<span>` survives.

To inspect the original markup, opt out for HTML only:

```go
items, err := cb.ReadWith(clipboard.ReadOptions{
    Unsanitized: []string{"text/html"},
}).Await(ctx)
```

Any other entry in `Unsanitized`, such as `image/png` or `text/plain`, rejects the read
with `dom.NotAllowedError`. Treat unsanitized markup as untrusted input. Custom `"web "`
formats and images pass through untouched.

## Watch for changes

The clipboard is an event target. A host fires `clipboardchange` on it when the system
clipboard changes while the host has system focus. A host that gains focus after the
clipboard changed fires one event for the change it missed:

```go
sub := cb.AddEventListener(event.EventClipboardChange, func(e event.Event) {
    change := e.(*event.ClipboardChangeEvent)
    id := change.ChangeIDBytes()
    if seen && id == last {
        return
    }
    seen, last = true, id
    showFormats(change.Types())
})
```

`Types()` lists the mandatory formats of the new content (`text/plain`, `text/html` and
`image/png`) and never loads a payload. `ChangeID()` returns the 128-bit identifier as a
number, and `ChangeIDBytes()` returns it as bytes you can compare cheaply. Compare it to
skip a repeated delivery of one change. A strict host fires the event only after the
user has interacted with the window.

| Provider | What one write keeps |
| --- | --- |
| macOS | Plain text, HTML, PNG, JPEG, GIF, WebP, TIFF, file URLs and custom pasteboard types accepted by AppKit |
| Windows | Plain text, HTML and PNG; file lists are read-only |
| Browser | One `ClipboardItem` with the supported types, or plain text with `writeText` on text-only implementations |
| Linux with an X server | Every format of the write, served by an in-process selection owner |
| Linux without one | `wl-copy` or `xclip` stores plain text if supplied, otherwise the lexically first MIME type. `xsel` accepts only plain text. |
| Terminal proxy | Only `text/plain`; success means submitted, not confirmed by the remote terminal |

Windows and macOS prepare the supported formats before clearing once. If every
set fails after clearing, the clipboard can be empty. A partial success reports
only the formats stored. The browser and Linux tools control their own replacement;
Kite never issues a separate clear there.

## Try it

- `go run ./examples/gfx/capabilities -strict-clipboard`, then open **Clipboard**: the
  **clipboardchange** card shows the types and a short change ID of each change,
  **Sanitizing & policy** compares sanitized and unsanitized HTML, and **Delayed read
  (6s)** is rejected with `NotAllowedError: reading needs user activation` because it
  outlasts the five second activation window. Without the flag the same read succeeds.
- `go run ./examples/term/clipboard` shows `ClipboardData()` for `copy`, `cut` and
  `paste`, live `clipboardchange` updates and the `"web "` custom formats. Add
  `-strict-clipboard` for the strict policy.
