package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"
	"time"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/extras/kites"
	"github.com/masterkeysrd/kite/extras/kites/kitesdt"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/kitex/kitexdt"
	"github.com/masterkeysrd/kite/style"
)

var (
	cardAStyle = style.S().
			Width(style.Percent(45)).
			Margin(0, 1).
			Padding(1, 2).
			Border(style.SingleBorder()).
			Background(style.RGB(35, 38, 55))

	cardATitleStyle = style.S().
			Foreground(style.RGB(90, 180, 255)).
			Bold(true)

	cardBodyStyle        = style.S().Margin(1, 0)
	cardRendersTextStyle = style.S().Foreground(style.RGB(160, 160, 180))

	cardBStyle = style.S().
			Width(style.Percent(45)).
			Margin(0, 1).
			Padding(1, 2).
			Border(style.SingleBorder()).
			Background(style.RGB(35, 55, 38))

	cardBTitleStyle = style.S().
			Foreground(style.RGB(120, 220, 140)).
			Bold(true)

	appContainerStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				Width(style.Percent(100)).
				Height(style.Percent(100)).
				Padding(1, 2).
				Background(style.RGB(18, 18, 24))

	appHeaderStyle = style.S().
			Margin(0, 0, 1, 0).
			Foreground(style.RGB(240, 190, 90)).
			Bold(true).
			TextAlign(style.TextAlignCenter)

	appDescriptionStyle = style.S().
				Margin(0, 0, 2, 0).
				Foreground(style.RGB(180, 180, 200)).
				TextAlign(style.TextAlignCenter)

	cardsRowStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			JustifyContent(style.JustifyAround).
			Margin(0, 0, 2, 0)

	buttonsRowStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			JustifyContent(style.JustifyCenter)

	btnAStyle = style.S().
			Margin(0, 1).
			Background(style.RGB(50, 120, 220)).
			Foreground(color.White)

	btnBStyle = style.S().
			Margin(0, 1).
			Background(style.RGB(50, 180, 100)).
			Foreground(color.White)

	btnAddBStyle = style.S().
			Margin(0, 1).
			Background(style.RGB(30, 150, 130)).
			Foreground(color.White)

	btnAsyncStyle = style.S().
			Margin(0, 1).
			Background(style.RGB(180, 80, 220)).
			Foreground(color.White)
)

type AppState struct {
	CountA int
	CountB int
}

// Value-receiver methods act as read-only selectors (func(AppState) int).
func (s AppState) SelectCountA() int { return s.CountA }
func (s AppState) SelectCountB() int { return s.CountB }

// Pointer-receiver methods act as mutating actions (func(*AppState)).
func (s *AppState) IncrementA()    { s.CountA++ }
func (s *AppState) IncrementB()    { s.CountB++ }
func (s *AppState) AddB(delta int) { s.CountB += delta }

type Store = kites.Store[AppState]

var storeContext = kitex.CreateContext[*Store](nil)
var observe = kitex.CreateContext[func(*Store) func()](nil)

var CompA = kitex.FC("CompA", func(_ kitex.NoProps) kitex.Node {
	renders := kitex.UseRef(0)
	renders.Current++

	countA := kites.Use(kitex.UseContext(storeContext), AppState.SelectCountA)

	return kitex.Box.Style(
		cardAStyle,
		kitex.Box.Style(cardATitleStyle, kitex.Text("Component A (Slices CountA)")),
		kitex.Box.Style(cardBodyStyle, kitex.Textf("Count A: %d", countA)),
		kitex.Box.Style(
			cardRendersTextStyle,
			kitex.Textf("Renders: %d", renders.Current),
		),
	)
})

var CompB = kitex.FC("CompB", func(_ kitex.NoProps) kitex.Node {
	renders := kitex.UseRef(0)
	renders.Current++

	countB := kites.Use(kitex.UseContext(storeContext), AppState.SelectCountB)

	return kitex.Box.Style(
		cardBStyle,
		kitex.Box.Style(cardBTitleStyle, kitex.Text("Component B (Slices CountB)")),
		kitex.Box.Style(cardBodyStyle, kitex.Textf("Count B: %d", countB)),
		kitex.Box.Style(
			cardRendersTextStyle,
			kitex.Textf("Renders: %d", renders.Current),
		),
	)
})

var App = kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
	store := kitex.UseMemo(func() *Store { return kites.Create(AppState{}) })
	track := kitex.UseContext(observe)
	done := kitex.UseMemo(func() chan struct{} { return make(chan struct{}) })
	kitex.UseEffectCleanup(func() func() {
		var untrack func()
		if track != nil {
			untrack = track(store)
		}
		return func() {
			close(done)
			if untrack != nil {
				untrack()
			}
		}
	})
	kitex.UseInterval(store.Action((*AppState).IncrementA), 2*time.Second)

	addB := kites.Action(store, (*AppState).AddB)

	return kitex.Box.Style(
		appContainerStyle,
		// Title
		kitex.Box.Style(
			appHeaderStyle,
			kitex.Text("🛰️ Kite Global State Manager Demo (extras/kites)"),
		),

		// Description
		kitex.Box.Style(
			appDescriptionStyle,
			kitex.Text(
				"This app proves selector-based re-rendering. "+
					"Incrementing A doesn't trigger B, and "+
					"vice-versa.\nBackground routine will automatically "+
					"increment CountA every 2s.",
			),
		),

		// Components side-by-side
		storeContext.Provider(store,
			kitex.Box.Style(cardsRowStyle, CompA(), CompB()),
		),

		// Buttons control panel
		kitex.Box.Style(
			buttonsRowStyle,
			kitex.Button(kitex.ButtonProps{
				OnPress: store.Action((*AppState).IncrementA),
				Style:   btnAStyle,
			}, kitex.Text(" Increment A ")),

			kitex.Button(kitex.ButtonProps{
				OnPress: store.Action((*AppState).IncrementB),
				Style:   btnBStyle,
			}, kitex.Text(" Increment B ")),

			kitex.Button(kitex.ButtonProps{
				OnPress: store.Action(kites.Bind((*AppState).AddB, 10)),
				Style:   btnAddBStyle,
			}, kitex.Text(" +10 B ")),

			kitex.Button(kitex.ButtonProps{
				OnPress: func() {
					go func() {
						select {
						case <-time.After(500 * time.Millisecond):
							addB(10)
						case <-done:
						}
					}()
				},
				Style: btnAsyncStyle,
			}, kitex.Text(" Async +10 B (500ms delay) ")),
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

	eng := engine.New(b, engine.Options{})

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "q", "ctrl+c")
	defer cancel()

	track := func(store *Store) func() {
		kitesdt.Track("AppStore", store)
		return func() { kitesdt.Untrack(store) }
	}

	kitex.EnableDevMode = true
	frame := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Width(style.Percent(100)).
		Height(style.Percent(100))
	root := kitex.CreateRoot(eng)
	defer root.Unmount()
	root.Render(kitex.Box.Style(
		frame,
		kitex.Box.Style(style.S().Flex(1), observe.Provider(track, App())),
		demoutil.KitexExitBar(
			demoutil.H("q / Ctrl+C", "quit"),
		),
	))

	insp, err := devtools.Install(eng, devtools.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	kitexdt.Register(insp)
	kitesdt.Register(insp)

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
