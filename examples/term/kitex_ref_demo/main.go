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
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	el "github.com/masterkeysrd/kite/term/element"
	st "github.com/masterkeysrd/kite/term/style"
)

type Styles struct {
	AppContainer   st.Style
	AppTitle       st.Style
	AppDescription st.Style
	Card1          st.Style
	SectionHeader  st.Style
	ContentRow     st.Style
	ButtonRow      st.Style
	IncrementBtn   st.Style
	ForceRenderBtn st.Style
	Card2          st.Style
	InputRow       st.Style
	InputField     st.Style
	FocusBtn       st.Style
}

var styles = Styles{
	AppContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(1, 2).
		Background(st.RGB(20, 20, 26)),

	AppTitle: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(242, 194, 48)).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	AppDescription: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(160, 160, 180)),

	Card1: st.S().
		Margin(0, 0, 1, 0).
		Padding(1, 1).
		Border(st.SingleBorder()).
		Background(st.RGB(30, 30, 40)),

	SectionHeader: st.S().
		Margin(0, 0, 1, 0).
		Bold(true),

	ContentRow: st.S().
		Margin(0, 0, 1, 0),

	ButtonRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow),

	IncrementBtn: st.S().
		Margin(0, 1).
		Background(st.RGB(70, 130, 180)).
		Foreground(color.White),

	ForceRenderBtn: st.S().
		Margin(0, 1).
		Background(st.RGB(60, 179, 113)).
		Foreground(color.White),

	Card2: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Padding(1, 1).
		Border(st.SingleBorder()).
		Background(st.RGB(30, 30, 40)),

	InputRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter).
		Margin(0, 0, 1, 0),

	InputField: st.S().
		Padding(0, 1).
		Border(st.SingleBorder()).
		Background(st.RGB(50, 50, 60)).
		Foreground(color.White),

	FocusBtn: st.S().
		Background(st.RGB(219, 112, 147)).
		Foreground(color.White),
}

var App = kx.FC("App", func(_ kx.NoProps) kx.Node {

	getRenderCount, setRenderCount := kx.UseState(1)

	clicksRef := kx.UseRef(0)

	inputRef := kx.UseRef[el.Element](nil)

	handleRefClick := func(e *event.MouseEvent) {
		clicksRef.Current++
	}

	handleForceRender := func(e *event.MouseEvent) {
		setRenderCount(getRenderCount() + 1)
	}

	handleFocusInput := func(e *event.MouseEvent) {
		if inputRef.Current != nil {

			doc := inputRef.Current.OwnerDocument()
			if doc != nil {
				doc.Focus(inputRef.Current)
			}
		}
	}

	return term.Box.Style(
		styles.AppContainer,

		term.Box.Style(
			styles.AppTitle,
			kx.Text("✨ Kitex Ref & Hook Demonstration ✨"),
		),

		term.Box.Style(
			styles.AppDescription,
			kx.Text(
				"This demo shows how UseRef stores persistent mutable "+
					"values without triggering re-renders, and how it binds "+
					"to real DOM elements.",
			),
		),

		term.Box.Style(
			styles.Card1,
			term.Box.Style(
				styles.SectionHeader,
				kx.Text("1. Non-Rendering Ref State"),
			),

			term.Box.Style(
				styles.ContentRow,
				kx.Textf(
					"Ref Clicks (won't update UI directly): %d",
					clicksRef.Current,
				),
			),

			term.Box.Style(
				styles.ContentRow,
				kx.Textf(
					"Total Renders (force-render to update UI): %d",
					getRenderCount(),
				),
			),

			term.Box.Style(
				styles.ButtonRow,
				term.Button(term.ButtonProps{
					OnClick: handleRefClick,
					Style:   styles.IncrementBtn,
				}, kx.Text(" Increment Ref Clicks ")),

				term.Button(term.ButtonProps{
					OnClick: handleForceRender,
					Style:   styles.ForceRenderBtn,
				}, kx.Text(" Force Render ")),
			),
		),

		term.Box.Style(
			styles.Card2,
			term.Box.Style(
				styles.SectionHeader,
				kx.Text("2. DOM Element Ref Wiring & Programmatic Focus"),
			),

			term.Box.Style(
				styles.ContentRow,
				kx.Text(
					"Use the button below to programmatically focus the "+
						"input field using its Ref pointer:",
				),
			),

			term.Box.Style(
				styles.InputRow,
				term.Input(term.InputProps{
					Ref:   inputRef,
					Value: "Focus me programmatically!",
					Style: styles.InputField,
				}),
			),

			term.Box.Style(
				styles.ButtonRow,
				term.Button(term.ButtonProps{
					OnClick: handleFocusInput,
					Style:   styles.FocusBtn,
				}, kx.Text(" Focus Input Field via Ref ")),
			),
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
