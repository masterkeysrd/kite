package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"
	"time"

	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	"github.com/masterkeysrd/kite/kites"
	"github.com/masterkeysrd/kite/kites/kitesdt"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
)

type Styles struct {
	CardA           st.Style
	CardATitle      st.Style
	CardBody        st.Style
	CardRendersText st.Style
	CardB           st.Style
	CardBTitle      st.Style
	AppContainer    st.Style
	AppHeader       st.Style
	AppDescription  st.Style
	CardsRow        st.Style
	ButtonsRow      st.Style
	BtnA            st.Style
	BtnB            st.Style
	BtnAddB         st.Style
	BtnAsync        st.Style
}

var styles = Styles{
	CardA: st.S().
		Width(st.Percent(45)).
		Margin(0, 1).
		Padding(1, 2).
		Border(st.SingleBorder()).
		Background(st.RGB(35, 38, 55)),

	CardATitle: st.S().
		Foreground(st.RGB(90, 180, 255)).
		Bold(true),

	CardBody: st.S().
		Margin(1, 0),

	CardRendersText: st.S().
		Foreground(st.RGB(160, 160, 180)),

	CardB: st.S().
		Width(st.Percent(45)).
		Margin(0, 1).
		Padding(1, 2).
		Border(st.SingleBorder()).
		Background(st.RGB(35, 55, 38)),

	CardBTitle: st.S().
		Foreground(st.RGB(120, 220, 140)).
		Bold(true),

	AppContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(1, 2).
		Background(st.RGB(18, 18, 24)),

	AppHeader: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(240, 190, 90)).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	AppDescription: st.S().
		Margin(0, 0, 2, 0).
		Foreground(st.RGB(180, 180, 200)).
		TextAlign(st.TextAlignCenter),

	CardsRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		JustifyContent(st.JustifyAround).
		Margin(0, 0, 2, 0),

	ButtonsRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		JustifyContent(st.JustifyCenter),

	BtnA: st.S().
		Margin(0, 1).
		Background(st.RGB(50, 120, 220)).
		Foreground(color.White),

	BtnB: st.S().
		Margin(0, 1).
		Background(st.RGB(50, 180, 100)).
		Foreground(color.White),

	BtnAddB: st.S().
		Margin(0, 1).
		Background(st.RGB(30, 150, 130)).
		Foreground(color.White),

	BtnAsync: st.S().
		Margin(0, 1).
		Background(st.RGB(180, 80, 220)).
		Foreground(color.White),
}

type AppState struct {
	CountA int
	CountB int
}

func (s AppState) SelectCountA() int { return s.CountA }
func (s AppState) SelectCountB() int { return s.CountB }

func (s *AppState) IncrementA()    { s.CountA++ }
func (s *AppState) IncrementB()    { s.CountB++ }
func (s *AppState) AddB(delta int) { s.CountB += delta }

type Store = kites.Store[AppState]

var storeContext = kx.CreateContext[*Store](nil)
var observe = kx.CreateContext[func(*Store) func()](nil)

var CompA = kx.FC("CompA", func(_ kx.NoProps) kx.Node {
	renders := kx.UseRef(0)
	renders.Current++

	countA := kites.Use(kx.UseContext(storeContext), AppState.SelectCountA)

	return term.Box.Style(styles.CardA,
		term.Box.Style(styles.CardATitle, kx.Text("Component A (Slices CountA)")),
		term.Box.Style(styles.CardBody, kx.Textf("Count A: %d", countA)),
		term.Box.Style(styles.CardRendersText,
			kx.Textf("Renders: %d", renders.Current),
		),
	)
})

var CompB = kx.FC("CompB", func(_ kx.NoProps) kx.Node {
	renders := kx.UseRef(0)
	renders.Current++

	countB := kites.Use(kx.UseContext(storeContext), AppState.SelectCountB)

	return term.Box.Style(styles.CardB,
		term.Box.Style(styles.CardBTitle, kx.Text("Component B (Slices CountB)")),
		term.Box.Style(styles.CardBody, kx.Textf("Count B: %d", countB)),
		term.Box.Style(styles.CardRendersText,
			kx.Textf("Renders: %d", renders.Current),
		),
	)
})

var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	store := kx.UseMemo(func() *Store { return kites.Create(AppState{}) })
	track := kx.UseContext(observe)
	done := kx.UseMemo(func() chan struct{} { return make(chan struct{}) })
	kx.UseEffectCleanup(func() func() {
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
	kx.UseInterval(store.Action((*AppState).IncrementA), 2*time.Second)

	addB := kites.Action(store, (*AppState).AddB)

	return term.Box.Style(styles.AppContainer,
		// Title
		term.Box.Style(styles.AppHeader,
			kx.Text("🛰️ Kite Global State Manager Demo (extras/kites)"),
		),

		// Description
		term.Box.Style(styles.AppDescription,
			kx.Text(
				"This app proves selector-based re-rendering. "+
					"Incrementing A doesn't trigger B, and "+
					"vice-versa.\nBackground routine will automatically "+
					"increment CountA every 2s.",
			),
		),

		// Components side-by-side
		storeContext.Provider(store,
			term.Box.Style(styles.CardsRow, CompA(), CompB()),
		),

		// Buttons control panel
		term.Box.Style(styles.ButtonsRow,
			term.Button(term.ButtonProps{
				OnPress: store.Action((*AppState).IncrementA),
				Style:   styles.BtnA,
			}, kx.Text(" Increment A ")),

			term.Button(term.ButtonProps{
				OnPress: store.Action((*AppState).IncrementB),
				Style:   styles.BtnB,
			}, kx.Text(" Increment B ")),

			term.Button(term.ButtonProps{
				OnPress: store.Action(kites.Bind((*AppState).AddB, 10)),
				Style:   styles.BtnAddB,
			}, kx.Text(" +10 B ")),

			term.Button(term.ButtonProps{
				OnPress: func() {
					go func() {
						select {
						case <-time.After(500 * time.Millisecond):
							addB(10)
						case <-done:
						}
					}()
				},
				Style: styles.BtnAsync,
			}, kx.Text(" Async +10 B (500ms delay) ")),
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

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "q", "ctrl+c")
	defer cancel()

	track := func(store *Store) func() {
		kitesdt.Track("AppStore", store)
		return func() { kitesdt.Untrack(store) }
	}

	kx.EnableDevMode = true
	root := term.CreateRoot(eng)
	defer root.Unmount()
	root.Render(demoutil.KitexWithExitBar(observe.Provider(track, App()),
		demoutil.H("q / Ctrl+C", "quit"),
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
