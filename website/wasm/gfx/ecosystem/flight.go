package ecosystem

import (
	"github.com/masterkeysrd/kite/flight"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:   "doc-flight",
		Width:  280,
		Height: 126,
		Node:   InboxStack,
	})
}

//snippet:start doc-flight
type InboxRoute struct{}

type MessageRoute struct {
	ID string
}

var Inbox = kitex.FC("Inbox", func(kitex.NoProps) kitex.Node {
	nav := flight.UseNavigation()
	messages := []string{"Build passed", "Review requested"}

	rows := kitex.Map(messages, func(id string, _ int) kitex.Node {
		read := gfx.Button(gfx.ButtonProps{
			Style:   demo.Default.Button,
			OnPress: func() { nav.Push(MessageRoute{ID: id}) },
		}, kitex.Text("Read message"))

		return gfx.View(
			gfx.ViewProps{Key: id, Style: demo.Default.ButtonRow},
			kitex.Text(id),
			read,
		)
	})

	return gfx.View.Style(demo.Default.Column(), kitex.Text("Inbox"), rows)
})

var Message = kitex.FC("Message", func(p MessageRoute) kitex.Node {
	nav := flight.UseNavigation()

	return gfx.View.Style(demo.Default.Column(),
		kitex.Text("Message: "+p.ID),
		gfx.Button(gfx.ButtonProps{
			Style:   demo.Default.Button,
			OnPress: func() { nav.Pop() },
		}, kitex.Text("← Back")),
	)
})

var InboxStack = kitex.FC("InboxStack", func(_ kitex.NoProps) kitex.Node {
	render := func(r flight.Route) kitex.Node {
		switch p := r.(type) {
		case InboxRoute:
			return Inbox()
		case MessageRoute:
			return Message.Props(p)
		default:
			return kitex.Text("Unknown destination")
		}
	}

	return flight.Stack(flight.StackProps{
		InitialRoute: InboxRoute{},
		RenderRoute:  render,
	})
})

//snippet:end
