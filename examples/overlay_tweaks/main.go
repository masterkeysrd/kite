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
	anchorWrapperStyle    = style.S().Margin(5, 20)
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
	// State for overlay configuration
	currentPlacement := geom.PlacementBottom
	flipEnabled := true

	// Anchor element
	anchor := element.Box("  ANCHOR  ").Style(anchorStyle)

	// Info display
	infoText := element.Text("")
	updateInfo := func() {
		placementStr := ""
		switch currentPlacement {
		case geom.PlacementTop:
			placementStr = "Top"
		case geom.PlacementBottom:
			placementStr = "Bottom"
		case geom.PlacementLeft:
			placementStr = "Left"
		case geom.PlacementRight:
			placementStr = "Right"
		}
		infoText.SetData(fmt.Sprintf("Placement: %s | Flip: %v", placementStr, flipEnabled))
	}
	updateInfo()

	// Control hints
	controls := demoutil.ExitBar(
		demoutil.H("1\u20134", "place top, bottom, left, right"),
		demoutil.H("f", "toggle flip"),
		demoutil.H("q / Ctrl+C", "quit"),
	)

	// Layout root
	root := element.Box(
		element.Box("Overlay Tweaks Example").Style(titleStyle),
		element.Box(
			element.Box(infoText).Style(infoTextStyle),
			controls,
			element.Box(anchor).Style(anchorWrapperStyle),
		).Style(contentContainerStyle),
	).Style(rootStyle)

	eng.Mount(root)

	// Overlay content
	ovlContent := element.Box(
		element.Box("I am an Overlay").Style(boldLabelStyle),
		element.Box("Try moving me!"),
	).Style(overlayStyle)

	var currentOverlay *element.OverlayElement

	updateOverlay := func() {
		if currentOverlay != nil {
			eng.Document().HideOverlay(currentOverlay)
		}
		currentOverlay = element.Overlay(anchor, ovlContent).
			WithPlacement(currentPlacement).
			WithFlip(flipEnabled).
			WithZIndex(100)
		eng.Document().ShowOverlay(currentOverlay, 100)
		updateInfo()
	}

	// Initial overlay
	updateOverlay()

	eng.Document().AddEventListener(event.EventKeyDown, func(e event.Event) {
		ke := e.(*event.KeyEvent)
		changed := false

		if ke.MatchString("1") {
			currentPlacement = geom.PlacementTop
			changed = true
		} else if ke.MatchString("2") {
			currentPlacement = geom.PlacementBottom
			changed = true
		} else if ke.MatchString("3") {
			currentPlacement = geom.PlacementLeft
			changed = true
		} else if ke.MatchString("4") {
			currentPlacement = geom.PlacementRight
			changed = true
		} else if ke.MatchString("f") {
			flipEnabled = !flipEnabled
			changed = true
		}

		if changed {
			updateOverlay()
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
