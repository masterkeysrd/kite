---
title: Events and focus
description: Handle activation, key combinations, focus movement, and clipboard data.
---


Input follows a path through the logical tree. **Capture** visits ancestors from the document toward the target; **target** listeners run on the control itself; **bubble** visits ancestors in reverse order for bubbling events. A document listener registered with `event.Capture()` can see shortcuts before a child handles them.

## Pick the right listener

Use `OnPress(func())` for a button action that should also work from the keyboard. Use `OnClick(func(*event.MouseEvent))` when you need the mouse event. Text inputs deliver a string via `OnChange`; checkboxes deliver a boolean. `OnKeyDown` sees key events, while `OnKey` filters by combination:

```go
search := element.Input("").OnKey("esc", func(e *event.KeyEvent) {
    e.StopPropagation()
})
```

`key.Key.MatchString` accepts alternatives such as `k.MatchString("esc", "ctrl+c")`. Select the minimum mouse reporting your UI needs with `kite.WithMouseMode`: `MouseModeOff` disables reporting, `MouseModeClick` reports clicks only, `MouseModeDrag` adds held-button motion and is the default, and `MouseModeTrack` also reports unpressed motion for hover. These constants live in `kite`.

## Focus and selection

Tab and Shift+Tab move among eligible controls. Spatial navigation uses the physical positions of focus targets; in text controls, arrow keys can instead move the caret. Focus containment limits navigation to a subtree, for example while a dialog is open. The public scope type is `dom.FocusScope`; `focus.Scope` is an internal alias, not an application import.

Focus identifies a control; selection identifies a range of text. Inspect `doc.Selection()` or listen with `OnSelectionChange` rather than inferring selected text from the focused control. To use the OS clipboard, construct the engine with `kite.WithClipboard(clipboard.New())` from `extras/clipboard`. `doc.Terminal().Clipboard()` exposes asynchronous `ReadText` and `WriteText`; for non-text payloads, use `ListFormats`, `Read(mime)`, and `Write(mime, data)`. Handle failures rather than assuming every platform supports every format.
