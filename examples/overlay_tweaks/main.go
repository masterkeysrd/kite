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
	"github.com/masterkeysrd/kite/geom"
	"github.com/masterkeysrd/kite/style"
)

var (
	anchorStyle = style.S().
			Width(style.Cells(12)).
			Padding(1, 2).
			Border(style.SingleBorder()).
			Background(style.RGB(0, 128, 0)).
			Foreground(color.White)

	boldLabelStyle        = style.S().Bold(true)
	infoTextStyle         = style.S().Foreground(style.RGB(255, 255, 0))
	hintTextStyle         = style.S().Foreground(style.RGB(148, 163, 184)).Margin(0, 0, 1, 0)
	toolbarStyle          = style.S().Display(style.DisplayFlex).FlexDirection(style.FlexRow).Gap(0, 1).Margin(1, 0, 0, 0)
	tweakBtnStyle         = style.S().Border(style.EmptyBorder()).Padding(0, 1).Background(style.RGB(35, 45, 65)).Foreground(color.White)
	anchorWrapperStyle    = style.S().Margin(4, 20)
	contentContainerStyle = style.S().Padding(1, 2)

	titleStyle = style.S().
			Padding(1).
			Background(style.RGB(50, 50, 50)).
			TextAlign(style.TextAlignCenter)

	rootStyle = style.S().
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Background(style.RGB(20, 20, 20))

	overlayStyle = style.S().
			Padding(0, 1).
			Border(style.DoubleBorder()).
			Background(style.RGB(128, 0, 0))
)

func placementLabel(p geom.Placement) string {
	switch p {
	case geom.PlacementTop:
		return "Top"
	case geom.PlacementBottom:
		return "Bottom"
	case geom.PlacementLeft:
		return "Left"
	case geom.PlacementRight:
		return "Right"
	default:
		return ""
	}
}

// App constructs the portable anchored overlay placement & flipping demo UI tree.
func App() dom.Element {
	currentPlacement := geom.PlacementBottom
	flipEnabled := true

	anchor := element.Box("  ANCHOR  ").Style(anchorStyle)

	infoText := element.Text("")
	updateInfo := func() {
		infoText.SetData(fmt.Sprintf(
			"Placement: %s | Flip: %v",
			placementLabel(currentPlacement),
			flipEnabled,
		))
	}
	updateInfo()

	var root *element.BoxElement
	var currentOverlay *element.OverlayElement
	var keySub event.Subscription

	ovlContent := element.Box(
		element.Box("I am an Overlay").Style(boldLabelStyle),
		element.Box("Try moving me!"),
	).Style(overlayStyle)

	updateOverlay := func(doc dom.Document) {
		if doc == nil {
			return
		}
		if currentOverlay != nil {
			doc.HideOverlay(currentOverlay)
		}
		currentOverlay = element.Overlay(anchor, ovlContent).
			WithPlacement(currentPlacement).
			WithFlip(flipEnabled).
			WithZIndex(100)
		doc.ShowOverlay(currentOverlay, 100)
		updateInfo()
	}

	placeBtn := func(label string, placement geom.Placement) *element.ButtonElement {
		btn := element.Button(label).Style(tweakBtnStyle)
		btn.OnPress(func() {
			currentPlacement = placement
			updateOverlay(root.OwnerDocument())
		})
		return btn
	}

	flipBtn := element.Button("[f] Flip").Style(tweakBtnStyle)
	flipBtn.OnPress(func() {
		flipEnabled = !flipEnabled
		updateOverlay(root.OwnerDocument())
	})

	controls := element.Box(
		placeBtn("[1] Top", geom.PlacementTop),
		placeBtn("[2] Bottom", geom.PlacementBottom),
		placeBtn("[3] Left", geom.PlacementLeft),
		placeBtn("[4] Right", geom.PlacementRight),
		flipBtn,
	).Style(toolbarStyle)

	root = element.Box(
		element.Box("Overlay Tweaks Example").Style(titleStyle),
		element.Box(
			element.Box(infoText).Style(infoTextStyle),
			element.Box("Press [1-4] or click a button to place · [f] to toggle flip").Style(hintTextStyle),
			controls,
			element.Box(anchor).Style(anchorWrapperStyle),
		).Style(contentContainerStyle),
	).Style(rootStyle)

	root.OnConnect(func() {
		doc := root.OwnerDocument()
		if doc == nil {
			return
		}

		updateOverlay(doc)

		keySub = doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
			ke, ok := e.(*event.KeyEvent)
			if !ok {
				return
			}

			changed := false
			switch {
			case ke.MatchString("1"):
				currentPlacement = geom.PlacementTop
				changed = true
			case ke.MatchString("2"):
				currentPlacement = geom.PlacementBottom
				changed = true
			case ke.MatchString("3"):
				currentPlacement = geom.PlacementLeft
				changed = true
			case ke.MatchString("4"):
				currentPlacement = geom.PlacementRight
				changed = true
			case ke.MatchString("f"):
				flipEnabled = !flipEnabled
				changed = true
			}

			if changed {
				updateOverlay(doc)
			}
		})
	})

	root.OnDisconnect(func() {
		if currentOverlay != nil {
			if doc := root.OwnerDocument(); doc != nil {
				doc.HideOverlay(currentOverlay)
			}
			currentOverlay = nil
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
				demoutil.H("1\u20134", "place top, bottom, left, right"),
				demoutil.H("f", "toggle flip"),
				demoutil.H("q / Ctrl+C", "quit"),
			),
		).Style(style.S().Padding(0, 2)),
	).Style(
		style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Background(style.RGB(20, 20, 20)),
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
