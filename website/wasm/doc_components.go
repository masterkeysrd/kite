//go:build js && wasm

package main

import (
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/extras/flight"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/stage"
	"github.com/masterkeysrd/kite/style"
)

func action(label string, press func()) kitex.Node {
	return kitex.Button(kitex.ButtonProps{Style: buttonStyle, OnPress: press}, kitex.Text(label))
}

type CardProps struct{ Title string }

var card = kitex.FCC("Card", func(p CardProps, children ...kitex.Node) kitex.Node {
	heading := kitex.Box.Style(sectionLabelStyle.Margin(0), kitex.Text(p.Title))
	return kitex.Box.Style(columnStyle, heading, kitex.Fragment(children...))
})

var taskCard = kitex.FC("TaskCard", func(kitex.NoProps) kitex.Node {
	items, setItems := kitex.UseState([]string{"Build", "Test", "Ship"})
	rotate := func() {
		current := items()
		last := len(current) - 1
		setItems(append([]string{current[last]}, current[:last]...))
	}
	return card.Props(CardProps{Title: "Tasks"}, kitex.Map(items(), func(item string, _ int) kitex.Node {
		return kitex.Box(kitex.BoxProps{Key: item}, kitex.Text(item))
	}), action("Reorder", rotate))
})

var refSearch = kitex.FC("Search", func(kitex.NoProps) kitex.Node {
	inputRef := kitex.UseRef[*element.InputElement](nil)
	return kitex.Box.Style(columnStyle,
		kitex.Input(kitex.InputProps{Ref: inputRef, Placeholder: "Search tasks", Style: inputStyle}),
		action("Focus input", func() {
			if inputRef.Current != nil {
				inputRef.Current.Focus()
			}
		}),
	)
})

var counter = kitex.FC("Counter", func(kitex.NoProps) kitex.Node {
	count, setCount := kitex.UseState(0)
	return kitex.Box.Style(columnStyle, kitex.Textf("Count: %d", count()), kitex.Box.Style(buttonRowStyle,
		action("Increment", func() { setCount.Update(func(n int) int { return n + 1 }) }),
		action("Reset", func() { setCount(0) }),
	))
})

type Theme struct {
	Dark   bool
	Toggle func()
}

var theme = kitex.CreateContext(Theme{})
var themeChoice = kitex.FC("ThemeChoice", func(kitex.NoProps) kitex.Node {
	t := kitex.UseContext(theme)
	name := "Light"
	if t.Dark {
		name = "Dark"
	}
	return kitex.Box.Style(columnStyle, kitex.Text("Theme: "+name), action("Change theme", t.Toggle))
})
var themePanel = kitex.FC("ThemePanel", func(kitex.NoProps) kitex.Node {
	dark, setDark := kitex.UseState(false)
	toggle := kitex.UseCallback(func() { setDark.Update(func(old bool) bool { return !old }) })
	return theme.Provider(Theme{Dark: dark(), Toggle: toggle}, themeChoice())
})

var trailPreview = kitex.FC("Progress", func(kitex.NoProps) kitex.Node {
	steps := []string{"lint", "build", "test"}
	completed, setCompleted := kitex.UseState(0)
	n := completed()
	current := "All steps complete"
	if n < len(steps) {
		current = "Working on " + steps[n] + "…"
	}
	history := kitex.Map(steps[:n], func(name string, _ int) kitex.Node {
		return kitex.Box(kitex.BoxProps{Key: name, Style: mutedTextStyle}, kitex.Text("Done: "+name))
	})
	complete := kitex.Button(kitex.ButtonProps{
		Style: primaryButtonStyle, Disabled: n == len(steps),
		OnPress: func() { setCompleted(n + 1) },
	}, kitex.Text("Complete step"))
	return kitex.Box.Style(demoContainerStyle, history,
		kitex.Box.Style(style.S().BorderTop(true), kitex.Text(current)),
		kitex.Box.Style(buttonRowStyle,
			complete,
			action("Reset", func() { setCompleted(0) }),
		),
	)
})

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

func taskStage() kitex.Node {
	s := stage.New()
	s.Register("Task actions", []stage.Scene{{
		Name: "Submit button",
		Render: func(c *stage.Context) kitex.Node {
			label := c.Text("Label", "Save task")
			disabled := c.Bool("Disabled", false)
			priority := c.Select("Priority", []string{"Normal", "High"}, "Normal")
			return kitex.Button(kitex.ButtonProps{
				Style:    primaryButtonStyle,
				Disabled: disabled,
				OnPress:  func() { c.Log("Submitted: " + priority) },
			}, kitex.Text(label))
		},
	}})
	return s.Root()
}
