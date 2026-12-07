---
title: Hooks
description: Read the host color scheme and access the owning document from GFX Kitex components.
platforms: [GFX]
---

The `gfx` package exposes two GFX-specific hooks for Kitex components. For port-neutral state, effects, refs, and context, see [Kitex hooks](../kitex/hooks.md). Building a terminal app? See [Terminal hooks](../term/hooks.md).

## Color scheme (`UseColorScheme`)

GFX styles have no `@media` queries. Call `gfx.UseColorScheme()` to read the host's preferred appearance (`gfx.ColorSchemeLight`, `gfx.ColorSchemeDark`, or `gfx.ColorSchemeUnknown` when the host reports no preference) and select a prebuilt style preset in your component.

The hook subscribes to `event.EventColorSchemeChange` on the owning document, re-renders automatically whenever the OS or host switches between light and dark mode, and cleans up its subscription on unmount. On headless or test hosts, set the initial preference with `gfx.WithColorScheme(...)` and update it with `Engine.SetColorScheme(...)`.

```go
var (
	lightCard = style.S().
		Padding(16).
		Background(style.Hex("#ffffff")).
		Color(style.Hex("#111827")).
		Border(style.BorderRounded(1, style.Hex("#c9d9df"), 10))

	darkCard = style.S().
		Padding(16).
		Background(style.Hex("#16262d")).
		Color(style.Hex("#e8f1f3")).
		Border(style.BorderRounded(1, style.Hex("#2a4048"), 10))
)

var statusCard = kitex.FC("StatusCard", func(kitex.NoProps) kitex.Node {
	scheme := gfx.UseColorScheme()

	cardStyle := lightCard
	if scheme == gfx.ColorSchemeDark {
		cardStyle = darkCard
	}

	return gfx.View.Style(cardStyle,
		kitex.Textf("Active scheme: %s", scheme),
	)
})
```

For palette tokens, shared `Theme` structs, and manual Light/Dark overrides, see [GFX styling](styling.md#color-scheme).

## Document access (`UseDocument`)

`gfx.UseDocument()` returns a lazy resolver (`func() dom.Document`) for the document the component is rendered into. Because the resolver may return `nil` before mount or after unmount, invoke it inside effects (`kitex.UseEffectCleanup`, `kitex.UseEffect`) or event handlers rather than during render, and check for `nil`.

Use `UseDocument()` to attach document-level listeners such as global keyboard shortcuts, returning `sub.Cancel` from `kitex.UseEffectCleanup` so the listener is removed on unmount:

```go
var shellStyle = style.S().
	Padding(16)

var paletteShell = kitex.FC("PaletteShell", func(kitex.NoProps) kitex.Node {
	open, setOpen := kitex.UseState(false)
	getDoc := gfx.UseDocument()

	handleKeyDown := func(e event.Event) {
		ke, ok := e.(*event.KeyEvent)
		if !ok || !ke.MatchString("ctrl+k") {
			return
		}
		setOpen.Update(func(v bool) bool { return !v })
		e.PreventDefault()
		e.StopPropagation()
	}

	kitex.UseEffectCleanup(func() func() {
		doc := getDoc()
		if doc == nil {
			return nil
		}
		sub := doc.AddEventListener(event.EventKeyDown, handleKeyDown, event.Capture())
		return sub.Cancel
	})

	status := "Press Ctrl+K to open palette"
	if open() {
		status = "Command palette open"
	}

	return gfx.View.Style(shellStyle,
		kitex.Text(status),
	)
})
```

## Keyboard and focus on GFX

Unlike the Terminal port, GFX does not provide `UseKey`, `UseKeyboard`, or `UseFocus` convenience hooks:

- **Element-scoped input and focus:** pass `OnKeyDown`, `OnFocus`, and `OnBlur` directly on GFX element props. For visual focus feedback without re-rendering, prefer style pseudo-state overrides (`Focus`, `FocusVisible`, `FocusWithin`).
- **Document-wide shortcuts:** combine `gfx.UseDocument()` with `doc.AddEventListener(event.EventKeyDown, ...)` inside `kitex.UseEffectCleanup`, as shown above.

```go
var fieldGroupStyle = style.S().
	Display(style.DisplayFlex).
	FlexDirection(style.FlexColumn).
	Gap(6)

var searchField = kitex.FC("SearchField", func(kitex.NoProps) kitex.Node {
	query, setQuery := kitex.UseState("")
	focused, setFocused := kitex.UseState(false)

	handleKeyDown := func(ke *event.KeyEvent) {
		if ke.MatchString("esc") {
			setQuery("")
			ke.PreventDefault()
		}
	}
	handleFocus := func(*event.FocusEvent) { setFocused(true) }
	handleBlur := func(*event.FocusEvent) { setFocused(false) }

	hint := ""
	if focused() {
		hint = "Press Esc to clear"
	}

	return gfx.View.Style(fieldGroupStyle,
		gfx.TextInput(gfx.TextInputProps{
			Value:     query(),
			OnChange:  setQuery,
			OnKeyDown: handleKeyDown,
			OnFocus:   handleFocus,
			OnBlur:    handleBlur,
		}),
		kitex.Text(hint),
	)
})
```

Note that `focused` above is only needed when component logic depends on focus state; use `Focus` or `FocusVisible` style overrides for focus rings and border highlights. For full propagation rules, key matching, and focus traversal, see [Events and focus](../core/events-and-focus.md).

## Hook reference

| Hook | Signature | Purpose |
| --- | --- | --- |
| `gfx.UseColorScheme` | `func() gfx.ColorScheme` | Returns the host's preferred color scheme (`ColorSchemeLight`, `ColorSchemeDark`, or `ColorSchemeUnknown`) and re-renders on OS or host theme changes. |
| `gfx.UseDocument` | `func() func() dom.Document` | Returns a lazy resolver for the owning `dom.Document`; call inside effects or event handlers and guard against `nil`. |
