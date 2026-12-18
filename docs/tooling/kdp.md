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

See the [error codes](#error-codes) for command failures.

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

## Dashboard sessions

`Inspector.enable` subscribes the connection to `Inspector.snapshot`. Its `params` are
exactly the inspector payload: DOM, fragments, overlays, extensions, capability flags,
selection keys and sequence, picker and debug state. Optional zero fields can be absent.
The server replays cached state immediately and publishes changes. A stalled document
produces `{"status":"not responding"}` at one-second intervals until it responds.
Snapshots replace unread state in a separate slot; they cannot overflow the ordered
queue. Read `client.Snapshots()` in Go. `Inspector.disable` or closing the socket
ends the subscription. The last subscriber leaving resets overlays, forced states
and picker mouse tracking. `Events.enable` subscriptions are independent.

Overlay commands take snapshot keys, not `DOM.query` handles. Grid requires GFX.
`Extensions.action` accepts plugin-defined JSON (`json.RawMessage`), returns `ok: true`
and the plugin result, and reports missing plugins or action errors as `InvalidParams`.
Plugins without actions report `UnsupportedPort`. Load UI code via the target-relative
`GET extensions/{id}/plugin.js` script URL.

`Tracing.start` returns `status: "started"`. `Tracing.stop` returns `trace`, a Chrome
Trace JSON array. The complete reply including its ID must fit in 16 MiB. A larger
recording returns `InternalError` without truncation or disconnection; record a shorter interval.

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

Read `client.Snapshots()` for Inspector state and `client.Events()` for DOM events.
Use `kdp.IsError(err, protocol.NotResponding)` with `devtools/protocol` to distinguish
command errors from transport failures. Cancellation stops waiting for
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

### Overlay

Control visual inspection on the target.

- **Overlay.setXRay** `{enabled:bool}` → `{}` (gfx, term). Toggle box outlines.
- **Overlay.setGrid** `{step:float32}` → `{}` (gfx). Set grid spacing or zero to hide.
- **Overlay.setPicker** `{active:bool}` → `{}` (gfx, term). Toggle click-to-inspect.
- **Overlay.highlight** `{key:string}` → `{}` (gfx, term). Highlight a key or clear with an empty key.
- **Overlay.forcePseudo** `{key:string state:string enabled:bool}` → `{}` (gfx, term). Force or release one pseudo-state.

### Tracing

Record Chrome Trace events.

- **Tracing.start** `{}` → `{status:string}` (gfx, term). Begin recording.
- **Tracing.stop** `{}` → `{trace:json.RawMessage}` (gfx, term). Return the recorded array.

### Extensions

Interact with registered mini-plugins.

- **Extensions.action** `{id:string action:string params:json.RawMessage}` → `{ok:bool result:any}` (gfx, term). Run an action with plugin-defined JSON parameters.

### Inspector

Subscribe to dashboard state on this connection.

- **Inspector.enable** `{}` → `{}` (gfx, term). Replay the latest snapshot and follow changes.
- **Inspector.disable** `{}` → `{}` (gfx, term). Stop snapshot delivery.
- **Inspector.snapshot** `{status:string debugXRay:bool hasOverlay:bool hasHighlight:bool hasGrid:bool hasPseudo:bool debugGrid:float32 pickerActive:bool highlightedKey:string selectedKey:string selectionSeq:uint64 dom:json.RawMessage overlays:json.RawMessage fragments:json.RawMessage overlayFragments:json.RawMessage extensions:json.RawMessage}`. Inspector payload or status only.

### Events

Observe dispatch on this connection.

- **Events.enable** `{types:[]string}` → `{}` (gfx, term). Replace the capture filter.
- **Events.disable** `{}` → `{}` (gfx, term). Stop notifications.
- **Events.dispatched** `{seq:uint64 type:string target:uint64 payload:map[string]any}`. A captured event in sequence order; target zero means document.

### Error codes

- `-32700`: parse error
- `-32603`: internal error
- `-32602`: invalid parameters
- `-32601`: unknown method
- `-32600`: invalid request
- `-32003`: stale node
- `-32002`: unsupported
- `-32001`: target gone
- `-32000`: not responding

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
