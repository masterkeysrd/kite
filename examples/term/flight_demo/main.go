package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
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

type Styles struct {
	HomeCard     st.Style
	HomeTitle    st.Style
	BodyText     st.Style
	PrimaryBtn   st.Style
	DetailsCard  st.Style
	DetailsTitle st.Style
	BackBtn      st.Style
	AppContainer st.Style
	AppHeader    st.Style
}

var styles = Styles{
	HomeCard: st.S().
		Width(st.Percent(80)).
		Margin(1, 0).
		Padding(1, 2).
		Border(st.SingleBorder()).
		Background(st.RGB(25, 35, 55)),

	HomeTitle: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(90, 160, 255)).
		Bold(true),

	BodyText: st.S().
		Margin(0, 0, 1, 0),

	PrimaryBtn: st.S().
		Background(st.RGB(50, 120, 220)).
		Foreground(color.White),

	DetailsCard: st.S().
		Width(st.Percent(80)).
		Margin(1, 0).
		Padding(1, 2).
		Border(st.SingleBorder()).
		Background(st.RGB(35, 55, 38)),

	DetailsTitle: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(120, 220, 140)).
		Bold(true),

	BackBtn: st.S().
		Background(st.RGB(200, 60, 60)).
		Foreground(color.White),

	AppContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(1, 2).
		Background(st.RGB(18, 18, 24)),

	AppHeader: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(240, 190, 90)).
		Bold(true).
		TextAlign(st.TextAlignCenter),
}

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

	return term.Box.Style(styles.HomeCard,
		// Title
		term.Box.Style(styles.HomeTitle,
			kx.Text("🏠 Home Screen"),
		),

		// Body text
		term.Box.Style(styles.BodyText,
			kx.Text("Press 'Enter' or click the button below to view details for Item #42."),
		),

		term.Button(term.ButtonProps{
			OnPress: func() {
				nav.Push(DetailsRoute{ID: "42"})
			},
			Style: styles.PrimaryBtn,
		}, kx.Text(" View Details (ID: 42) ")),
	)
})

var DetailsView = kx.FC("DetailsView", func(props struct{ ID string }) kx.Node {
	nav := flight.UseNavigation()

	term.UseKeyboard(func(e event.KeyEvent) {
		if (e.MatchString("escape") || e.MatchString("esc")) && nav.CanPop() {
			nav.Pop()
		}
	}, nav)

	return term.Box.Style(styles.DetailsCard,
		term.Box.Style(styles.DetailsTitle,
			kx.Textf("ℹ️ Details Screen (Item ID: %s)", props.ID),
		),

		term.Box.Style(styles.BodyText,
			kx.Text("You are viewing details of item #42. Press 'Esc' or click below to go back."),
		),

		kx.If(nav.CanPop(), func() kx.Node {
			return term.Button(term.ButtonProps{
				OnPress: func() {
					nav.Pop()
				},
				Style: styles.BackBtn,
			}, kx.Text(" Go Back Home (Esc) "))
		}),
	)
})

var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	return term.Box.Style(styles.AppContainer,
		term.Box.Style(styles.AppHeader,
			kx.Text("✈️ Kite Stack Navigation Demo (extras/flight)"),
		),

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
