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
	"github.com/masterkeysrd/kite/term/ui"
)

// HomeRoute is the landing route.
type HomeRoute struct{}

// DetailsRoute shows one item.
type DetailsRoute struct {
	ID string
}

// AppStyle holds the styles of App.
type AppStyle struct {
	Panel st.Style
}

var appStyle = AppStyle{
	Panel: demoutil.PanelStyle.AlignItems(st.AlignCenter),
}

// App renders the stack navigation showcase.
var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	s := appStyle

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix: "flight",
		Title:    "Kite Stack Navigation Demo",
		Subtitle: "Push and pop routes on a flight navigation stack",
		Badge:    "KITE / FLIGHT",
	},
		ui.Box.Style(s.Panel,
			flight.Stack(flight.StackProps{
				InitialRoute: HomeRoute{},
				RenderRoute: func(r flight.Route) kx.Node {
					return RouteView.Props(RouteViewProps{Route: r})
				},
			}),
		),
	)
})

// RouteViewProps configures RouteView.
type RouteViewProps struct {
	Route flight.Route
}

// RouteView renders the screen that belongs to a route.
var RouteView = kx.FC("RouteView", func(p RouteViewProps) kx.Node {
	return kx.Fragment(
		kx.If(isHome(p.Route), func() kx.Node {
			return HomeView()
		}),
		kx.If(detailsID(p.Route) != "", func() kx.Node {
			return DetailsView.Props(DetailsViewProps{ID: detailsID(p.Route)})
		}),
	)
})

// HomeViewStyle holds the styles of HomeView.
type HomeViewStyle struct {
	Hint    st.Style
	Actions st.Style
	Open    st.Style
}

var homeViewStyle = HomeViewStyle{
	Hint:    demoutil.HintStyle.Margin(0, 0, 0, 0),
	Actions: demoutil.RowStyle,
	Open:    demoutil.BtnPrimaryStyle,
}

// HomeView is the landing screen.
var HomeView = kx.FC("HomeView", func(_ kx.NoProps) kx.Node {
	s := homeViewStyle
	nav := flight.UseNavigation()

	ui.UseKeyboard(func(e event.KeyEvent) {
		if e.MatchString("enter") {
			nav.Push(DetailsRoute{ID: "42"})
		}
	}, nav)

	return demoutil.SectionCard("flight-home", "Home Screen", "Route: /home",
		ui.Box.Style(s.Hint,
			kx.Text("Press 'Enter' or click below to push Details for Item #42."),
		),
		ui.Box.Style(s.Actions,
			ui.Button(ui.ButtonProps{
				OnPress: func() {
					nav.Push(DetailsRoute{ID: "42"})
				},
				Style: s.Open,
			},
				kx.Text(" View Details (ID: 42) "),
			),
		),
	)
})

// DetailsViewStyle holds the styles of DetailsView.
type DetailsViewStyle struct {
	Hint    st.Style
	Actions st.Style
	Back    st.Style
}

var detailsViewStyle = DetailsViewStyle{
	Hint:    demoutil.HintStyle.Margin(0, 0, 0, 0),
	Actions: demoutil.RowStyle,
	Back:    demoutil.BtnDangerStyle,
}

// DetailsViewProps configures DetailsView.
type DetailsViewProps struct {
	ID string
}

// DetailsView shows the details of one item.
var DetailsView = kx.FC("DetailsView", func(p DetailsViewProps) kx.Node {
	s := detailsViewStyle
	nav := flight.UseNavigation()

	ui.UseKeyboard(func(e event.KeyEvent) {
		if (e.MatchString("escape") || e.MatchString("esc")) && nav.CanPop() {
			nav.Pop()
		}
	}, nav)

	return demoutil.SectionCard(
		"flight-details",
		fmt.Sprintf("Details Screen (Item ID: %s)", p.ID),
		"Route: /details/:id",
		ui.Box.Style(s.Hint,
			kx.Text("You are viewing details of item #42. Press 'Esc' or click below to go back."),
		),
		kx.If(nav.CanPop(), func() kx.Node {
			return ui.Box.Style(s.Actions,
				ui.Button(ui.ButtonProps{
					OnPress: func() {
						nav.Pop()
					},
					Style: s.Back,
				},
					kx.Text(" Go Back Home (Esc) "),
				),
			)
		}),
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

	root := ui.CreateRoot(eng)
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

func isHome(r flight.Route) bool {
	_, ok := r.(HomeRoute)

	return ok
}

func detailsID(r flight.Route) string {
	if d, ok := r.(DetailsRoute); ok {
		return d.ID
	}

	return ""
}
