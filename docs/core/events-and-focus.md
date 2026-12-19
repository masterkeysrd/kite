---
title: Events and focus
description: Handle activation, key combinations, focus movement, and clipboard data on the terminal and GFX ports.
---

The event model is shared by the terminal and GFX ports: both dispatch the same `core/event` types through the same logical DOM. Sections and live previews that use port elements show **Terminal** and **GFX** tabs.

Input travels through the logical DOM tree in three phases: **capture** walks from the host through the document to the target's parent, **target** runs capture and then bubble listeners on the target itself, and **bubble** walks back up to the host for bubbling events.

## Dispatching events

`core/event` re-exports the event and listener contracts from `core/dom`, mouse
buttons from `core/mouse` and common keyboard modifiers from `core/key`.

For a standalone tree, `term.NewDocument()` and `gfx.NewDocument()` each return a
fresh document with the port's body and no host. Build, query and dispatch on one
goroutine. Use a hosted document for layout and input.

Nodes, hosts and the application implement `event.EventTarget`. Register, cancel and
call `DispatchEvent` on the owning loop. Dispatch runs synchronously and returns
`false` when a listener prevents the default. `Target()` reports the control for
an event from its private subtree. Events from a parentless overlay travel through
its anchor without changing the target: a click still identifies the clicked element.
`CurrentTarget()` is the object whose listener is running. The application is not
a document ancestor.

```go
button.AddEventListener("saved", func(e event.Event) {
    display(e.(*event.CustomEvent).Detail)
})
button.DispatchEvent(event.NewCustom("saved", filename, event.Init{Bubbles: true}))
```

Use `event.New("saved", event.Init{})` for a name alone. The zero `Init` does not
bubble. For a typed payload, embed `event.BaseEvent` and initialize the embedded
value with `*event.New(typ, init)`. Dispatch supplies the target.

`e.Context()` remains available after dispatch. Promises created with it run their
continuations on the dispatching loop; use `Then`, not `Await`, which returns
`promise.ErrAwaitOnLoop` for this task context. The context is cancelled when the
host or application stops. Without a loop it is `context.Background()`.

## Input methods

GFX dispatches bubbling `compositionstart`, `compositionupdate` and `compositionend`
to the focused element. `event.CompositionEvent.Data` holds the complete preedit on
update and the committed text on end. An empty end cancels the edit. `Cursor` and
`Clauses` use UTF-8 byte offsets into the preedit. Each `composition.Clause` from
`core/composition` covers `[Start, End)` and is raw (`composition.ClauseRaw`), converted
(`composition.ClauseConverted`) or selected for conversion (`composition.ClauseTarget`).

`KeyEvent.IsComposing` identifies keys owned by the input method. Ignore them in
shortcut handlers. A commit produces `input`, not `paste`. Terminal emulators draw
preedit at the hardware cursor and send text without composition events.

## Mouse and keyboard events

`event.MouseEvent.Button` is an `event.MouseButton`. Compare it with
`event.ButtonLeft`, `event.ButtonMiddle`, `event.ButtonRight` or `event.ButtonNone`.
Raw input uses `mouse.Action` for button transitions, motion and scrolling;
listeners subscribe to event types such as `event.EventMouseDown`.

`mousedown` and `mouseup` on the same target within the click radius produce
`click` for the primary button or `auxclick` for another button. Keyboard activation
also produces `click`. `MouseEvent.ClickCount` counts nearby successive presses
of the same button less than one [double-click interval](../platforms/index.md#mouse-conventions)
apart. The count is available on down, up and click events. The second primary
`click` is immediately followed by `dblclick` with count 2. A drag cancels the click.

Listen for `keydown` and `keyup` for keys, and `input` for text changes. The Menu
key and Shift+F10 request a `contextmenu` below the focused element unless `keydown`
is cancelled. The secondary button requests it at the pointer. Register a listener
with `event.EventContextMenu` and call `PreventDefault()` to suppress Kite's menu.

## Capture, target, and bubble

Pass `event.Capture()` to `AddEventListener` to intercept events before a focused
descendant handles them. Register `event.Once()` for one-shot listeners.
`PreventDefault()` has no effect in an `event.Passive()` listener or in microtasks
run at its checkpoint. It does not undo an earlier listener's prevention.
Call `sub.Cancel()` to unsubscribe.

```go
doc := eng.Document()

// Intercept Ctrl+K globally during capture before an input consumes it.
shortcutSub := doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
	ke, ok := e.(*event.KeyEvent)
	if !ok || !ke.MatchString("ctrl+k") {
		return
	}
	openCommandPalette()
	e.PreventDefault()
	e.StopPropagation()
}, event.Capture())
defer shortcutSub.Cancel()

```

To stop Escape inside a modal panel from bubbling to outer document handlers:

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

```go
modal := element.Box().OnKey("esc", func(ke *event.KeyEvent) {
	closeModal()
	ke.StopPropagation()
})
```

<kite-platform label="GFX"></kite-platform>

```go
modal := element.Box().OnKey("esc", func(ke *event.KeyEvent) {
	closeModal()
	ke.StopPropagation()
})
```

</kite-platforms>

To see all three phases in order, click the button inside this panel:

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

<kite-example name="doc-events" title="Click propagation" hint="Click Trace click to see the three phases in order."></kite-example>

<kite-platform label="GFX"></kite-platform>

<kite-example port="gfx" name="doc-events" title="Click propagation" hint="Click Trace click to see the three phases in order."></kite-example>

</kite-platforms>

Built-in default behavior runs through three distinct mechanisms:

- **`dom.DefaultActionHandler`**: runs post-dispatch when `!e.DefaultPrevented()` (used by text controls for `EventPaste`).
- **Post-dispatch key actions**: `Tab`/`Shift+Tab` focus traversal and arrow-key navigation also run after dispatch. The terminal runtime skips them when `PreventDefault()` was called; the GFX runtime skips them when `StopPropagation()` was called.
- **Built-in control listeners**: behaviors such as text-control keydown editing and checkbox click/`Space` toggling (terminal port) are registered on the control at construction. Intercept them in the **capture** phase (`event.Capture()`) with `PreventDefault()` (for text-control keydown) and/or `StopPropagation()` (required for checkboxes).

| Method | Stops current target listeners? | Stops ancestor phases? | Suppresses built-in default action? |
| --- | --- | --- | --- |
| `e.PreventDefault()` | No | No | Yes (`e.DefaultPrevented()` becomes `true`) |
| `e.StopPropagation()` | Yes (skips remaining listeners on current target) | Yes (skips remaining capture/bubble steps) | No for post-dispatch actions (call `PreventDefault()` too; capture-phase `StopPropagation()` skips target listeners) |

Some events do not bubble (`e.Bubbles()` is `false`): for example, `EventFocus`, `EventBlur`, `EventMouseEnter`, `EventMouseLeave`, and `EventSelectionChange`. Listen for `EventFocusIn` and `EventFocusOut` when a parent needs to observe descendant focus changes.

## Typed listeners

Use typed handlers rather than type-asserting raw `event.Event` values on common controls. `key.Key.MatchString(s ...string)` matches one or more key combinations such as `ke.MatchString("esc", "ctrl+c")` on both ports.

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

Use the typed element builders:

- `OnPress(func())`: activates on primary click or keyboard `Enter`/`Space` on buttons.
- `OnClick(func(*event.MouseEvent))`: receives screen/local coordinates, `Button`, and `Mods`.
- `OnChange(...)`: delivers `string` on `InputElement`, `TextAreaElement`, `SelectElement`, and `RadioGroupElement`, or `bool` on `CheckboxElement`.
- `OnKeyDown(func(*event.KeyEvent))`: receives every keydown event; `OnKey(combo, fn)` filters by `MatchString(combo)`.

<kite-example name="doc-events-key" title="Key matches" hint="Focus Search and press Enter or Esc."></kite-example>

<kite-platform label="GFX"></kite-platform>

Use the typed tag props or matching `gfx/element` builder methods:

- `OnPress(func())`: activates on primary click or keyboard `Enter`/`Space` on buttons.
- `OnClick(func(*event.MouseEvent))`: receives logical coordinates, `Button`, and `Mods`.
- `OnChange(...)`: delivers `string` on `TextInputElement`, `TextAreaElement`, `SelectElement`, and `RadioGroupElement`, or `bool` on `CheckboxElement`.
- `OnKeyDown(func(*event.KeyEvent))`: receives every keydown event; `OnKey(combo, fn)` filters by `MatchString(combo)`.

<kite-example port="gfx" name="doc-events-key" title="Key matches" hint="Focus Search and press Enter or Esc."></kite-example>

</kite-platforms>

## Mouse reporting (terminal only)

Select the minimum terminal mouse reporting your UI needs with `term.WithMouseMode` (constants live in package `kite`):

| Option | Reported mouse events |
| --- | --- |
| `term.MouseModeOff` | Disables mouse reporting |
| `term.MouseModeClick` | Button press and release events only |
| `term.MouseModeDrag` | Clicks plus motion while a button is held (default) |
| `term.MouseModeTrack` | All mouse motion, including unpressed hover movement |

## Focus and FocusScope

Controls can be focused or blurred programmatically (`el.Focus()`, `el.Blur()`), or queried on the document (`doc.CurrentFocus()`, `doc.IsFocused(el)`). Sequential `Tab` and `Shift+Tab` navigation visits eligible controls with `TabIndex() >= 0` in DOM tree order; set `WithTabIndex(-1)` on an element to keep it programmatically focusable while excluding it from `Tab` (GFX tags have no tab-index prop, so call it on an element reached through a `Ref`), and disable a control (`Disabled(true)`, or the `Disabled` prop on GFX tags) rather than styling it gray so focus and interaction skip it.

Arrow keys trigger spatial navigation (`doc.NavigateFocus(dir)` with `dom.DirectionUp`, `dom.DirectionDown`, `dom.DirectionLeft`, `dom.DirectionRight`) on both ports. In the terminal port, text controls implement `dom.SpatialCaret`, so `doc.MoveCaret(dir)` moves the caret inside the control first and only shifts focus spatially once the caret hits an edge.

Use `dom.FocusScope` to trap focus within a modal or drawer subtree:

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

<kite-example name="doc-events-focus" title="Focus scope" hint="Open the drawer, cycle with Tab, then cancel."></kite-example>

<kite-platform label="GFX"></kite-platform>

<kite-example port="gfx" name="doc-events-focus" title="Focus scope" hint="Open the drawer, cycle with Tab, then cancel."></kite-example>

</kite-platforms>

`scope.Root` must be connected to `doc` before calling `doc.PushScope(scope)` (otherwise the focus manager discards the detached scope). Both the terminal and GFX ports provide `element.Dialog`, which automatically registers an overlay and pushes/pops a `dom.FocusScope` on connect and disconnect. For custom panels or drawers, call `doc.PushScope` when opening and `doc.PopScope` when closing; `PopScope` restores the previous focus. The scope works the same on both ports.

## Selection and clipboard

The host updates the document selection after mouse dispatch. Prevent `mousedown`
to suppress drag selection. `EventCopy`, `EventCut`, and `EventPaste` all bubble
as `*event.ClipboardEvent`. To provide your own copy or cut data, set `Item` and
call `PreventDefault()`; otherwise the host copies the document selection as text.
Paste listeners see `Formats()` and `Text()` before the focused control inserts text.
`Item` holds loaded data, not every offer. Call `PreventDefault()` during dispatch
to take the paste, then use `Read(mime).Then` to receive that format on the same loop.

Focus identifies a control; selection identifies a range of text. Read `doc.Selection()` or subscribe to `event.EventSelectionChange` rather than inferring selected text from the focused control. Note that `EventSelectionChange` does not bubble: listen on `doc` for document selection range updates. In the terminal port, `input.OnSelectionChange(...)` also reports caret and selection byte offsets inside a text control.

```go
doc.AddEventListener(event.EventSelectionChange, func(event.Event) {
	selected := doc.Selection().String()
	_ = selected
})
```

Terminal text controls report their own offsets:

```go
editor := element.Input("hello world").OnSelectionChange(func(e *event.SelectionChangeEvent) {
	updateStatusBar(e.Start, e.End)
})
```

Both ports expose the clipboard through the same `core/clipboard.Clipboard` interface, whose methods return `*promise.Promise[T]`. How you get the provider differs:

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

The terminal defaults to the OSC 52 clipboard. To use the host OS clipboard instead, configure the app with `term.WithClipboard(clipboard.New())` from `platform/clipboard`, then read the provider from the document:

```go
cb := term.TerminalFrom(doc).Clipboard()
```

<kite-platform label="GFX"></kite-platform>

A `gfx.App` already installs the OS clipboard from `platform/clipboard`. Create the same provider to call it yourself, or pass a different one with `AppConfig.Clipboard`:

```go
cb := clipboard.New()
```

</kite-platforms>

`event.ClipboardEvent.Item` is a `core/clipboard.Item`. To copy several
representations explicitly, send one item rather than separate writes. Import
`core/clipboard` as `coreclip` and use the asynchronous handler's `ctx`:

```go
item := coreclip.Item{
	"text/plain": []byte("selected"),
	"text/html":  []byte("<strong>selected</strong>"),
}

kept, err := cb.Write(ctx, item).Await(ctx)
if err != nil {
	logClipboardError(err)
	return
}
showFormats(kept)

formats, err := cb.ListFormats(ctx).Await(ctx)
if err != nil {
	logClipboardError(err)
	return
}
if slices.Contains(formats, "image/png") {
	cb.Read(ctx, "image/png").Then(attachImage, logClipboardError)
} else {
	cb.ReadText(ctx).Then(insertText, logClipboardError)
}
```

Handle errors explicitly rather than assuming every platform or terminal supports every
MIME format. For `Write(ctx, item)` and custom paste handling, see
[Clipboard](../platforms/clipboard.md).
