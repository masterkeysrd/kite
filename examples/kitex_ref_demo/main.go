package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/extras/kitex"
	"github.com/masterkeysrd/kite/extras/kitex/kitexdt"
	"github.com/masterkeysrd/kite/style"
)

var (
	appContainerStyle = style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				Width(style.Percent(100)).
				Height(style.Percent(100)).
				Padding(1, 2).
				Background(style.RGB(20, 20, 26))

	appTitleStyle = style.S().
			Margin(0, 0, 1, 0).
			Foreground(style.RGB(242, 194, 48)).
			Bold(true).
			TextAlign(style.TextAlignCenter)

	appDescriptionStyle = style.S().
				Margin(0, 0, 1, 0).
				Foreground(style.RGB(160, 160, 180))

	card1Style = style.S().
			Margin(0, 0, 1, 0).
			Padding(1, 1).
			Border(style.SingleBorder()).
			Background(style.RGB(30, 30, 40))

	sectionHeaderStyle = style.S().
				Margin(0, 0, 1, 0).
				Bold(true)

	contentRowStyle = style.S().Margin(0, 0, 1, 0)

	buttonRowStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow)

	incrementBtnStyle = style.S().
				Margin(0, 1).
				Background(style.RGB(70, 130, 180)).
				Foreground(color.White)

	forceRenderBtnStyle = style.S().
				Margin(0, 1).
				Background(style.RGB(60, 179, 113)).
				Foreground(color.White)

	card2Style = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Padding(1, 1).
			Border(style.SingleBorder()).
			Background(style.RGB(30, 30, 40))

	inputRowStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			AlignItems(style.AlignCenter).
			Margin(0, 0, 1, 0)

	inputFieldStyle = style.S().
			Padding(0, 1).
			Border(style.SingleBorder()).
			Background(style.RGB(50, 50, 60)).
			Foreground(color.White)

	focusBtnStyle = style.S().
			Background(style.RGB(219, 112, 147)).
			Foreground(color.White)
)

// App is the root functional component.
var App = kitex.FC("App", func(_ kitex.NoProps) kitex.Node {
	// Dummy state to force a re-render
	getRenderCount, setRenderCount := kitex.UseState(1)

	// A Ref that persists a mutable integer state without triggering updates
	clicksRef := kitex.UseRef(0)

	// A Ref that binds to a DOM Element (the Input)
	inputRef := kitex.UseRef[element.Element](nil)

	// A button click handler to increment the non-rendering clicksRef counter
	handleRefClick := func(e *event.MouseEvent) {
		clicksRef.Current++
	}

	// A button click handler to force a re-render
	handleForceRender := func(e *event.MouseEvent) {
		setRenderCount(getRenderCount() + 1)
	}

	// A button click handler to programmatically focus the input element via its Ref
	handleFocusInput := func(e *event.MouseEvent) {
		if inputRef.Current != nil {
			// Find document focus manager and focus the element
			doc := inputRef.Current.OwnerDocument()
			if doc != nil {
				doc.Focus(inputRef.Current)
			}
		}
	}

	return kitex.Box.Style(
		appContainerStyle,
		// Title
		kitex.Box.Style(
			appTitleStyle,
			kitex.Text("✨ Kitex Ref & Hook Demonstration ✨"),
		),

		// Instructions
		kitex.Box.Style(
			appDescriptionStyle,
			kitex.Text(
				"This demo shows how UseRef stores persistent mutable "+
					"values without triggering re-renders, and how it binds "+
					"to real DOM elements.",
			),
		),

		// Section 1: Non-rendering Ref state
		kitex.Box.Style(
			card1Style,
			kitex.Box.Style(
				sectionHeaderStyle,
				kitex.Text("1. Non-Rendering Ref State"),
			),

			kitex.Box.Style(
				contentRowStyle,
				kitex.Textf(
					"Ref Clicks (won't update UI directly): %d",
					clicksRef.Current,
				),
			),

			kitex.Box.Style(
				contentRowStyle,
				kitex.Textf(
					"Total Renders (force-render to update UI): %d",
					getRenderCount(),
				),
			),

			kitex.Box.Style(
				buttonRowStyle,
				kitex.Button(kitex.ButtonProps{
					OnClick: handleRefClick,
					Style:   incrementBtnStyle,
				}, kitex.Text(" Increment Ref Clicks ")),

				// Force render button
				kitex.Button(kitex.ButtonProps{
					OnClick: handleForceRender,
					Style:   forceRenderBtnStyle,
				}, kitex.Text(" Force Render ")),
			),
		),

		// Section 2: DOM Element Ref Wiring
		kitex.Box.Style(
			card2Style,
			kitex.Box.Style(
				sectionHeaderStyle,
				kitex.Text("2. DOM Element Ref Wiring & Programmatic Focus"),
			),

			// Ref wiring instructions
			kitex.Box.Style(
				contentRowStyle,
				kitex.Text(
					"Use the button below to programmatically focus the "+
						"input field using its Ref pointer:",
				),
			),

			kitex.Box.Style(
				inputRowStyle,
				kitex.Input(kitex.InputProps{
					Ref:   inputRef,
					Value: "Focus me programmatically!",
					Style: inputFieldStyle,
				}),
			),

			kitex.Box.Style(
				buttonRowStyle,
				kitex.Button(kitex.ButtonProps{
					OnClick: handleFocusInput,
					Style:   focusBtnStyle,
				}, kitex.Text(" Focus Input Field via Ref ")),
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

	eng := engine.New(b, engine.Options{})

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
		kitex.Box.Style(style.S().Flex(1), App()),
		demoutil.KitexExitBar(
			demoutil.H("q / Ctrl+C", "quit"),
		),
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
