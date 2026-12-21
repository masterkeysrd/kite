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
`false` if cancellation succeeds or the event is already being dispatched.
`event.Init` defaults `Bubbles`, `Cancelable` and `Composed` to false. A non-composed
notification stays inside a private subtree. Outside a control, a composed event's
`Target()` is the control and `ComposedPath()` omits private nodes. The path runs
from the visible target to the outermost receiver and is empty after dispatch.
`Phase()` then returns `dom.PhaseNone` and `CurrentTarget()` returns nil, while
`Target()` and `DefaultPrevented()` remain available. `TimeStamp()` is a monotonic
creation time relative to Kite's event clock. `IsTrusted()` distinguishes runtime
notifications from public `DispatchEvent` calls, including redispatched events.
Element `scroll` does not bubble; use capture to observe descendant scrolling.
Document `scroll` bubbles to its host. Events from a parentless overlay travel through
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

`compositionstart` is cancelable and its `Data` holds the selected text. Preventing
it ends the session: later composition events and edits are skipped. Each preedit
update and the commit run `beforeinput` and `input` with
`event.InputInsertCompositionText` and `IsComposing: true`; neither is cancelable.
`compositionend` runs after the commit, so listeners already see the final value.

`KeyEvent.IsComposing` identifies keys owned by the input method. Ignore them in
shortcut handlers. A commit produces `input`, not `paste`. Terminal emulators draw
preedit at the hardware cursor and send text without composition events.

## Editing events

A keystroke in a text field runs `keydown` (cancelable), then `beforeinput`, the
value update, `input` and finally `keyup`. The document's coalesced `selectionchange`
task runs after the edit, before `keyup`.

`beforeinput` bubbles and is cancelable unless `IsComposing` is true. Its
`*event.InputEvent` reports `InputType` (such as `event.InputInsertText` or
`event.InputDeleteContentBackward`), `Data`, `IsComposing` and `GetTargetRanges()`.
Calling `PreventDefault()` leaves the value and selection unchanged and suppresses
`input`. `input` carries the same fields and is not cancelable.

Kitex tags expose both phases as `OnBeforeInput` (and `OnBeforeInputCapture` in the
terminal port):

```go
ui.Input(ui.InputProps{
    OnBeforeInput: func(ev *event.InputEvent) {
        if ev.InputType == event.InputInsertText && ev.Data == " " {
            ev.PreventDefault()
        }
    },
})
```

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

`MouseEvent.Buttons` combines the held primary (1), secondary (2) and middle (4)
buttons. `ClientX()` and `ClientY()` are viewport coordinates, `ScreenX()` and
`ScreenY()` use screen coordinates when available, and `OffsetX()` and `OffsetY()`
are local to the target. `Detail()` returns the click count. `RelatedTarget` is
the other endpoint of a hover or focus transition. `WheelEvent` embeds `MouseEvent`;
its `DeltaMode` is `DeltaPixel` on GFX and `DeltaLine` in the terminal.

Cancel `mousedown` to prevent pointer focus and selection without suppressing
`mouseup` or `click`. Cancel `keydown` to suppress navigation, control activation,
clipboard shortcuts and keyboard context menus. A synthetic `DispatchEvent` key
can notify listeners but cannot activate a button, checkbox or radio.

`KeyEvent.KeyValue()` reports the character or key name, `CodeValue()` estimates
the physical key, `Location()` distinguishes left, right, keypad and standard keys,
and `Repeat` identifies auto-repeat. Keyboard, mouse and wheel events expose
`CtrlKey()`, `ShiftKey()`, `AltKey()`, `MetaKey()` and `GetModifierState(name)`.
Names are case-sensitive, e.g. `"Control"` or `"CapsLock"`. Super also counts as
Meta. Untracked modifiers such as `"AltGraph"` return false.

Listen for `keydown` and `keyup` for keys, and `input` for text changes. The Menu
key and Shift+F10 request a `contextmenu` below the focused element unless `keydown`
is cancelled. The secondary button requests it at the pointer. Register a listener
with `event.EventContextMenu` and call `PreventDefault()` to suppress Kite's menu.

## Pointer events, pointer capture, and drag and drop

`event.PointerEvent` embeds `MouseEvent` and adds `PointerID`, `PointerType`
(`PointerMouse`, `PointerPen`, `PointerTouch`), `IsPrimary`, `Pressure`, contact
`Width` and `Height`, `TiltX`, `TiltY` and `Twist`. The host fires each pointer event
(`pointerover`, `pointerenter`, `pointerdown`, `pointermove`, `pointerup`,
`pointerout`, `pointerleave`, `pointercancel`) before its compatibility mouse event.
Cancel `pointerdown` to hold back `mousedown`, `mousemove` and `mouseup` until the
press ends; the pointer events and `click` still fire. A mouse reports pointer ID 1.

`Element.SetPointerCapture(id)` routes the events of an active pointer to that element
until the pointer is released, so a drag keeps reporting positions outside its bounds.
The call fails with `dom.NotFoundError` unless the pointer is active (a mouse button is
held) and with `dom.InvalidStateError` for a disconnected element. The capture stays
pending until the pointer's next event, which fires `gotpointercapture` first.
`ReleasePointerCapture(id)` drops a pending capture and `HasPointerCapture(id)` reports a
pending or active one. Releasing the pointer, or removing the element from the document,
ends the capture with `lostpointercapture`.

```go
pad.AddEventListener(event.EventPointerDown, func(ev event.Event) {
	pe := ev.(*event.PointerEvent)
	_ = pad.SetPointerCapture(pe.PointerID)
})
```

`Element.SetDraggable(true)` makes an element a drag source. When the pointer travels
past the host's threshold from a press on it, the host fires `dragstart` on the source,
then `drag` on the source and `dragenter`, `dragover` and `dragleave` on the elements
under the pointer. A `dragover` that calls `PreventDefault()` marks its element as a
drop target; releasing over one fires `drop`, and `dragend` always follows on the source.
Escape, window blur or a prevented `dragstart` or `drag` ends the drag without a drop.
`DragEvent.DataTransfer()` carries the payload: write it with `SetData` in `dragstart`,
set `SetEffectAllowed` there and `SetDropEffect` in `dragover`, and read it with
`GetData` in `drop`. The store is read-write in `dragstart`, protected (types only) in
the other events, read-only in `drop` and disabled after dispatch.

Files dragged in from the operating system fire the same `dragenter`, `dragover`,
`dragleave` and `drop` events on the element under the pointer, without `dragstart` or
`dragend`. While the drag is over the window, `DataTransfer().Types()` includes
`"Files"`; in `drop`, `DataTransfer().Files()` returns the `*blob.File` values with their
`Name()`, `Type()` and `Size()`.

The **Pointer & DnD** tab of `go run ./examples/gfx/capabilities` shows all three: a
capture pad, two buckets of draggable cards, and a drop zone for desktop files.

## Capture, target, and bubble

Pass `event.Capture()` to `AddEventListener` to intercept events before a focused
descendant handles them. Register `event.Once()` for one-shot listeners.
`PreventDefault()` has no effect in an `event.Passive()` listener or in microtasks
run at its checkpoint. It does not undo an earlier listener's prevention.
Call `sub.Cancel()` or `dom.RemoveEventListener(sub)` to remove one registration.
Get the host with `host := doc.Host()`. To cancel several listeners together,
create `ctrl := host.NewAbortController()` and pass
`dom.WithSignal(ctrl.Signal())` to each `AddEventListener`. Calling `ctrl.Abort()`
removes them before the signal dispatches its non-bubbling `abort` event. A signal
that has already aborted skips new registrations using that option. The first
reason wins; `signal.ThrowIfAborted()` returns nil until abort and then the reason
(default `dom.AbortError`). DOM exceptions are typed string constants. Wrap
one with `fmt.Errorf("%w: offset %d", dom.IndexSizeError, offset)` and match
with `errors.Is(err, dom.IndexSizeError)`. To extract a wrapped exception,
declare `var kind dom.Error` and call `errors.As(err, &kind)`. `dom.TypeError`
models WebIDL `TypeError`.

`host.AbortedSignal(reason)` starts aborted without firing an event.
`host.TimeoutSignal(d)` aborts with `dom.TimeoutError` in a task on the host
loop after the duration on its clock. Even a zero delay schedules a later task.
Its listeners can mutate the document directly. Closing the host cancels pending
timeouts. `host.AnySignal(signals...)` takes the first already-aborted reason
in argument order or the first future abort and detaches from the other inputs.
Use signals from the same loop. Cleanup runs in registration order before the
signal fires its trusted `abort` event.

Use `host.NewEventTarget()` for a target without ancestors. Create targets and
controllers during setup or on the host loop. Standalone targets use the same
task context, listener options and microtask checkpoints as tree targets.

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

- **Control defaults**: after propagation, an uncanceled event runs the first offered default, then click activation, then the original target’s own default (such as paste, composition or keyboard activation). A click activates only the nearest enabled activation host, starting at the target. Clicking text in a button triggers its `OnPress` callbacks; clicking a checkbox inside a label toggles only the checkbox. `OnClick` runs during propagation. Calling `PreventDefault()` in capture, target or bubble cancels activation, including label forwarding.
- **Post-dispatch key actions**: use `PreventDefault()` to suppress focus traversal and arrow-key navigation.
- **Built-in control listeners**: to intercept a listener registered on a control, use capture on an ancestor and stop propagation there, or use `StopImmediatePropagation()` in target capture. `StopPropagation()` at the target still lets both capture and non-capture listeners on that target finish.

| Method | Stops current target listeners? | Stops later targets? | Suppresses post-dispatch default? |
| --- | --- | --- | --- |
| `e.PreventDefault()` | No | No | Only for a cancelable event outside a passive callback and its checkpoint |
| `e.StopPropagation()` | No | Yes | No |
| `e.StopImmediatePropagation()` | Yes | Yes | No |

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

## Stopping propagation

`StopPropagation()` lets the current target's remaining listeners run, then stops
delivery to other targets in the capture, target or bubble phase.
`StopImmediatePropagation()` also skips the remaining listeners on the current
target. Both leave `ComposedPath()` unchanged for the listeners that still run.

## Focus and FocusScope

`doc.ActiveElement()` returns the focused control. Focus inside a control's private subtree
appears as focus on the control. When nothing is focused, the result is `doc.Body()`, or nil
if there is no body. `doc.IsElementActive(el)` checks that `el` is non-nil and equals that
result, including the body fallback. It corresponds to `el === document.activeElement`.
`doc.IsElementFocused(el)` checks whether the element actually has focus, like
`el.matches(':focus')`. It returns false for nil and for the fallback body.

The fallback fires no focus events. The body follows the same focus rules as any other
element. If you mount an input as the terminal body, `ActiveElement()` returns that input
both before and after it receives focus. `IsElementActive(input)` is true in both cases;
`IsElementFocused(input)` becomes true only when focus lands and false again after blur.
When no control takes focus, key events still target the document, not the fallback body.
Clipboard events use the active element as their destination, including the body fallback.

`el.Focus()` asks the host to focus an eligible control. Hidden, disabled, detached and
unrendered elements leave focus unchanged. `el.Blur()` clears focus only when that element
has focus. Focus clears before `blur` and `focusout`, so `ActiveElement()` falls
back to the body (or nil) unless a listener redirects focus. If no listener
redirects focus and the destination remains eligible, it becomes active before
`focus` and `focusin`.

`doc.FocusNext()` and `doc.FocusPrev()` ask the host to move forward or backward like `Tab`
and `Shift+Tab`. They wrap in tree order and return false if no candidate exists. Use
`WithTabIndex(-1)` to allow programmatic focus but skip Tab (on GFX tags, use a `Ref`).
Disable a control with `Disabled(true)` or the GFX `Disabled` prop rather than styling it gray.

A focus move dispatches `blur` and `focusout` on the old element, then `focus` and
`focusin` on the new one. A listener that moves focus during `blur` redirects the
transition: the original destination receives no `focus` events and the redirect
target receives its own. `doc.HasFocus()` reports whether the host currently has focus.

`doc.NavigateFocus(dir)` asks the host to move focus up, down, left or right and reports
whether focus moved. Use `dom.DirectionUp`, `dom.DirectionDown`, `dom.DirectionLeft` or
`dom.DirectionRight`. The terminal handles arrows in `dom.SpatialCaret` controls by moving
the caret first and trying spatial navigation only at an edge. Without a host, navigation
returns false and focus and scope requests do nothing.

Use `dom.FocusScope` to trap focus within a modal or drawer subtree:

<kite-platforms>

<kite-platform label="Terminal"></kite-platform>

<kite-example name="doc-events-focus" title="Focus scope" hint="Open the drawer, cycle with Tab, then cancel."></kite-example>

<kite-platform label="GFX"></kite-platform>

<kite-example port="gfx" name="doc-events-focus" title="Focus scope" hint="Open the drawer, cycle with Tab, then cancel."></kite-example>

</kite-platforms>

Connect `scope.Root` before calling `doc.PushScope(scope)`. It asks the host to save focus
and restrict navigation to the subtree. `doc.ActiveScope()` asks the host for the current
scope and returns nil without a host. `doc.PopScope()` asks the host to leave the scope
and restore the saved element if still eligible, otherwise clear focus. Both ports' `element.Dialog`
manage their overlay and scope automatically on connection and disconnection.

## Selection and clipboard

The host updates the document selection after mouse dispatch. Prevent `mousedown`
to suppress drag selection. `EventCopy`, `EventCut`, and `EventPaste` all bubble
as `*event.ClipboardEvent`. Its `ClipboardData()` is a W3C `DataTransfer`. To provide
your own copy or cut data, call `SetData(type, text)` once per format and then
`PreventDefault()`; otherwise the host copies the document selection as `text/plain`,
plus `text/html` when the selection carries bold, italic, underline, strikethrough or
block formatting. A paste listener reads `Types()`, `GetData(type)` and `Files()` before the
focused control inserts text. The data is read-only during `paste` and disabled after
dispatch, so read what you need inside the listener. Call `PreventDefault()` to take the
paste yourself.

`doc.CreateRange()` starts collapsed at `(doc, 0)`. Offsets count runes in text and
public children elsewhere. Check errors from `SetStart` and `SetEnd` before using the
range. Crossing the other boundary or switching roots collapses both points. Ranges
track tree edits even while unselected. `CloneContents` copies public content into a
fragment; `ExtractContents` moves fully selected nodes and copies partial branches.
Both extraction and `DeleteContents` collapse the range. `InsertNode` splits text
at the start if needed and expands a caret over inserted children. `SurroundContents`
wraps the selection unless it partly contains a non-text node. `ComparePoint`
returns -1, 0 or 1 before, within or after the interval. `IsPointInRange` includes
both endpoints and returns false for other roots. `Detach` is a no-op.

`SplitText` takes a rune offset. `Normalize` joins adjacent text and removes empty
text. Both update live ranges. `IsEqualNode` compares public structure and values.
Use `HasAttributes` to check presence, `GetAttributeNames` to snapshot insertion
order and `ToggleAttribute(name, force)` to set presence without replacing values.
Omit `force` to invert presence.

Use `dom.NewStaticRange(dom.StaticRangeInit{...})` to keep the original nodes and
offsets across edits without copying the nodes. It rejects nil containers and
negative offsets but does not check boundary order or current node lengths.
Read either kind of range through `dom.NodeRange`, or use `dom.AbstractRange`
when only offsets and collapse state matter.

`Selection.String()` skips text whose style sets `UserSelect` to none, while
`Range.String()` and `CloneContents()` read the pure tree. `Selection.Direction()`
reports `dom.SelectionDirectionForward`, `Backward` or `None`.

`doc.Selection()` holds at most one live range. `AddRange` only works when empty;
`SetBaseAndExtent` replaces the range. `Extend` keeps the anchor fixed and moves the
focus. A backward selection still has an ordered range. `Collapse(nil, 0)` clears it.
Only the active range's boundary changes notify the document. `SetPosition` is
an alias for `Collapse`. `Type()` reports `"None"`, `"Caret"` or `"Range"`.
`GetComposedRanges()` returns zero or one static snapshot, placing boundaries
outside a closed control at the public host's edges.

Focus identifies a control; selection identifies a range of text. `doc.Selection()` changes
immediately. On a hosted document, the first change queues a `selectionchange` task.
Further changes before delivery share that notification. A change inside a listener queues
another task. Listen on `doc` because the event does not bubble. Explicit `DispatchEvent`
calls and text control selection events remain synchronous.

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

In a Kitex component, `ui.UseClipboard()` returns the same clipboard in both ports. It is
a `dom.EventTarget`, so `AddEventListener(event.EventClipboardChange, ...)` reports
changes of the system clipboard, with `Types()` and a `ChangeID()` per change. To copy
several representations explicitly, send one item rather than separate writes. Import
`core/clipboard` as `coreclip` and use the asynchronous handler's `ctx`:

```go
item, err := coreclip.NewItem(map[string]coreclip.ItemData{
	"text/plain": coreclip.StringData("selected"),
	"text/html":  coreclip.StringData("<strong>selected</strong>"),
})
if err != nil {
	logClipboardError(err)
	return
}

if err := cb.Write(item).Wait(ctx); err != nil {
	logClipboardError(err)
	return
}

items, err := cb.Read().Await(ctx)
if err != nil {
	logClipboardError(err)
	return
}
for _, it := range items {
	if it.HasType("image/png") {
		it.GetType("image/png").Then(attachImage, logClipboardError)
	}
}
```

Handle errors explicitly rather than assuming every platform or terminal supports every
MIME format. A strict clipboard (`gfx.AppConfig.StrictClipboard`,
`term.WithStrictClipboard`) also rejects calls with `dom.NotAllowedError` without focus or
recent user activation. For `Write`, `ReadWith`, sanitized HTML, `"web "` custom formats
and the permission policy, see [Clipboard](../platforms/clipboard.md).
