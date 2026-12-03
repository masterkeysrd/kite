package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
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
	hoverBtnStyle = style.S().
			Background(color.Transparent).
			Foreground(color.White).
			Hover(style.S().Background(style.RGBA(255, 255, 255, 60)))

	titleStyle = style.S().
			Padding(1).
			Background(style.RGB(50, 80, 200)).
			Bold(true).
			TextAlign(style.TextAlignCenter)

	hintStyle = style.S().
			Margin(1, 0, 0, 0).
			Foreground(style.RGB(148, 163, 184)).
			TextAlign(style.TextAlignCenter)

	redBandStyle = style.S().
			Padding(1, 2).
			Background(style.RGB(200, 50, 50))

	greenBandStyle = style.S().
			Padding(1, 2).
			Background(style.RGB(50, 180, 50))

	blueBandStyle = style.S().
			Padding(1, 2).
			Background(style.RGB(50, 50, 200))

	yellowBandStyle = style.S().
			Padding(1, 2).
			Background(style.RGB(200, 180, 50))

	bandsContainerStyle = style.S().Margin(1, 0)

	btnSectionHeaderStyle = style.S().
				Margin(1, 0, 0, 0).
				Bold(true)

	btnRowStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			Margin(0, 0, 1, 0)

	mainContainerStyle = style.S().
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

	overlayWrapperStyle = style.S().
				Display(style.DisplayFlex).
				JustifyContent(style.JustifyCenter).
				AlignItems(style.AlignCenter).
				Width(style.Percent(100)).
				Height(style.Percent(100))
)

func createHoverButton(label string, baseBg color.Color) *element.BoxElement {
	btn := element.Button(label).Style(hoverBtnStyle)

	return element.Box(btn).Style(
		style.S().
			Margin(0, 1).
			Padding(0, 1).
			Border(style.SingleBorder().Color(style.RGBA(255, 255, 255, 80))).
			Background(baseBg),
	)
}

// App constructs the portable opacity and alpha-blending demo UI tree.
func App() dom.Element {
	root := element.Box(
		element.Box("Opacity & Color Blending Demonstration").Style(titleStyle),
		element.Box(
			"Press [o] to toggle overlay · [+ / -] to adjust overlay opacity",
		).Style(hintStyle),
		element.Box(
			element.Box("RED BAND (Solid Background)").Style(redBandStyle),
			element.Box("GREEN BAND (Solid Background)").Style(greenBandStyle),
			element.Box("BLUE BAND (Solid Background)").Style(blueBandStyle),
			element.Box("YELLOW BAND (Solid Background)").Style(yellowBandStyle),
		).Style(bandsContainerStyle),
		element.Box(
			"Hover Buttons (Blends semi-transparent white hover state on base color)",
		).Style(btnSectionHeaderStyle),
		element.Box(
			createHoverButton("  Blue Button  ", style.RGB(30, 60, 180)),
			createHoverButton("  Green Button  ", style.RGB(30, 150, 60)),
			createHoverButton("  Purple Button  ", style.RGB(120, 30, 150)),
		).Style(btnRowStyle),
	).Style(mainContainerStyle)

	alpha := uint8(128)
	overlayVisible := false
	var overlayDialog *element.BoxElement
	var keySub event.Subscription

	buildOverlay := func() *element.BoxElement {
		content := element.Box(
			element.Box("Semi-Transparent Dialog").Style(overlayTitleStyle),
			fmt.Sprintf("Current Alpha Opacity: %d / 255", alpha),
			"\nNotice how the colored bands behind me\n"+
				"blend through the dialog background!",
			element.Box(
				element.Span("[+ / -]").Style(style.S().Bold(true)),
				" adjust opacity",
			).Style(overlayHintStyle),
		).Style(
			style.S().
				Width(style.Cells(45)).
				Height(style.Cells(10)).
				Padding(1, 2).
				Border(style.DoubleBorder().Color(style.RGB(255, 255, 255))).
				Background(style.RGBA(255, 255, 255, alpha)).
				Foreground(style.RGB(0, 0, 0)),
		)

		return element.Box(content).Style(overlayWrapperStyle)
	}

	updateOverlay := func(doc dom.Document) {
		if overlayVisible && overlayDialog != nil {
			doc.HideOverlay(overlayDialog)
		}
		overlayDialog = buildOverlay()
		if overlayVisible {
			doc.ShowOverlay(overlayDialog, 100)
		}
	}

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
				if overlayVisible {
					if overlayDialog != nil {
						doc.HideOverlay(overlayDialog)
					}
					overlayVisible = false
					return
				}
				overlayVisible = true
				updateOverlay(doc)
				return
			}

			if !overlayVisible {
				return
			}

			if ke.MatchString("+") || ke.MatchString("=") {
				if alpha < 235 {
					alpha += 20
				} else {
					alpha = 255
				}
				updateOverlay(doc)
			} else if ke.MatchString("-") {
				if alpha > 20 {
					alpha -= 20
				} else {
					alpha = 0
				}
				updateOverlay(doc)
			}
		})
	})

	root.OnDisconnect(func() {
		if overlayVisible && overlayDialog != nil {
			if doc := root.OwnerDocument(); doc != nil {
				doc.HideOverlay(overlayDialog)
			}
		}
		overlayVisible = false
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
	eng.SetMouseMode(engine.MouseModeTrack)

	root := element.Box(
		element.Box(App()).Style(style.S().Flex(1).Width(style.Percent(100))),
		element.Box(
			demoutil.ExitBar(
				demoutil.H("o", "toggle overlay"),
				demoutil.H("+ / -", "adjust opacity"),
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
