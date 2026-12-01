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
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/style"
)

var (
	primaryBtnStyle = style.S().
			Background(style.RGB(60, 60, 100)).
			Foreground(color.White)

	primaryBtnHoverStyle = style.S().
				Background(style.RGB(80, 80, 140)).
				Foreground(color.White)

	defaultBtnStyle = style.S().Margin(1, 0, 0, 0)

	defaultBtnHoverStyle = style.S().
				Margin(1, 0, 0, 0).
				Background(style.RGB(70, 70, 70)).
				Foreground(color.White)

	dangerBtnStyle = style.S().
			Margin(1, 0, 0, 0).
			Padding(0, 2).
			Border(style.DoubleBorder()).
			Background(style.RGB(150, 40, 40)).
			Foreground(color.White).
			Bold(true)

	dangerBtnHoverStyle = style.S().
				Margin(1, 0, 0, 0).
				Padding(0, 2).
				Border(style.DoubleBorder()).
				Background(style.RGB(200, 50, 50)).
				Foreground(color.White).
				Bold(true)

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
	eng.Mount(build(eng))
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

func build(eng *engine.Engine) dom.Element {
	count := 0
	counterText := element.Text("Clicks: 0")

	// Create a standard button
	btn1 := element.Button("  Click Me  ").Style(primaryBtnStyle)

	btn1.OnEvent(event.EventClick, func(e event.Event) {
		count++
		counterText.SetData(fmt.Sprintf("Clicks: %d", count))
		eng.RequestFrame()
	})

	// Add hover effects to btn1
	btn1.OnEvent(event.EventMouseEnter, func(e event.Event) {
		btn1.Style(primaryBtnHoverStyle)
		eng.RequestFrame()
	})
	btn1.OnEvent(event.EventMouseLeave, func(e event.Event) {
		btn1.Style(primaryBtnStyle)
		eng.RequestFrame()
	})

	// Create a default button showcasing hover styling (no initial background/foreground set)
	btnDefault := element.Button("  Hover Me  ").Style(defaultBtnStyle)

	btnDefault.OnEvent(event.EventMouseEnter, func(e event.Event) {
		btnDefault.Style(defaultBtnHoverStyle)
		eng.RequestFrame()
	})
	btnDefault.OnEvent(event.EventMouseLeave, func(e event.Event) {
		btnDefault.Style(defaultBtnStyle)
		eng.RequestFrame()
	})

	// Create a disabled button
	btn2 := element.Button("Disabled").Disabled(true).Style(defaultBtnStyle)

	// Create a styled "action" button
	btn3 := element.Button("  DANGER  ").Style(dangerBtnStyle)

	btn3.OnEvent(event.EventClick, func(e event.Event) {
		count = 0
		counterText.SetData("Clicks: 0 (Reset!)")
		eng.RequestFrame()
	})

	// Add hover effects to btn3
	btn3.OnEvent(event.EventMouseEnter, func(e event.Event) {
		btn3.Style(dangerBtnHoverStyle)
		eng.RequestFrame()
	})
	btn3.OnEvent(event.EventMouseLeave, func(e event.Event) {
		btn3.Style(dangerBtnStyle)
		eng.RequestFrame()
	})

	root := element.Box(
		element.Box(
			element.Box("Button Component Demonstration").Style(titleStyle),

			element.Box(counterText).Style(counterStyle),

			btn1,
			btnDefault,
			btn2,
			btn3,

			demoutil.ExitBar(
				demoutil.H("Click", "activate"),
				demoutil.H("Tab", "focus"),
				demoutil.H("Space / Enter", "activate"),
				demoutil.H("q / Ctrl+C", "quit"),
			),
		).Style(containerStyle),
	)

	return root
}
