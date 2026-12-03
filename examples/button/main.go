package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/style"
)

var (
	primaryBtnStyle = style.S().
			Background(style.RGB(60, 60, 100)).
			Foreground(color.White).
			Focus(style.S().Bold(true)).
			Hover(style.S().Background(style.RGB(80, 80, 140))).
			Active(style.S().Background(style.RGB(50, 50, 80)))

	defaultBtnStyle = style.S().Margin(1, 0, 0, 0)

	dangerBtnStyle = style.S().
			Margin(1, 0, 0, 0).
			Padding(0, 2).
			Border(style.DoubleBorder()).
			Background(style.RGB(150, 40, 40)).
			Foreground(color.White).
			Bold(true).
			Hover(style.S().Background(style.RGB(200, 50, 50)))

	titleStyle = style.S().
			Margin(0, 0, 1, 0).
			Bold(true).
			TextAlign(style.TextAlignCenter)

	counterStyle = style.S().
			Margin(0, 0, 1, 0).
			Foreground(style.RGB(100, 255, 100))

	containerStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			JustifyContent(style.JustifyCenter).
			AlignItems(style.AlignCenter).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Background(style.RGB(20, 20, 20))
)

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := engine.New(b, engine.Options{})
	eng.SetMouseMode(engine.MouseModeTrack)

	root := element.Box(
		element.Box(App()).Style(style.S().Flex(1).Width(style.Percent(100))),
		demoutil.ExitBar(
			demoutil.H("Click", "activate"),
			demoutil.H("Tab", "focus"),
			demoutil.H("Space / Enter", "activate"),
			demoutil.H("q / Ctrl+C", "quit"),
		),
	).Style(style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		AlignItems(style.AlignCenter).
		Width(style.Percent(100)).
		Height(style.Percent(100)).
		Background(style.RGB(20, 20, 20)))

	eng.Mount(root)
	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "q", "ctrl+c")
	defer cancel()

	if _, err := devtools.Install(eng, devtools.Options{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}

func App() dom.Element {
	count := 0
	counterText := element.Text("Clicks: 0")

	// Create a standard button
	btn1 := element.Button("  Click Me  ").Style(primaryBtnStyle)

	btn1.OnPress(func() {
		count++
		counterText.SetData(fmt.Sprintf("Clicks: %d", count))
	})

	btnDefault := element.Button("  Hover Me  ").Style(
		defaultBtnStyle.Hover(style.S().Background(style.RGB(70, 70, 70)).Foreground(color.White)),
	)

	// Create a disabled button
	btn2 := element.Button("Disabled").Disabled(true).Style(defaultBtnStyle)

	// Create a styled "action" button
	btn3 := element.Button("  DANGER  ").Style(dangerBtnStyle)

	btn3.OnPress(func() {
		count = 0
		counterText.SetData("Clicks: 0 (Reset!)")
	})

	return element.Box(
		element.Box("Button Component Demonstration").Style(titleStyle),

		element.Box(counterText).Style(counterStyle),

		btn1,
		btnDefault,
		btn2,
		btn3,
	).Style(containerStyle)
}
