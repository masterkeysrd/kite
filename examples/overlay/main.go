package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	el "github.com/masterkeysrd/kite/ports/tui/element"
	st "github.com/masterkeysrd/kite/ports/tui/style"
)

type Styles struct {
	Root           st.Style
	Title          st.Style
	Hint           st.Style
	ToggleBtn      st.Style
	OverlayTitle   st.Style
	OverlayHint    st.Style
	OverlayBox     st.Style
	OverlayWrapper st.Style
	Shortcut       st.Style
}

var styles = Styles{
	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(2).
		Background(st.RGB(20, 20, 30)),

	Title: st.S().
		Width(st.Percent(100)).
		Padding(1).
		Background(st.RGB(50, 50, 80)).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	Hint: st.S().
		Margin(1, 0).
		Foreground(st.RGB(148, 163, 184)).
		TextAlign(st.TextAlignCenter),

	ToggleBtn: st.S().
		Border(st.EmptyBorder()).
		Padding(0, 1).
		Background(st.RGB(30, 58, 95)).
		Foreground(st.RGB(248, 250, 252)).
		Bold(true),

	OverlayTitle: st.S().
		Margin(0, 0, 1, 0).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	OverlayHint: st.S().
		Margin(1, 0, 0, 0),

	OverlayBox: st.S().
		Width(st.Cells(42)).
		Padding(1, 2).
		Border(st.DoubleBorder().
			Color(st.RGB(255, 100, 100))).
		Background(st.RGB(80, 40, 40)),

	OverlayWrapper: st.S().
		Display(st.DisplayFlex).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)),

	Shortcut: st.S().
		Bold(true),
}

func App() dom.Element {
	var (
		openBtn, closeBtn *el.ButtonElement
	)

	overlay := el.Box(styles.OverlayWrapper,
		el.Box(styles.OverlayBox,
			el.Box(styles.OverlayTitle, "I am an Overlay!"),
			"I am rendered in the Top Layer,\nabove the normal document flow.",
			el.Box(styles.OverlayHint,
				el.Span(styles.Shortcut, "[o]"),
				" close overlay",
			),
			el.Box(styles.OverlayHint,
				el.Button(styles.ToggleBtn, "Close Overlay").Ref(&closeBtn),
			),
		),
	)

	root := el.Box(styles.Root,
		el.Box(styles.Title, "Overlay API Example"),
		el.Box(styles.Hint, "Press [o] or click below to show/hide the top-layer overlay."),
		el.Button(styles.ToggleBtn, "Toggle Overlay").Ref(&openBtn),
	)

	overlayVisible := false
	toggleOverlay := func() {
		doc := root.OwnerDocument()
		if doc == nil {
			return
		}
		if overlayVisible {
			doc.HideOverlay(overlay)
			overlayVisible = false
			return
		}
		doc.ShowOverlay(overlay, 100)
		overlayVisible = true
	}

	openBtn.OnPress(toggleOverlay)
	closeBtn.OnPress(toggleOverlay)

	var keySub event.Subscription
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
				toggleOverlay()
			}
		})
	})

	root.OnDisconnect(func() {
		if overlayVisible {
			if doc := root.OwnerDocument(); doc != nil {
				doc.HideOverlay(overlay)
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

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := tui.New(b)
	eng.Mount(demoutil.WithExitBar(App(),
		demoutil.H("o", "toggle overlay"),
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
