package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	"github.com/masterkeysrd/kite/flight"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
)

type HomeRoute struct{}
type DetailsRoute struct {
	ID string
}

var HomeView = kx.FC("HomeView", func(_ kx.NoProps) kx.Node {
	nav := flight.UseNavigation()

	term.UseKeyboard(func(e event.KeyEvent) {
		if e.MatchString("enter") {
			nav.Push(DetailsRoute{ID: "42"})
		}
	}, nav)

	return demoutil.SectionCard("flight-home", "Home Screen", "Route: /home",
		term.Box.Style(demoutil.HintStyle.Margin(0, 0, 0, 0),
			kx.Text("Press 'Enter' or click below to push Details for Item #42.")),
		term.Box.Style(demoutil.RowStyle,
			term.Button(term.ButtonProps{
				OnPress: func() { nav.Push(DetailsRoute{ID: "42"}) },
				Style:   demoutil.BtnPrimaryStyle,
			}, kx.Text(" View Details (ID: 42) ")),
		),
	)
})

var DetailsView = kx.FC("DetailsView", func(props struct{ ID string }) kx.Node {
	nav := flight.UseNavigation()

	term.UseKeyboard(func(e event.KeyEvent) {
		if (e.MatchString("escape") || e.MatchString("esc")) && nav.CanPop() {
			nav.Pop()
		}
	}, nav)

	return demoutil.SectionCard("flight-details", fmt.Sprintf("Details Screen (Item ID: %s)", props.ID), "Route: /details/:id",
		term.Box.Style(demoutil.HintStyle.Margin(0, 0, 0, 0),
			kx.Text("You are viewing details of item #42. Press 'Esc' or click below to go back.")),
		kx.If(nav.CanPop(), func() kx.Node {
			return term.Box.Style(demoutil.RowStyle,
				term.Button(term.ButtonProps{
					OnPress: func() { nav.Pop() },
					Style:   demoutil.BtnDangerStyle,
				}, kx.Text(" Go Back Home (Esc) ")),
			)
		}),
	)
})

var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix: "flight",
		Title:    "Kite Stack Navigation Demo",
		Subtitle: "Push and pop routes on a flight navigation stack",
		Badge:    "KITE / FLIGHT",
	},
		term.Box.Style(demoutil.PanelStyle.AlignItems(st.AlignCenter),
			flight.Stack(flight.StackProps{
				InitialRoute: HomeRoute{},
				RenderRoute: func(r flight.Route) kx.Node {
					switch route := r.(type) {
					case HomeRoute:
						return HomeView()
					case DetailsRoute:
						return DetailsView.Props(struct{ ID string }{ID: route.ID})
					default:
						return term.Box(term.BoxProps{})
					}
				},
			}),
		),
	)
})

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := term.New(b)

	kx.EnableDevMode = true

	root := term.CreateRoot(eng)
	defer root.Unmount()
	root.Render(demoutil.KitexWithExitBar(App(),
		demoutil.H("Tab", "focus"),
		demoutil.H("Ctrl+Shift+C", "pick"),
		demoutil.H("q / Ctrl+C", "quit"),
	))

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "q", "ctrl+c")
	defer cancel()

	insp, err := devtools.Install(eng, devtools.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	kitexdt.Register(insp)

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
