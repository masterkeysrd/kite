package main

import (
	"context"
	"errors"
	"fmt"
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

// AppStyle holds the styles of App.
type AppStyle struct {
	Panel   st.Style
	Hint    st.Style
	Cards   st.Style
	Toolbar st.Style
}

var appStyle = AppStyle{
	Panel: demoutil.PanelStyle.Gap(1, 0),
	Hint:  demoutil.HintStyle.Margin(0, 0, 0, 0),
	Cards: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		JustifyContent(st.JustifyBetween).
		Gap(0, 2).
		Width(st.Pct(100)),
	Toolbar: demoutil.ToolbarStyle,
}

// App renders the store showcase and its toolbar.
var App = kx.FC("App", func(_ kx.NoProps) kx.Node {
	s := appStyle
	store := kx.UseMemo(func() *Store {
		return kites.Create(AppState{})
	})
	track := kx.UseContext(observe)
	done := kx.UseMemo(func() chan struct{} {
		return make(chan struct{})
	})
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
	addBLater := func() {
		go func() {
			select {
			case <-time.After(500 * time.Millisecond):
				addB(10)
			case <-done:
			}
		}()
	}

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix: "kites",
		Title:    "Kite Global State Manager Demo",
		Subtitle: "Selector-sliced store updates re-render only subscribed components",
		Badge:    "KITE / KITES",
	},
		term.Box.Style(s.Panel,
			term.Box.Style(s.Hint,
				kx.Text("Incrementing A does not re-render B, and vice versa. "+
					"CountA auto-increments every 2s.")),
			storeContext.Provider(store,
				term.Box.Style(s.Cards,
					CompA(),
					CompB(),
				),
			),
			term.Box.Style(s.Toolbar,
				term.Button(term.ButtonProps{
					OnPress: store.Action((*AppState).IncrementA),
					Style:   demoutil.BtnPrimaryStyle,
				},
					kx.Text(" Increment A "),
				),
				term.Button(term.ButtonProps{
					OnPress: store.Action((*AppState).IncrementB),
					Style:   demoutil.BtnActiveStyle,
				},
					kx.Text(" Increment B "),
				),
				term.Button(term.ButtonProps{
					OnPress: store.Action(kites.Bind((*AppState).AddB, 10)),
					Style:   demoutil.BtnStyle,
				},
					kx.Text(" +10 B "),
				),
				term.Button(term.ButtonProps{
					OnPress: addBLater,
					Style:   demoutil.BtnStyle,
				},
					kx.Text(" Async +10 B (500ms delay) "),
				),
			),
		),
	)
})

// CompAStyle holds the styles of CompA.
type CompAStyle struct {
	Card    st.Style
	Title   st.Style
	Renders st.Style
}

var compAStyle = CompAStyle{
	Card:    demoutil.CardStyle.Width(st.Pct(48)),
	Title:   st.S().Foreground(demoutil.Cyan).Bold(true),
	Renders: demoutil.HintStyle.Margin(0, 0, 0, 0),
}

// CompA reads only CountA from the store.
var CompA = kx.FC("CompA", func(_ kx.NoProps) kx.Node {
	s := compAStyle
	renders := kx.UseRef(0)
	renders.Current++

	countA := kites.Use(kx.UseContext(storeContext), AppState.SelectCountA)

	return term.Box.Style(s.Card,
		term.Span.Style(s.Title,
			kx.Text("Component A (Slices CountA)"),
		),
		term.Box(term.BoxProps{},
			kx.Textf("Count A: %d", countA),
		),
		term.Span.Style(s.Renders,
			kx.Textf("Renders: %d", renders.Current),
		),
	)
})

// CompBStyle holds the styles of CompB.
type CompBStyle struct {
	Card    st.Style
	Title   st.Style
	Renders st.Style
}

var compBStyle = CompBStyle{
	Card:    demoutil.CardStyle.Width(st.Pct(48)),
	Title:   st.S().Foreground(demoutil.Mint).Bold(true),
	Renders: demoutil.HintStyle.Margin(0, 0, 0, 0),
}

// CompB reads only CountB from the store.
var CompB = kx.FC("CompB", func(_ kx.NoProps) kx.Node {
	s := compBStyle
	renders := kx.UseRef(0)
	renders.Current++

	countB := kites.Use(kx.UseContext(storeContext), AppState.SelectCountB)

	return term.Box.Style(s.Card,
		term.Span.Style(s.Title,
			kx.Text("Component B (Slices CountB)"),
		),
		term.Box(term.BoxProps{},
			kx.Textf("Count B: %d", countB),
		),
		term.Span.Style(s.Renders,
			kx.Textf("Renders: %d", renders.Current),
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
		return func() {
			kitesdt.Untrack(store)
		}
	}

	kx.EnableDevMode = true
	root := term.CreateRoot(eng)
	defer root.Unmount()
	root.Render(demoutil.KitexWithExitBar(observe.Provider(track, App()),
		demoutil.H("Ctrl+Shift+C", "pick"),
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
