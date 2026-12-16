---
title: Hooks
description: Bind keyboard shortcuts, track focus and viewport size, and control terminal host protocols from Kitex components.
platforms: [Terminal]
---

> Looking for port-neutral state, effect, context, or timer hooks? See [Kitex hooks](../kitex/hooks.md). Building a GFX app? See [GFX hooks](../gfx/hooks.md).

The `term` package provides 13 Terminal-specific hooks for keyboard shortcuts, focus and environment state, terminal host protocols, and live DOM/host resolvers. Every `term.Use*` hook follows the same [rules of hooks](../kitex/hooks.md#rules-of-hooks): call them unconditionally at the top level of a component's render function.

Effect setups run children before parents, in sibling order. Removed components clean up
synchronously, parent first, before any setup. Layout updates run all cleanups and then all
setups in the commit task. Passive updates run all cleanups and then setups in one macrotask;
the root drains pending passive work before another render.

## Keyboard shortcuts (`UseKey`, `UseKeyboard`)

<kite-example name="doc-kitex-usekey" title="Editor shortcuts" hint="Type q in the input, press Ctrl+S to save, then focus Save and press q."></kite-example>

`term.UseKey(combo, handler, deps...)` listens for `event.EventKeyDown` on the document and invokes `handler` when `ke.MatchString(combo)` matches:

- **Default prevention:** `UseKey` skips events where `DefaultPrevented()` is already `true`. Focused controls such as `term.Input` consume printable keys, so typing `q` in the input edits text instead of firing a `"q"` shortcut, while unhandled chords such as `"ctrl+s"` still fire.
- **Disabling without conditional calls:** Never wrap `UseKey` in an `if`. Pass `""` for `combo` or `nil` for `handler` to disable the binding cleanly while preserving hook order. `UseKey` automatically tracks `combo` and `handler == nil` in its dependency list, so toggling a binding on or off re-subscribes reactively.
- **Dependencies:** Pass any props, callbacks, or values captured by `handler` in `deps...` (stable state getters and setters do not need to be listed). `UseKey` panics if called outside a component's render phase.

For multi-key navigation or custom matching, use `term.UseKeyboard(handler, deps...)`. It delivers every document `event.EventKeyDown` as a value `event.KeyEvent` — including keys already consumed by a focused input — so check `e.DefaultPrevented()` before acting, and keep `handler` non-nil:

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

	term.UseKeyboard(handleKey, p.Open, p.OnClose, p.OnMove)

	if !p.Open {
		return kitex.Empty()
	}
	return term.Box.Style(paletteStyle,
		kitex.Text("Use j/k or arrows to move, Esc to close"),
	)
})
```

## Focus and environment (`UseFocus`, `UseWindowFocus`, `UseViewportSize`, `UseColorScheme`)

### Element and window focus

- `term.UseFocus(ref)` tracks whether a specific DOM element holds keyboard focus (`event.EventFocus` / `event.EventBlur`). Allocate the ref as `kitex.UseRef[dom.Element](nil)` so it matches the `kitex.Ref[dom.Element]` parameter type.
- `term.UseWindowFocus()` returns a reactive `bool` (initially `true`) that updates on terminal `event.EventWindowFocus` and `event.EventWindowBlur` events.

```go
var SearchField = kitex.FC("SearchField", func(kitex.NoProps) kitex.Node {
	query, setQuery := kitex.UseState("")
	inputRef := kitex.UseRef[dom.Element](nil)

	fieldFocused := term.UseFocus(inputRef)
	windowFocused := term.UseWindowFocus()

	status := "Idle"
	switch {
	case !windowFocused:
		status = "Window inactive"
	case fieldFocused:
		status = "Editing"
	}

	return term.Box.Style(columnStyle,
		term.Input(term.InputProps{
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

- `term.UseViewportSize()` returns the terminal's current cell dimensions as a `geom.Size` (`Width` and `Height` are `float32`) and re-renders on `event.EventResize`. When only styling changes with width or height, prefer [media queries](styling.md#respond-to-viewport-size).
- `term.UseColorScheme()` returns the host's preferred background appearance (`style.ColorSchemeDark`, `style.ColorSchemeLight`, or `style.ColorSchemeUnknown`) and re-renders when it changes. See [Preferred color scheme](styling.md#preferred-color-scheme) for how Kite detects the host preference and how to declare scheme-aware styles.

```go
var Workspace = kitex.FC("Workspace", func(kitex.NoProps) kitex.Node {
	size := term.UseViewportSize()
	scheme := term.UseColorScheme()

	mode := "unknown"
	switch scheme {
	case style.ColorSchemeDark:
		mode = "dark"
	case style.ColorSchemeLight:
		mode = "light"
	}

	return term.Box.Style(rowStyle,
		kitex.If(size.Width >= 80, func() kitex.Node {
			return term.Box.Style(sidebarStyle,
				kitex.Text("Files"),
			)
		}),
		term.Box.Style(mainStyle,
			kitex.Textf("%dx%d (%s)", int(size.Width), int(size.Height), mode),
		),
	)
})
```

## Terminal protocols (`UseTitle`, `UseBell`, `UseProgressBar`, `UseProgramResume`)

These hooks talk to the terminal emulator through `term.Terminal`. Terminals that do not support a protocol treat the call as a no-op, so never rely on a host protocol as the only way to surface critical information.

### Window title and hardware bell

- `term.UseTitle(initialTitle)` stores the title in component state, applies `initialTitle` after mount, and updates the terminal window title whenever you call the returned setter.
- `term.UseBell()` returns a memoized `func()` callback that rings the terminal bell. Call `term.UseBell()` during render and invoke the returned `bell()` inside an event handler or effect — **never during render**, or every re-render will ring the bell.

```go
var BuildRunner = kitex.FC("BuildRunner", func(kitex.NoProps) kitex.Node {
	title, setTitle := term.UseTitle("Build: idle")
	bell := term.UseBell()

	handleFinish := func() {
		setTitle("Build: passed")
		bell()
	}

	return term.Box.Style(rowStyle,
		kitex.Text(title()),
		term.Button(term.ButtonProps{
			OnPress: handleFinish,
		}, kitex.Text("Finish build")),
	)
})
```

### Native progress bar

`term.UseProgressBar()` returns a memoized `func(state term.ProgressBarState, percentage int)` callback to drive the terminal's native progress indicator. Available `term.ProgressBarState` values:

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
	setProgress := term.UseProgressBar()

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

`term.UseProgramResume()` returns a memoized `func(resume *term.ProgramResume)` callback that registers or clears the command a supporting terminal can run to restore your app after a terminal restart. `term.ProgramResume` has two fields:

- `Args []string` — command and arguments to restart the program, starting with a bare command name or absolute path (required).
- `Dir string` — absolute working directory to resume in (optional; when empty, the terminal chooses one).

Pass `nil` on cleanup to clear the registered command:

```go
type SessionProps struct {
	SessionID string
	WorkDir   string
}

var SessionShell = kitex.FC("SessionShell", func(p SessionProps) kitex.Node {
	setResume := term.UseProgramResume()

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

`term.UseTerminal()` gives access to the full [`term.Terminal`](backends-and-terminal.md#services-on-the-document) service surface — including `Clipboard()`, `Cursor()`, `Window()`, `Scheduler()`, `SetProgramStatus(...)`, and `ExecProcess(...)`.

```go
var LogActions = kitex.FC("LogActions", func(kitex.NoProps) kitex.Node {
	getTerm := term.UseTerminal()
	getDoc := term.UseDocument()
	getNode := term.UseElement()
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
			_, err := host.Clipboard().WriteText(ctx, target.TextContent()).Await(ctx)
			setCopied(err == nil)
		}
	})

	label := "Copy log"
	if copied() {
		label = "Copied"
	}

	return term.Box.Style(rowStyle,
		term.Button(term.ButtonProps{
			OnPress: handleCopy,
		}, kitex.Text(label)),
	)
})
```

## Hook reference

| Hook | Signature | Purpose |
| --- | --- | --- |
| `UseKey` | `term.UseKey(combo string, handler func(), deps ...any)` | Run `handler` on unhandled keydown events matching `combo`; disable with `""` or `nil` |
| `UseKeyboard` | `term.UseKeyboard(handler func(event.KeyEvent), deps ...any)` | Listen to all document keydown events; inspect `e.DefaultPrevented()` as needed |
| `UseFocus` | `term.UseFocus(ref kitex.Ref[dom.Element]) bool` | Track whether the referenced element holds keyboard focus |
| `UseWindowFocus` | `term.UseWindowFocus() bool` | Track whether the terminal window itself is focused |
| `UseViewportSize` | `term.UseViewportSize() geom.Size` | Read reactive terminal viewport dimensions in cells |
| `UseColorScheme` | `term.UseColorScheme() style.ColorScheme` | Read reactive host dark/light background preference |
| `UseTitle` | `term.UseTitle(initialTitle string) (func() string, func(string))` | Manage and sync the terminal window title |
| `UseBell` | `term.UseBell() func()` | Return a memoized callback that rings the terminal bell |
| `UseProgressBar` | `term.UseProgressBar() func(state term.ProgressBarState, percentage int)` | Return a memoized callback that updates the native progress bar |
| `UseProgramResume` | `term.UseProgramResume() func(resume *term.ProgramResume)` | Return a memoized callback that registers or clears OSC 7577 resume metadata |
| `UseDocument` | `term.UseDocument() func() dom.Document` | Return a resolver for the mounted `dom.Document` (`nil` before mount / after unmount) |
| `UseElement` | `term.UseElement() func() dom.Node` | Return a resolver for the component's first mounted `dom.Node` (`nil` if unmounted/empty) |
| `UseTerminal` | `term.UseTerminal() func() term.Terminal` | Return a resolver for the host `term.Terminal` (`nil` before mount / after unmount) |
