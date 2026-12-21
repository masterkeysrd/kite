---
title: Hooks
description: Bind keyboard shortcuts, track focus and viewport size, and control terminal host protocols from Kitex components.
platforms: [Terminal]
---

> Looking for port-neutral state, effect, context, or timer hooks? See [Kitex hooks](../kitex/hooks.md). Building a GFX app? See [GFX hooks](../gfx/hooks.md).

The `term/ui` package provides 13 Terminal-specific hooks for keyboard shortcuts, focus and environment state, terminal host protocols, and live DOM/host resolvers. Every `ui.Use*` hook follows the same [rules of hooks](../kitex/hooks.md#rules-of-hooks): call them unconditionally at the top level of a component's render function.

Effect setups run children before parents, in sibling order. Removed components clean up
synchronously, parent first, before any setup. Layout updates run all cleanups and then all
setups in the commit task. Passive updates run all cleanups and then setups in one macrotask;
the root drains pending passive work before another render.

## Keyboard shortcuts (`UseKey`, `UseKeyboard`)

<kite-example name="doc-kitex-usekey" title="Editor shortcuts" hint="Type q in the input, press Ctrl+S to save, then focus Save and press q."></kite-example>

`ui.UseKey(combo, handler, deps...)` listens for `event.EventKeyDown` on the document and invokes `handler` when `ke.MatchString(combo)` matches:

- **Default prevention:** `UseKey` skips events where `DefaultPrevented()` is already `true`. Focused controls such as `ui.Input` consume printable keys, so typing `q` in the input edits text instead of firing a `"q"` shortcut, while unhandled chords such as `"ctrl+s"` still fire.
- **Disabling without conditional calls:** Never wrap `UseKey` in an `if`. Pass `""` for `combo` or `nil` for `handler` to disable the binding cleanly while preserving hook order. `UseKey` automatically tracks `combo` and `handler == nil` in its dependency list, so toggling a binding on or off re-subscribes reactively.
- **Dependencies:** Pass any props, callbacks, or values captured by `handler` in `deps...` (stable state getters and setters do not need to be listed). `UseKey` panics if called outside a component's render phase.

For multi-key navigation or custom matching, use `ui.UseKeyboard(handler, deps...)`. It delivers every document `event.EventKeyDown` as a value `event.KeyEvent` — including keys already consumed by a focused input — so check `e.DefaultPrevented()` before acting, and keep `handler` non-nil:

```go
type PaletteProps struct {
	Open    bool
	OnClose func()
	OnMove  func(delta int)
}

var CommandPalette = kitex.FC("CommandPalette", func(p PaletteProps) kitex.Node {
	handleKey := func(e event.KeyEvent) {
		if !p.Open || e.DefaultPrevented() {
			return
		}
		switch {
		case e.MatchString("esc"):
			p.OnClose()
		case e.MatchString("j", "down"):
			p.OnMove(1)
		case e.MatchString("k", "up"):
			p.OnMove(-1)
		}
	}

	ui.UseKeyboard(handleKey, p.Open, p.OnClose, p.OnMove)

	if !p.Open {
		return kitex.Empty()
	}
	return ui.Box.Style(paletteStyle,
		kitex.Text("Use j/k or arrows to move, Esc to close"),
	)
})
```

## Focus and environment (`UseFocus`, `UseWindowFocus`, `UseViewportSize`, `UseColorScheme`)

### Element and window focus

- `ui.UseFocus(ref)` tracks whether a specific DOM element holds keyboard focus (`event.EventFocus` / `event.EventBlur`). Allocate the ref as `kitex.UseRef[dom.Element](nil)` so it matches the `kitex.Ref[dom.Element]` parameter type.
- `ui.UseWindowFocus()` starts at `true` and tracks `event.EventActivate` and
  `event.EventDeactivate` on `term.TerminalFrom(doc)`. This is the `*term.App` returned
  by `term.New`. It is both the application and the host of one document. Shutdown
  dispatches `stop` and then `close` on that app, without a quit vote. The concrete
  app's `OnStop` and `OnClose` register listeners for those events. Through
  `term.Terminal`, use `AddEventListener`.

```go
var SearchField = kitex.FC("SearchField", func(kitex.NoProps) kitex.Node {
	query, setQuery := kitex.UseState("")
	inputRef := kitex.UseRef[dom.Element](nil)

	fieldFocused := ui.UseFocus(inputRef)
	windowFocused := ui.UseWindowFocus()

	status := "Idle"
	switch {
	case !windowFocused:
		status = "Window inactive"
	case fieldFocused:
		status = "Editing"
	}

	return ui.Box.Style(columnStyle,
		ui.Input(ui.InputProps{
			Ref:           inputRef,
			Value:         query(),
			Placeholder:   "Filter tasks...",
			OnValueChange: setQuery,
		}),
		kitex.Text(status),
	)
})
```

### Viewport size and color scheme

For a one-time measurement on the host loop, `doc.Host().ViewportSize()` reports the terminal's
dimensions in cells without subscribing to resize events. Elements answer geometry queries directly:
`GetBoundingClientRect`, `GetClientRects`, `ClientWidth`, `ScrollHeight` and `ScrollIntoView`.

- `ui.UseViewportSize()` returns the terminal's current cell dimensions as a `geom.Size` (`Width` and `Height` are `float32`) and re-renders on `event.EventResize`. When only styling changes with width or height, prefer [media queries](styling.md#respond-to-viewport-size).
- `ui.UseColorScheme()` returns the host's preferred background appearance (`style.ColorSchemeDark`, `style.ColorSchemeLight`, or `style.ColorSchemeUnknown`) and re-renders when it changes. See [Preferred color scheme](styling.md#preferred-color-scheme) for how Kite detects the host preference and how to declare scheme-aware styles.

```go
var Workspace = kitex.FC("Workspace", func(kitex.NoProps) kitex.Node {
	size := ui.UseViewportSize()
	scheme := ui.UseColorScheme()

	mode := "unknown"
	switch scheme {
	case style.ColorSchemeDark:
		mode = "dark"
	case style.ColorSchemeLight:
		mode = "light"
	}

	return ui.Box.Style(rowStyle,
		kitex.If(size.Width >= 80, func() kitex.Node {
			return ui.Box.Style(sidebarStyle,
				kitex.Text("Files"),
			)
		}),
		ui.Box.Style(mainStyle,
			kitex.Textf("%dx%d (%s)", int(size.Width), int(size.Height), mode),
		),
	)
})
```

## Terminal protocols (`UseTitle`, `UseBell`, `UseProgressBar`, `UseProgramResume`)

These hooks talk to the terminal emulator through `term.Terminal`. Terminals that do not support a protocol treat the call as a no-op, so never rely on a host protocol as the only way to surface critical information.

### Window title and hardware bell

- `ui.UseTitle(initialTitle)` stores the title in component state, applies `initialTitle` after mount, and updates the terminal window title whenever you call the returned setter.
- `ui.UseBell()` returns a memoized `func()` callback that rings the terminal bell. Call `ui.UseBell()` during render and invoke the returned `bell()` inside an event handler or effect — **never during render**, or every re-render will ring the bell.

```go
var BuildRunner = kitex.FC("BuildRunner", func(kitex.NoProps) kitex.Node {
	title, setTitle := ui.UseTitle("Build: idle")
	bell := ui.UseBell()

	handleFinish := func() {
		setTitle("Build: passed")
		bell()
	}

	return ui.Box.Style(rowStyle,
		kitex.Text(title()),
		ui.Button(ui.ButtonProps{
			OnPress: handleFinish,
		}, kitex.Text("Finish build")),
	)
})
```

### Native progress bar

`ui.UseProgressBar()` returns a memoized `func(state term.ProgressBarState, percentage int)` callback to drive the terminal's native progress indicator. Available `term.ProgressBarState` values:

- `term.ProgressBarHide` — hide and clear the progress indicator.
- `term.ProgressBarNormal` — normal progress (`percentage` 0–100).
- `term.ProgressBarError` — error state (`percentage` 0–100).
- `term.ProgressBarIndeterminate` — indeterminate busy pulse.
- `term.ProgressBarPaused` — paused state (`percentage` 0–100).

Clear the indicator with `term.ProgressBarHide` when work finishes or the component unmounts:

```go
type DeployProps struct {
	Percent int
	Failed  bool
	Active  bool
}

var DeployProgress = kitex.FC("DeployProgress", func(p DeployProps) kitex.Node {
	setProgress := ui.UseProgressBar()

	kitex.UseEffectCleanup(func() func() {
		switch {
		case !p.Active:
			setProgress(term.ProgressBarHide, 0)
		case p.Failed:
			setProgress(term.ProgressBarError, p.Percent)
		case p.Percent == 0:
			setProgress(term.ProgressBarIndeterminate, 0)
		default:
			setProgress(term.ProgressBarNormal, p.Percent)
		}
		return func() {
			setProgress(term.ProgressBarHide, 0)
		}
	}, p.Active, p.Failed, p.Percent)

	return kitex.Textf("Deploying: %d%%", p.Percent)
})
```

### Program resume (OSC 7577)

`ui.UseProgramResume()` returns a memoized `func(resume *term.ProgramResume)` callback that registers or clears the command a supporting terminal can run to restore your app after a terminal restart. `term.ProgramResume` has two fields:

- `Args []string` — command and arguments to restart the program, starting with a bare command name or absolute path (required).
- `Dir string` — absolute working directory to resume in (optional; when empty, the terminal chooses one).

Pass `nil` on cleanup to clear the registered command:

```go
type SessionProps struct {
	SessionID string
	WorkDir   string
}

var SessionShell = kitex.FC("SessionShell", func(p SessionProps) kitex.Node {
	setResume := ui.UseProgramResume()

	kitex.UseEffectCleanup(func() func() {
		setResume(&term.ProgramResume{
			Args: []string{"myapp", "--resume", p.SessionID},
			Dir:  p.WorkDir,
		})
		return func() {
			setResume(nil)
		}
	}, p.SessionID, p.WorkDir)

	return kitex.Textf("Session %s", p.SessionID)
})
```

## DOM and host resolvers (`UseDocument`, `UseElement`, `UseTerminal`)

`UseDocument`, `UseElement`, and `UseTerminal` return **resolver functions** (`func() ...`) rather than direct references:

- A component's DOM node and host attachment are not guaranteed to exist during the initial render pass, and they detach when the component unmounts.
- Effects, event handlers, and background callbacks can safely capture the resolver function and call it later to read the live host, document, or mounted DOM node.
- Always check the resolved value for `nil` before using it.

`ui.UseTerminal()` gives access to the full [`term.Terminal`](backends-and-terminal.md#services-on-the-document) service surface — including `Clipboard()`, `Cursor()`, `Window()`, `Scheduler()`, `SetProgramStatus(...)`, and `ExecProcess(...)`.

Use `host.Clipboard().WriteText(text)` for plain text. For rich content,
pass a single `core/clipboard.Item` to `Write(item)`. Include `text/plain` for the
default terminal proxy. Each call replaces the whole clipboard; see the
[clipboard guide](../platforms/clipboard.md). Components that only need the clipboard
use `ui.UseClipboard()`, which returns the host's `term.Clipboard` and is `nil` while the
component is unmounted.

```go
var LogActions = kitex.FC("LogActions", func(kitex.NoProps) kitex.Node {
	getTerm := ui.UseTerminal()
	getDoc := ui.UseDocument()
	getNode := ui.UseElement()
	copied, setCopied := kitex.UseState(false)

	kitex.UseEffect(func() {
		node := getNode()
		if el, ok := node.(dom.Element); ok {
			el.ScrollTo(0, 0)
		}
	})

	handleCopy := kitex.UseAsync(func(ctx context.Context) {
		host := getTerm()
		doc := getDoc()
		if host == nil || doc == nil {
			return
		}
		if target := doc.GetElementByID("build-log"); target != nil {
			err := host.Clipboard().WriteText(target.TextContent()).Wait(ctx)
			setCopied(err == nil)
		}
	})

	label := "Copy log"
	if copied() {
		label = "Copied"
	}

	return ui.Box.Style(rowStyle,
		ui.Button(ui.ButtonProps{
			OnPress: handleCopy,
		}, kitex.Text(label)),
	)
})
```

## Hook reference

| Hook | Signature | Purpose |
| --- | --- | --- |
| `UseKey` | `ui.UseKey(combo string, handler func(), deps ...any)` | Run `handler` on unhandled keydown events matching `combo`; disable with `""` or `nil` |
| `UseKeyboard` | `ui.UseKeyboard(handler func(event.KeyEvent), deps ...any)` | Listen to all document keydown events; inspect `e.DefaultPrevented()` as needed |
| `UseFocus` | `ui.UseFocus(ref kitex.Ref[dom.Element]) bool` | Track whether the referenced element holds keyboard focus |
| `UseWindowFocus` | `ui.UseWindowFocus() bool` | Track whether the terminal window itself is focused |
| `UseViewportSize` | `ui.UseViewportSize() geom.Size` | Read reactive terminal viewport dimensions in cells |
| `UseColorScheme` | `ui.UseColorScheme() style.ColorScheme` | Read reactive host dark/light background preference |
| `UseTitle` | `ui.UseTitle(initialTitle string) (func() string, func(string))` | Manage and sync the terminal window title |
| `UseBell` | `ui.UseBell() func()` | Return a memoized callback that rings the terminal bell |
| `UseProgressBar` | `ui.UseProgressBar() func(state term.ProgressBarState, percentage int)` | Return a memoized callback that updates the native progress bar |
| `UseProgramResume` | `ui.UseProgramResume() func(resume *term.ProgramResume)` | Return a memoized callback that registers or clears OSC 7577 resume metadata |
| `UseDocument` | `ui.UseDocument() func() dom.Document` | Return a resolver for the mounted `dom.Document` (`nil` before mount / after unmount) |
| `UseElement` | `ui.UseElement() func() dom.Node` | Return a resolver for the component's first mounted `dom.Node` (`nil` if unmounted/empty) |
| `UseTerminal` | `ui.UseTerminal() func() term.Terminal` | Return a resolver for the host `term.Terminal` (`nil` before mount / after unmount) |
| `UseClipboard` | `ui.UseClipboard() term.Clipboard` | Return the host's W3C clipboard, the same object on every render (`nil` while unmounted) |
