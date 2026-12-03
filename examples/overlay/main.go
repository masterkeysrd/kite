package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"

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
	titleStyle = style.S().
			Width(style.Percent(100)).
			Padding(1).
			Background(style.RGB(50, 50, 80)).
			Bold(true).
			TextAlign(style.TextAlignCenter)

	hintStyle = style.S().
			Margin(1, 0).
			Foreground(style.RGB(148, 163, 184)).
			TextAlign(style.TextAlignCenter)

	toggleBtnStyle = style.S().
			Border(style.EmptyBorder()).
			Padding(0, 1).
			Background(style.RGB(30, 58, 95)).
			Foreground(style.RGB(248, 250, 252)).
			Bold(true)

	rootStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			AlignItems(style.AlignCenter).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Padding(2).
			Background(style.RGB(20, 20, 30))

	overlayTitleStyle = style.S().
				Margin(0, 0, 1, 0).
				Bold(true).
				TextAlign(style.TextAlignCenter)

	overlayHintStyle = style.S().
				Margin(1, 0, 0, 0)

	overlayBoxStyle = style.S().
			Width(style.Cells(42)).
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

// App constructs the portable overlay demo UI tree.
func App() dom.Element {
	overlayVisible := false
	var keySub event.Subscription
	var root *element.BoxElement
	var overlayDialog *element.BoxElement

	toggleOverlay := func(doc dom.Document) {
		if doc == nil {
			return
		}
		if overlayVisible {
			doc.HideOverlay(overlayDialog)
			overlayVisible = false
			return
		}
		doc.ShowOverlay(overlayDialog, 100)
		overlayVisible = true
	}

	closeBtn := element.Button("Close Overlay").Style(toggleBtnStyle)
	closeBtn.OnPress(func() {
		toggleOverlay(root.OwnerDocument())
	})

	overlayContent := element.Box(
		element.Box("I am an Overlay!").Style(overlayTitleStyle),
		"I am rendered in the Top Layer,\nabove the normal document flow.",
		element.Box(
			element.Span("[o]").Style(style.S().Bold(true)),
			" close overlay",
		).Style(overlayHintStyle),
		element.Box(closeBtn).Style(overlayHintStyle),
	).Style(overlayBoxStyle)

	// Full-screen container centers the overlay regardless of viewport size.
	overlayDialog = element.Box(overlayContent).Style(overlayWrapperStyle)

	openBtn := element.Button("Toggle Overlay").Style(toggleBtnStyle)
	openBtn.OnPress(func() {
		toggleOverlay(root.OwnerDocument())
	})

	root = element.Box(
		element.Box("Overlay API Example").Style(titleStyle),
		element.Box("Press [o] or click below to show/hide the top-layer overlay.").Style(hintStyle),
		openBtn,
	).Style(rootStyle)

	root.OnConnect(func() {
		doc := root.OwnerDocument()
		if doc == nil {
			return
		}

		keySub = doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
			ke, ok := e.(*event.KeyEvent)
			if !ok {
				return
			}

			if ke.MatchString("o") {
				toggleOverlay(doc)
			}
		})
	})

	root.OnDisconnect(func() {
		if overlayVisible {
			if doc := root.OwnerDocument(); doc != nil {
				doc.HideOverlay(overlayDialog)
			}
			overlayVisible = false
		}
		if keySub != nil {
			keySub.Cancel()
			keySub = nil
		}
	})

	return root
}

func main() {
	defer demoutil.SetupLogging()()

	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "unexpected error: %v\n", r)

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

	root := element.Box(
		element.Box(App()).Style(style.S().Flex(1).Width(style.Percent(100))),
		element.Box(
			demoutil.ExitBar(
				demoutil.H("o", "toggle overlay"),
				demoutil.H("q / Ctrl+C", "quit"),
			),
		).Style(style.S().Padding(0, 2)),
	).Style(
		style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Background(style.RGB(20, 20, 30)),
	)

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
