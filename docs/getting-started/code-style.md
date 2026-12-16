---
title: Writing Kite code
description: Structure your components so they read top-down, like a React component or a styled HTML page.
platforms: [Terminal, GFX]
---

Kite lets you build UI two ways: reactively with Kitex function components, or imperatively by
building element trees and wiring events yourself. This page shows how to lay out both so your
code stays easy to read as an app grows.

The idea is simple. Every component answers three questions, in this order:

1. **What does it look like?** Its styles, the way a CSS file sits next to your markup.
2. **What is it made of?** The tree it builds.
3. **What does it do?** How it reacts to input.

Anything else, such as data helpers, goes below the component. That way you can read a file from
top to bottom without jumping around.

The examples import `gfx/ui` as `ui` for Kitex and `gfx` for the runtime. Terminal code uses
`term/ui` and `term` respectively. Each port has its own `element` and `style` packages.

## Organizing a file

Put each component together with its styles and props, then the components it uses, then plain
helpers at the end:

```go
type TaskListStyle struct{ ... } // how TaskList looks
var taskListStyle = ...

type TaskListProps struct{ ... } // what TaskList takes
var TaskList = kitex.FC(...)      // TaskList itself

type TaskRowStyle struct{ ... }  // then TaskRow, in the same order
...

func toggled(...) []Task { ... } // helpers last
```

If several components share colors, radii or spacing, pull those into package-level variables
(or a small `theme` package) instead of repeating the same values in each style.

## Styling a component

Give each component a style struct named after it, like `TaskRowStyle`. Think of it as the CSS for
that component: each field is a slot for one part of it.

```go
// TaskRowStyle holds the styles of TaskRow.
type TaskRowStyle struct {
	Row, Label, Done, Remove style.Style
}

var taskRowStyle = TaskRowStyle{
	Row: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		ColumnGap(8),

	Label: style.S().Flex(1, 1, style.Px(0)),
	Done:  style.S().Flex(1, 1, style.Px(0)).Color(muted),

	Remove: style.S().Padding(2, 8).Color(muted),
}
```

A few tips:

- **Name slots by what they are, not how they look.** `Label` and `Done` still make sense after a
  redesign; `Gray` and `Bold` don't.
- **Give each visual state its own slot.** A finished task uses `Done` instead of `Label`. Pick the
  slot in the component rather than building styles on the fly.
- **Let the style system handle interaction.** Use `Hover`, `FocusVisible` and `Media(dark, ...)`
  instead of tracking hover, focus or the color scheme in your own state.
- **One property per line** once a slot has more than two. It keeps diffs small.

At the top of the component, bind the struct to a short name (`s := taskRowStyle`) so the tree
stays compact.

### Letting callers restyle a component

If a component is meant to be reused, give it a `Style` prop, just like a built-in element has.
Merge it into the root slot so the caller's properties win:

```go
type TaskRowProps struct {
	Key   string
	Style style.Style
	// ...
}

// in TaskRow:
return ui.Box.Style(s.Row.Merge(p.Style), ...)
```

That is all a caller needs. The style struct stays an internal detail of the component, so you
can rename or add slots without breaking anyone.

## Reactive components (Kitex)

A Kitex component reads like a React function component. Inside the body, go in this order:

1. The style alias.
2. Hooks (`UseState`, `UseRef`, `UseEffect`, …).
3. Values derived from props and state.
4. Event handlers.
5. A single `return` that describes the whole tree.

```go
// TaskList shows tasks that can be toggled and removed.
var TaskList = kitex.FC("TaskList", func(p TaskListProps) kitex.Node {
	s := taskListStyle
	tasks, setTasks := kitex.UseState(p.Initial)

	toggle := func(id string) {
		setTasks(toggled(tasks(), id))
	}

	remove := func(id string) {
		setTasks(without(tasks(), id))
	}

	return ui.Box.Style(s.List,
		kitex.If(len(tasks()) == 0, func() kitex.Node {
			return ui.Box.Style(s.Empty,
				kitex.Text("Nothing to do."),
			)
		}),
		kitex.Map(tasks(), func(t Task, _ int) kitex.Node {
			return TaskRow.Props(TaskRowProps{
				Key:      t.ID,
				Task:     t,
				OnToggle: toggle,
				OnRemove: remove,
			})
		}),
	)
})
```

### Write handlers as small functions

Give every handler a body on its own lines, and leave a blank line between handlers. Don't
squeeze them onto one line, even when the body is a single call: a column of
`x := func() { ... }` one-liners is hard to scan, and each one has to be reformatted the moment
it grows a second statement.

```go
// Instead of
toggle := func(id int) { dispatch(action{Kind: "toggle", ID: id}) }
remove := func(id int) { dispatch(action{Kind: "remove", ID: id}) }

// write
toggle := func(id int) {
	dispatch(action{Kind: "toggle", ID: id})
}

remove := func(id int) {
	dispatch(action{Kind: "remove", ID: id})
}
```

The same applies to handlers passed inline, such as `OnPress(func() { ... })`.

### Keep logic out of props

Props should only *name* things: values, styles and handlers. If a prop needs an `if` or more
than one statement, give it a name above the `return`:

```go
// Instead of
ui.TextInput(ui.TextInputProps{
	OnKeyDown: func(e *event.KeyEvent) {
		if e.MatchString("enter") {
			e.PreventDefault()
			add()
		}
	},
})

// write, above the return
submitOnEnter := func(e *event.KeyEvent) {
	if e.MatchString("enter") {
		e.PreventDefault()
		add()
	}
}

// and in the tree
ui.TextInput(ui.TextInputProps{OnKeyDown: submitOnEnter})
```

The only inline functions in a tree are the render closures you pass to `kitex.Map` and
`kitex.If`.

### Keep components small

A parent should read like an outline of its children. Split a component when:

- its `return` no longer fits on one screen;
- its style struct has slots for unrelated parts (a header, a form, a list, a footer);
- part of the tree has state or handlers that nothing else uses.

```go
return ui.Box.Style(s.Page,
	Header.Props(HeaderProps{Title: "Todo list"}),
	NewTask.Props(NewTaskProps{OnAdd: add}),
	FilterBar.Props(FilterBarProps{Active: m.Filter, OnSelect: setFilter}),
	TaskList.Props(TaskListProps{Tasks: visible, OnToggle: toggle}),
	Footer.Props(FooterProps{Remaining: remaining, OnClear: clearDone}),
)
```

**Put state in the lowest component that uses it.** The text of a "new task" input only matters
to the input row, so `NewTask` owns it with `UseState` and reports the result through an
`OnAdd(text)` prop. Parents pass data down and receive `On*` callbacks back up.

Remember that a component's state lives only as long as the component is mounted. If you move
state into a component that is shown inside `kitex.If` (a dialog, a popover), it starts fresh
every time it opens. When it should survive, keep the state one level up.

**Lists work the same way.** Pass the named handler to an item component and let the item call
it with its own data (`p.OnToggle(p.Task.ID)`), as `TaskList` does above. That keeps the `Map`
closure down to a single `return`.

### Keep conditions and loops in the tree

When you read the `return`, you should see every branch where it renders. Kitex has helpers for
that: `kitex.If`, `kitex.IfElse` / `kitex.IfElseFn`, `kitex.Map` and `kitex.Fragment`.

| Instead of | Write |
|---|---|
| `var n kitex.Node; if ok { n = ... }`, then `n` in the tree | `kitex.If(ok, func() kitex.Node { ... })` |
| A `for` loop that appends to `[]kitex.Node` | `kitex.Map(items, func(it T, i int) kitex.Node { ... })` |
| Building a slice of children and spreading it with `...` | Write the children inline; group with `kitex.Fragment` |

Picking a style from state (`label := s.Label`, or `s.Done` when the task is done) is just a
derived value, so it's fine above the `return`.

### Reach for a component, not a render function

When you are about to write `func renderRow(...) kitex.Node`, make it a `kitex.FC` instead. You
get a lot for free:

- it can use hooks;
- Kitex skips it when its props haven't changed;
- lists reconcile it by `Key`;
- it shows up by name in DevTools.

Short closures passed to `kitex.Map` or `kitex.If` are fine. Helpers below the component should
work on data, not return nodes:

```go
func toggled(tasks []Task, id string) []Task {
	out := slices.Clone(tasks)
	for i := range out {
		if out[i].ID == id {
			out[i].Done = !out[i].Done
		}
	}
	return out
}
```

Treat state as read-only: clone it, change the copy, then set it. Changing the slice that
`tasks()` returned would modify state behind Kitex's back.

## Imperative components

Imperative code reads like a small web page: the CSS, then the HTML with `id`s on the parts you
care about, then a script that wires them up.

1. **Styles.**
2. **The tree**, built with the element constructors. Grab the nodes you'll need later with
   `.Ref(&x)`.
3. **Behavior**, attached to those refs.

```go
// Counter builds a counter with increment and reset buttons.
func Counter() *element.BoxElement {
	s := counterStyle
	var (
		value      *element.TextElement
		inc, reset *element.ButtonElement
	)

	root := element.Box(s.Card,
		element.Text(s.Value, "0").Ref(&value),
		element.Box(s.Actions,
			element.Button(s.Button, "+1").Ref(&inc),
			element.Button(s.Button, "Reset").Ref(&reset),
		),
	)

	count := 0
	show := func() {
		value.SetTextf("%d", count)
	}

	inc.OnPress(func() {
		count++
		show()
	})

	reset.OnPress(func() {
		count = 0
		show()
	})

	return root
}
```

Some habits that keep imperative code tidy:

- **Declare all refs in one `var` block** before the tree, so you can see what the script touches.
- **Build the tree in one expression.** Mixing `AppendChild` calls with event wiring makes the
  structure hard to see.
- **Attach handlers after the tree**, not inside the constructor chain.
- **Update through refs** (`SetText`, `SetStyle`) instead of rebuilding parts of the tree.
- **Clean up after yourself.** Register document-level listeners in `OnConnect` and remove them in
  `OnDisconnect`.
- **Return the concrete type** (`*element.BoxElement`) rather than `dom.Element`, so callers keep
  the chainable methods. The exception is an app's entry point (`App`), which returns
  `dom.Element` or `kitex.Node`.

## Mixing the two

Pick one approach per component. They meet at two well-defined points:

- **Kitex calling into an element.** Some things have no prop, like moving focus or selecting
  text. Use `kitex.UseRef` with the element's `Ref` prop, and read the ref in `UseLayoutEffect`,
  never while rendering.
- **An imperative tree hosting Kitex.** Mount a root on one of its elements with
  `ui.CreateRoot(el)` or `ui.CreateRootIn(el)`. Retain the root for updates and unmount.

## Line length

Aim for lines of about 100 columns. When a style chain gets long, put one call per line, as in
the examples above.

Props work like the attributes of an HTML opening tag, so they stay on the same line as the
constructor. If they don't fit, break inside the braces with one field per line, but never move
the props literal to a line of its own. Children always go on their own lines below, even a
single `kitex.Text`.

When the only prop is the style, use the tag's `.Style` shortcut instead of a props literal. It
reads like a styled tag and keeps the line short:

```go
// Only a style: use .Style.
return ui.Box.Style(s.Empty,
	kitex.Text("Nothing here."),
)

// Not this: a props literal that only sets Style.
return ui.Box(ui.BoxProps{Style: s.Empty},
	kitex.Text("Nothing here."),
)

// Short props: everything on the opening line.
return ui.Button(ui.ButtonProps{ID: "add", OnPress: add},
	kitex.Text("Add"),
)

// Long props: break inside the literal.
return ui.Box(ui.BoxProps{
	ID:    "empty",
	Style: s.Empty,
},
	kitex.Text("Nothing here."),
)

// Not this: the props on a line of their own.
return ui.Box(
	ui.BoxProps{ID: "empty", Style: s.Empty},
	kitex.Text("Nothing here."),
)
```
