---
title: "Flight: move between screens"
---

Use `extras/flight` when **Back** should mean “return to the previous destination.” For a temporary confirmation over the current screen, an overlay may be a better fit.

## Define destinations as data

`flight.Route` accepts a Go value. There is no path matcher or parameter parser: carry the parameters in fields. A stack requires both a non-nil initial route and a renderer. Here `inbox` and `message` are the two screen components.

<div class="doc-split">
<div class="doc-split-code">

```go
type InboxRoute struct{}
type MessageRoute struct{ ID string }

var inbox = kitex.FC("Inbox", func(kitex.NoProps) kitex.Node {
	nav := flight.UseNavigation()
	messages := []string{"Build passed", "Review requested"}
	rows := kitex.Map(messages, func(id string, _ int) kitex.Node {
		read := action("Read message", func() { nav.Push(MessageRoute{ID: id}) })
		return kitex.Box(kitex.BoxProps{Key: id, Style: buttonRowStyle}, kitex.Text(id), read)
	})
	return kitex.Box.Style(columnStyle, kitex.Text("Inbox"), rows)
})
var message = kitex.FC("Message", func(p MessageRoute) kitex.Node {
	nav := flight.UseNavigation()
	return kitex.Box.Style(columnStyle, kitex.Text("Message: "+p.ID), action("← Back", func() { nav.Pop() }))
})

func inboxStack() kitex.Node {
	render := func(r flight.Route) kitex.Node {
		switch p := r.(type) {
		case InboxRoute:
			return inbox()
		case MessageRoute:
			return message.Props(p)
		default:
			return kitex.Text("Unknown destination")
		}
	}
	return flight.Stack(flight.StackProps{InitialRoute: InboxRoute{}, RenderRoute: render})
}
```

</div>
<div class="doc-split-preview">

<kite-demo name="doc-flight" title="Inbox navigation" hint="Read a message and go back."></kite-demo>

</div>
</div>

## Choose what Back should do

Inside a screen component call `nav := flight.UseNavigation()`. Call its methods from event handlers, not during render. For example, an inbox row for `id` can return:

```go
return kitex.Button(kitex.ButtonProps{
    OnPress: func() { nav.Push(MessageRoute{ID: id}) },
}, kitex.Text("Read message"))
```

| Operation | Use it when… |
| --- | --- |
| `Push(route)` | The reader should be able to return here. |
| `Pop()` | Back should reveal the previous route. At the root it's a no-op. |
| `CanPop()` | You need to decide whether to offer Back. |
| `Replace(route)` | A completed step should not remain in history. |
| `Reset(route)` | A new session should start with a single destination. |

## Keep shared data above the stack

Only the active route is rendered. Flight installs a focus scope for that view and removes it when the active route changes. You don't need to disable every control on the previous screen. Route history is not a cache of mounted components: put drafts or records that must survive navigation in a provider above the stack, and pass IDs in routes.

[Build a list and detail screen →](../../website/src/content/docs/learn/tutorial-task-manager.mdx#step-6-navigate-between-screens-with-flight)
