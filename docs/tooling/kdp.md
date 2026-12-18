---
title: Kite DevTools Protocol
description: Discover and automate a running Kite document over a local WebSocket.
platforms: [Terminal, GFX]
---

Install [DevTools](./devtools.md) on loopback. Anyone with access to the listener can
read sensitive content and inject input. No OS automation permissions are needed.

Read `GET /json/version`, `GET /json/protocol` and `GET /json/list` on the listener.
Connect to a target's `url` with a WebSocket. Browser origins must match the dashboard.
Send a UTF-8 text message such as `{"id":1,"method":"DOM.query","params":{"q":"id=name"}}`.
Expect `{"id":1,"result":{"nodes":[1]}}` or an `error` with `code` and `message` instead
of `result`. Notifications carry `method` and `params` without an ID.

Use unique unsigned integer IDs. Commands run in order on one connection. Each
inspection has a one-second deadline. Messages are limited to 16 MiB. Drain events
promptly: overflowing a bounded queue disconnects the client. A popup's target URL
expires when its host stops. A handle belongs to one target and stops resolving when
the element disconnects. Selectors use [domtest syntax](./devtools.md#desktop-automation).

Errors: `-32700` parse error, `-32600` invalid request, `-32601` unknown method,
`-32602` invalid parameters, `-32603` internal error, `-32000` not responding,
`-32001` target gone, `-32002` unsupported, `-32003` stale node.

Schema fields use `name:type` pairs. `*T` means nullable, `[]T` an array,
`[2]int` a pair, and `map[string]T` a JSON object. Omitted parameters have their
zero values. Lengths and positions use logical points or terminal cells, not device pixels.
Use one Unicode character or a named key such as `Enter`, `ArrowLeft`, `Tab`,
`Backspace` or `F12`. Modifier bits from least significant are Shift, Alt, Ctrl,
Meta, Hyper, Super, Caps Lock, Num Lock and Scroll Lock. Set `text` for printable input.
Use `left`, `middle`, `right` or `none` for buttons. `click` sends paired presses and
releases (`clickCount` defaults to one, maximum three); for individual transitions
the synthesizer counts clicks from their timing and position. `insertText` inserts the
text as typing, like an emoji picker or dictation: it fires `keydown` and `input`,
never `paste`.
For composition send `start`, `update` with preedit, then `end` with commit (empty to
cancel). Clause kinds are 0 raw, 1 converted and 2 target. `Events.enable` takes 1–64
DOM event names. Each `Events.dispatched` notification includes a per-connection
sequence number, event type, target handle (zero for the document) and a `payload`:

- Key events include `key` and `isComposing`.
- Composition events include `data`, `cursor`, `clauses` and `caretHidden`.
- Input events include `input`, the control value.
- Other events have an empty payload object.

## Go client

Import `github.com/masterkeysrd/kite/devtools/kdp`. Pass an HTTP base URL to
`kdp.List(ctx, base)` and a returned target's `URL` to `kdp.Dial(ctx, target.URL)`.
Call `defer client.Close()` on success. For example:

```go
matches, err := client.DOMQuery(ctx, kdp.DOMQueryParams{Q: "role=textbox"})
if err != nil {
    return err
}
for _, node := range matches.Nodes {
    info, err := client.DOMDescribe(ctx, kdp.DOMDescribeParams{Node: node})
    if err != nil {
        return err
    }
    fmt.Println(info.Name)
}
```

Read `client.Events()` after enabling notifications. Cancellation stops waiting for
a response; it cannot retract input that has already reached the host.

<!-- genkdp:start -->

## Reference 0.1

### DOM

Inspect public elements.

- **DOM.query** `{q:string}` → `{nodes:[]uint64}` (gfx, term). Match a domtest selector in document order.
- **DOM.describe** `{node:uint64}` → `{role:string name:string id:string tag:string attributes:map[string]string states:States text:*Text}` (gfx, term). Read attributes, states and nullable text control data.
- **DOM.getBoxModel** `{node:uint64}` → `{window:Rect screen:*Rect}` (gfx, term). Read bounds; screen is null without mapping.

### Input

Inject raw input via the synthesizer.

- **Input.dispatchKeyEvent** `{type:string key:string text:string modifiers:uint16}` → `{}` (gfx, term). Send down or up with a key name and Kite modifier mask.
- **Input.dispatchMouseEvent** `{type:string x:float32 y:float32 button:string clickCount:int deltaX:float32 deltaY:float32}` → `{}` (gfx, term). Send down, up, move, wheel or click in window units.
- **Input.insertText** `{text:string}` → `{}` (gfx, term). Type text into the focused control; never a paste.
- **Input.setComposition** `{phase:string preedit:string cursor:int clauses:[]Clause commit:string}` → `{}` (gfx). Start, update or end an IME session (lowercase phase).

### Document

Inspect the current document.

- **Document.waitIdle** `{timeoutMs:int}` → `{idle:bool}` (gfx, term). Wait for an idle loop and a new committed frame (kept or submitted), not on-screen presentation. Default and maximum: 1000 ms.
- **Document.captureScreenshot** `{node:uint64}` → `{format:string data:string}` (gfx, term). Capture a node or the viewport (node omitted or zero). Returns base64 PNG with GFX capture support, or plain terminal text.

### Window

Inspect a GFX window, panel or popup.

- **Window.get** `{}` → `{size:Size scale:float32 focused:bool caps:uint64 screenOrigin:*Point}` (gfx). Read surface facts; screenOrigin is null without screen mapping.

### Events

Observe dispatch on this connection.

- **Events.enable** `{types:[]string}` → `{}` (gfx, term). Replace the capture filter.
- **Events.disable** `{}` → `{}` (gfx, term). Stop notifications.
- **Events.dispatched** `{seq:uint64 type:string target:uint64 payload:map[string]any}`. A captured event in sequence order; target zero means document.

### Records

- **Version** `{protocolVersion:string kite:string port:string}`. Listener metadata.
- **Target** `{id:string type:string title:string url:string}`. Window, panel, popup or terminal.
- **Point** `{x:float32 y:float32}`. Logical coordinates.
- **Size** `{width:float32 height:float32}`. Logical extent.
- **Rect** `{origin:Point size:Size}`. Logical points or cells.
- **States** `{focused:bool disabled:bool}`. Interaction state.
- **Clause** `{start:int end:int kind:uint8}`. UTF-8 byte range and numeric Kite clause kind.
- **Marked** `{text:string start:int end:int targets:[][2]int caretHidden:bool}`. Provisional display text and UTF-8 byte offsets.
- **Text** `{value:string selection:[2]int caret:int preedit:*Marked}`. Committed value and UTF-8 byte offsets.

<!-- genkdp:end -->
