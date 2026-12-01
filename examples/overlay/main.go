package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/style"
)

var (
	titleStyle = style.S().
			Padding(1).
			Background(style.RGB(50, 50, 80)).
			TextAlign(style.TextAlignCenter)

	rootStyle = style.S().
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Padding(2).
			Background(style.RGB(20, 20, 30))

	overlayTitleStyle = style.S().
				Margin(0, 0, 1, 0).
				Bold(true).
				TextAlign(style.TextAlignCenter)

	overlayBoxStyle = style.S().
			Width(style.Cells(40)).
			Height(style.Cells(10)).
			Padding(1, 2).
			Border(style.DoubleBorder().Color(style.RGB(255, 100, 100))).
			Background(style.RGB(80, 40, 40))

	overlayWrapperStyle = style.S().
				Display(style.DisplayFlex).
				JustifyContent(style.JustifyCenter).
				AlignItems(style.AlignCenter).
				Width(style.Percent(100)).
				Height(style.Percent(100))
)

func main() {
	defer demoutil.SetupLogging()()

	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "unexpected error: %v\n", r)

			// Print the stack trace for debugging
			buf := make([]byte, 1<<16)
			n := runtime.Stack(buf, false)
			fmt.Fprintf(os.Stderr, "stack trace:\n%s\n", string(buf[:n]))
			os.Exit(1)
		}
	}()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := engine.New(b, engine.Options{})
	// Create a main background element
	root := element.Box(
		element.Box("Overlay API Example").Style(titleStyle),
		demoutil.ExitBar(
			demoutil.H("o", "toggle overlay"),
			demoutil.H("q / Ctrl+C", "quit"),
		),
	).Style(rootStyle)

	eng.Mount(root)

	// Create the overlay content
	overlayContent := element.Box(
		element.Box("I am an Overlay!").Style(overlayTitleStyle),
		"I am rendered in the Top Layer,\nabove the normal document flow.",
		demoutil.ExitBar(
			demoutil.H("o", "close overlay"),
		),
	).Style(overlayBoxStyle)

	// Create a full-screen container to center the overlay content.
	// This is the robust way to center overlays regardless of terminal size.
	overlayDialog := element.Box(overlayContent).Style(overlayWrapperStyle)

	overlayVisible := false

	// Global key listener

	eng.Document().AddEventListener(event.EventKeyDown, func(e event.Event) {
		ke := e.(*event.KeyEvent)

		if ke.MatchString("o") {
			if overlayVisible {
				eng.Document().HideOverlay(overlayDialog)
				overlayVisible = false
			} else {
				eng.Document().ShowOverlay(overlayDialog, 100)
				overlayVisible = true
			}
		}
	})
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
