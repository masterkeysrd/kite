package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/geom"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	el "github.com/masterkeysrd/kite/ports/tui/element"
	st "github.com/masterkeysrd/kite/ports/tui/style"
)

type Styles struct {
	Anchor           st.Style
	BoldLabel        st.Style
	InfoText         st.Style
	Hint             st.Style
	Toolbar          st.Style
	Button           st.Style
	AnchorWrapper    st.Style
	ContentContainer st.Style
	Title            st.Style
	Root             st.Style
	Overlay          st.Style
}

var styles = Styles{
	Anchor: st.S().
		Width(st.Cells(12)).
		Padding(1, 2).
		Border(st.SingleBorder()).
		Background(st.RGB(0, 128, 0)).
		Foreground(color.White),

	BoldLabel: st.S().
		Bold(true),

	InfoText: st.S().
		Foreground(st.RGB(255, 255, 0)),

	Hint: st.S().
		Foreground(st.RGB(148, 163, 184)).
		Margin(0, 0, 1, 0),

	Toolbar: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Gap(0, 1).
		Margin(1, 0, 0, 0),

	Button: st.S().
		Border(st.EmptyBorder()).
		Padding(0, 1).
		Background(st.RGB(35, 45, 65)).
		Foreground(color.White),

	AnchorWrapper: st.S().
		Margin(4, 20),

	ContentContainer: st.S().
		Padding(1, 2),

	Title: st.S().
		Padding(1).
		Background(st.RGB(50, 50, 50)).
		TextAlign(st.TextAlignCenter),

	Root: st.S().
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Background(st.RGB(20, 20, 20)),

	Overlay: st.S().
		Padding(0, 1).
		Border(st.DoubleBorder()).
		Background(st.RGB(128, 0, 0)),
}

func App() dom.Element {
	var (
		anchor, info                                  *el.BoxElement
		topBtn, bottomBtn, leftBtn, rightBtn, flipBtn *el.ButtonElement
	)

	root := el.Box(styles.Root,
		el.Box(styles.Title, "Overlay Tweaks Example"),
		el.Box(styles.ContentContainer,
			el.Box(styles.InfoText, "Placement: Bottom | Flip: true").Ref(&info),
			el.Box(styles.Hint, "Press [1-4] or click a button to place · [f] to toggle flip"),
			el.Box(styles.Toolbar,
				el.Button(styles.Button, "[1] Top").Ref(&topBtn),
				el.Button(styles.Button, "[2] Bottom").Ref(&bottomBtn),
				el.Button(styles.Button, "[3] Left").Ref(&leftBtn),
				el.Button(styles.Button, "[4] Right").Ref(&rightBtn),
				el.Button(styles.Button, "[f] Flip").Ref(&flipBtn),
			),
			el.Box(styles.AnchorWrapper,
				el.Box(styles.Anchor, "ANCHOR").Ref(&anchor),
			),
		),
	)

	overlay := el.Overlay(anchor, styles.Overlay,
		el.Box(styles.BoldLabel, "I am an Overlay"),
		el.Box("Try moving me!"),
	).
		WithPlacement(geom.PlacementBottom).
		WithFlip(true).
		WithZIndex(100)
	root.AddChild(overlay)

	updateInfo := func() {
		info.SetTextf("Placement: %s | Flip: %v", placementLabel(overlay.Placement()), overlay.Flip())
	}

	setPlacement := func(p geom.Placement) {
		overlay.WithPlacement(p)
		updateInfo()
	}

	toggleFlip := func() {
		overlay.WithFlip(!overlay.Flip())
		updateInfo()
	}

	topBtn.OnPress(func() {
		setPlacement(geom.PlacementTop)
	})
	bottomBtn.OnPress(func() {
		setPlacement(geom.PlacementBottom)
	})
	leftBtn.OnPress(func() {
		setPlacement(geom.PlacementLeft)
	})
	rightBtn.OnPress(func() {
		setPlacement(geom.PlacementRight)
	})
	flipBtn.OnPress(toggleFlip)

	var keySub event.Subscription
	root.OnConnect(func() {
		doc := root.OwnerDocument()
		keySub = doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
			key, ok := e.(*event.KeyEvent)
			if !ok {
				return
			}

			switch {
			case key.MatchString("1"):
				setPlacement(geom.PlacementTop)
			case key.MatchString("2"):
				setPlacement(geom.PlacementBottom)
			case key.MatchString("3"):
				setPlacement(geom.PlacementLeft)
			case key.MatchString("4"):
				setPlacement(geom.PlacementRight)
			case key.MatchString("f"):
				toggleFlip()
			}
		})
	})
	root.OnDisconnect(func() { keySub.Cancel() })

	return root
}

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

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := tui.New(b)

	eng.Mount(demoutil.WithExitBar(App(),
		demoutil.H("1\u20134", "place top, bottom, left, right"),
		demoutil.H("f", "toggle flip"),
		demoutil.H("q / Ctrl+C", "quit"),
	))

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
