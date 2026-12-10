---
title: Hooks
description: Read the host viewport size, color scheme, window visibility, document, menu bar, and system tray state from GFX Kitex components.
platforms: [GFX]
---

The `gfx` package exposes GFX-specific hooks for Kitex components covering viewport size, color scheme, document access, window/panel visibility, menu bars, and bound system trays. For port-neutral state, effects, refs, and context, see [Kitex hooks](../kitex/hooks.md). Building a terminal app? See [Terminal hooks](../term/hooks.md).

## Viewport size (`UseViewport`, `UseWindowSize`)

Call `gfx.UseViewport()` (or its alias `gfx.UseWindowSize()`) to read the host window's current content dimensions in logical pixels (`gfx.Size` / `geom.Size`). The hook subscribes to `event.EventResize` on the owning document, re-renders automatically whenever the logical viewport size changes, and cancels its listener on unmount.

```go
var sizeReadout = kitex.FC("SizeReadout", func(kitex.NoProps) kitex.Node {
	vp := gfx.UseViewport()
	label := "Compact"
	if vp.Width >= 760 {
		label = "Wide"
	}
	return gfx.View(gfx.ViewProps{},
		kitex.Textf("%s (%.0f x %.0f px)", label, vp.Width, vp.Height),
	)
})
```

When only styling changes across breakpoints, prefer declarative [`style.Media(...)`](styling.md#responsive-media-queries-and-viewport-hooks) rules so layout and paint adapt without re-rendering components.

## Color scheme (`UseColorScheme`)

Call `gfx.UseColorScheme()` to read the host's preferred appearance (`gfx.ColorSchemeLight`, `gfx.ColorSchemeDark`, or `gfx.ColorSchemeUnknown` when the host reports no preference) when component logic or a shared `Theme` context depends on it. For declarative style-only dark/light overrides without re-rendering, prefer `style.Q().Dark()` / `style.Q().Light()` inside `Style.Media(...)` or `Style.MediaFunc(...)`.

The hook subscribes to `event.EventColorSchemeChange` on the owning document, re-renders automatically whenever the OS or host switches between light and dark mode, and cleans up its subscription on unmount. On headless or test hosts, set the initial preference with `offscreen.Config.ColorScheme` (or `gfxtest.WithColorScheme(...)`) and update it with `Engine.SetColorScheme(...)`.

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

## OS Theme & Native Backdrops (`UseTheme`, `UseBackdrop`, `UseBackdropActive`)

Call `gfx.UseTheme()` to read the host's full resolved `gfx.Theme` snapshot (`SystemScheme`, app-level `Preference`, resolved `Scheme`, OS `Accent` color, `ReducedMotion`, `HighContrast`, and `ReducedTransparency`) and re-render automatically on OS theme, accent, accessibility, or app-preference changes. `ReducedTransparency` is a strictly informational OS signal (macOS `accessibilityDisplayShouldReduceTransparency`, Windows `EnableTransparency`/Energy Saver, Linux portals when available): the application decides how to adapt, for example by matching `style.Q().ReducedTransparency()` inside `Style.Media(...)` to swap translucent surfaces for solid ones.

Call `gfx.UseBackdrop()` to read the host surface's active native backdrop role (`gfx.BackdropWindow`, `gfx.BackdropSidebar`, `gfx.BackdropPanel`, or `gfx.BackdropNone` when opaque or unsupported), or `gfx.UseBackdropActive()` for a boolean check. Request a backdrop at startup via `WindowConfig.Backdrop` / `PanelConfig.Backdrop`, or switch it live per surface with `SetBackdrop(b gfx.Backdrop) bool` on `Engine`, `WindowHandle`, or `PanelHandle` (with `Backdrop()` / `EffectiveBackdrop()` to inspect configured vs. active state). When no explicit `ClearColor` is set, Kite automatically switches `ClearColor` to `style.Transparent` while a backdrop is active and restores an opaque light/dark color when disabled or unsupported.

Each semantic role maps to the host OS's idiomatic material:

| `gfx.Backdrop` | macOS | Windows 11 (22H2+) | Linux Wayland (KDE Plasma, GNOME 51+) | Other (X11, GNOME ≤ 50, Win10, Web) |
| --- | --- | --- | --- | --- |
| `BackdropWindow` | `NSVisualEffectView` (`UnderWindowBackground`) | Mica (`DWMSBT_MAINWINDOW`) | `ext-background-effect-v1` (or legacy `org_kde_kwin_blur`) | Opaque fallback |
| `BackdropSidebar` | `NSVisualEffectView` (`Sidebar`) | Mica (`DWMSBT_MAINWINDOW`, per Left NavigationView guidance) | `ext-background-effect-v1` (or legacy `org_kde_kwin_blur`) | Opaque fallback |
| `BackdropPanel` | `NSGlassEffectView` on macOS 26+ (`Popover` on macOS < 26) | Desktop Acrylic (`DWMSBT_TRANSIENTWINDOW`) | Rounded `ext-background-effect-v1` / KDE blur | Opaque fallback |

For pure declarative translucent styling without re-rendering components, use `style.Q().Backdrop(kinds...)` inside `Style.Media(...)` (for example, `style.Q().Backdrop()` for any active backdrop or `style.Q().Backdrop(style.BackdropWindow, style.BackdropPanel)` for full-window/panel materials only).

Update app-level overrides via `SetColorSchemePreference(gfx.PreferenceSystem | PreferenceLight | PreferenceDark)` on `Engine`, `WindowHandle`, `PanelHandle`, or `App` (synchronizing native window chrome on macOS, Windows, and Wayland CSD). In headless tests, use `gfxtest`'s `env.SetTheme(...)`, `env.SetColorSchemePreference(...)`, `env.SetBackdrop(...)`, and `env.SetBackdropActive(...)`.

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

## Visibility and declarative menu & tray hooks

Components running inside a `gfx.App` window or panel (including `gfx.Run` and `gfx.RunTray`) can react to host visibility and drive menus and tray metadata declaratively:

- **`gfx.UseVisible()`** returns whether the owning window or floating panel is currently visible and re-renders whenever visibility changes (via `event.EventVisibilityChange`). Useful for pausing background polling or resetting transient panel UI while hidden.
- **`gfx.UseAppMenuHosted()`** reports whether an external OS shell (such as macOS global `NSMenu` or KDE Global Menu) is currently hosting the window's `AppMenu`, and re-renders whenever host availability changes. When `false` (Windows 11, GNOME Wayland, non-KDE X11, Web), render an in-window `gfx.MenuBar`.
- **`gfx.UseAppMenu(m)`** binds a `core/menu.Menu` as the window's application menu while mounted and clears it on unmount. It diffs menu structure (`Menu.EqualStructure`) and routes clicks through a live callback ref so re-rendering with fresh closures never tears down or flickers native OS menus unless labels, shortcuts, icons, or checked/disabled states change.
- **`gfx.UseTray()`** returns the bound `core/tray.Tray` (or `nil` when none is attached) and re-renders if a tray is attached later.
- **`gfx.UseTrayIcon(icon)`**, **`gfx.UseTrayTitle(title)`**, **`gfx.UseTrayTooltip(tip)`**, and **`gfx.UseTrayMenu(m)`** declaratively synchronize tray metadata whenever their inputs change (`UseTrayMenu` uses the same structural diffing and live callback indirection as `UseAppMenu`). All four safely no-op when no tray is bound.

```go
var statusPanel = kitex.FC("StatusPanel", func(kitex.NoProps) kitex.Node {
	visible := gfx.UseVisible()
	count, setCount := kitex.UseState(0)

	gfx.UseTrayTitle(fmt.Sprintf("%d", count()))
	gfx.UseTrayMenu(menu.New(
		menu.Item{ID: "reset", Label: "Reset", OnClick: func() { setCount(0) }},
	))

	state := "Hidden"
	if visible {
		state = "Visible"
	}
	return gfx.View(gfx.ViewProps{}, kitex.Textf("Panel: %s (%d)", state, count()))
})
```

For multi-surface `gfx.App`, `gfx.RunTray`, `AppMenu`, and `ContextMenuPreference` configuration, see [Menus, tray, and multi-window apps](menus-and-tray.md).

## Hook reference

| Hook | Signature | Purpose |
| --- | --- | --- |
| `gfx.UseColorScheme` | `func() gfx.ColorScheme` | Returns the host's preferred color scheme (`ColorSchemeLight`, `ColorSchemeDark`, or `ColorSchemeUnknown`) and re-renders on OS or host theme changes. |
| `gfx.UseTheme` | `func() gfx.Theme` | Returns the resolved OS theme snapshot (`SystemScheme`, `Preference`, `Scheme`, `Accent`, `ReducedMotion`, `HighContrast`, `ReducedTransparency`) and re-renders on changes. |
| `gfx.UseBackdrop` | `func() gfx.Backdrop` | Returns the active semantic backdrop kind (`BackdropNone` when inactive) and re-renders on backdrop changes. |
| `gfx.UseBackdropActive` | `func() bool` | Reports whether a native OS backdrop is currently active on the window or panel. |
| `gfx.UseWindowOpacity` | `func() float32` | Returns the window or panel's whole-window opacity in `[0, 1]` (`1.0` when unbound) and re-renders on `SetOpacity` changes. |
| `gfx.UseWindowControls` | `func() gfx.WindowControls` | Returns low-level window-management actions (`StartDrag`, `StartResize`, `Minimize`, `ToggleMaximize`, `Close`, `ShowWindowMenu`) plus layout hints (`Maximized`, `ControlsOnLeft`, `SafeInset`, `CustomTitleBar`) for custom titlebars; actions are safe no-ops when unbound. |
| `gfx.UseClipboard` | `func() gfx.Clipboard` | Returns the host engine's `core/clipboard.Clipboard` provider (or `nil` when none is configured). |
| `gfx.UseDocument` | `func() func() dom.Document` | Returns a lazy resolver for the owning `dom.Document`; call inside effects or event handlers and guard against `nil`. |
| `gfx.UseVisible` | `func() bool` | Returns whether the owning window or floating panel is currently visible and re-renders on `EventVisibilityChange`. |
| `gfx.UseAppMenuHosted` | `func() bool` | Reports whether an external OS shell hosts `AppMenu` and re-renders whenever host availability changes. |
| `gfx.UseAppMenu` | `func(menu.Menu)` | Binds a declarative application menu while mounted and clears it on unmount, skipping OS menu rebuilds when structure is unchanged. |
| `gfx.UseTray` | `func() tray.Tray` | Returns the bound `tray.Tray` (or `nil`) and re-renders if a tray is attached or replaced. |
| `gfx.UseTrayIcon` | `func(tray.Icon)` | Declaratively updates the bound tray's icon (no-op when unbound). |
| `gfx.UseTrayTitle` | `func(string)` | Declaratively updates the bound tray's title (no-op when unbound). |
| `gfx.UseTrayTooltip` | `func(string)` | Declaratively updates the bound tray's tooltip (no-op when unbound). |
| `gfx.UseTrayMenu` | `func(menu.Menu)` | Declaratively updates the bound tray's context menu, skipping OS rebuilds when structure is unchanged (no-op when unbound). |
