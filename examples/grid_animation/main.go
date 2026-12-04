package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	el "github.com/masterkeysrd/kite/ports/tui/element"
	st "github.com/masterkeysrd/kite/ports/tui/style"
)

type Styles struct {
	GridContainer st.Style
	Button        st.Style
	Title         st.Style
	ButtonWrapper st.Style
	Root          st.Style
}

var styles = Styles{
	GridContainer: st.S().
		Display(st.DisplayGrid).
		Gap(1).
		GridTemplateColumns(st.Repeat(3, st.Fr(1))...).
		GridTemplateRows(st.Repeat(2, st.Fr(1))...).
		Height(st.Cells(10)).
		Padding(1).
		Border(st.SingleBorder()),

	Button: st.S().
		Padding(0, 2).
		Border(st.SingleBorder()).
		Background(st.RGB(255, 69, 0)).
		Foreground(color.White).
		Bold(true).
		Focus(st.S().
			Border(st.SingleBorder().Color(st.RGB(255, 215, 0))).
			Background(st.RGB(255, 99, 71)),
		),

	Title: st.S().
		Margin(0, 0, 2, 0).
		Foreground(st.RGB(0, 255, 200)).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	ButtonWrapper: st.S().
		Margin(2, 0, 0, 0),

	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(2, 4).
		Background(st.RGB(20, 20, 25)),
}

func itemStyle(bg color.Color) st.Style {
	return st.S().
		Display(st.DisplayFlex).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Border(st.SingleBorder()).
		Background(bg).
		Bold(true)
}

func App() dom.Element {
	var (
		gridContainer *el.BoxElement
		triggerBtn    *el.ButtonElement
	)

	const buttonLabel = "Animate Grid Tracks"
	root := el.Box(styles.Root,
		el.Box(styles.Title, "⚡ Grid Animation Interpolator Showcase ⚡"),
		el.Box(styles.GridContainer,
			el.Box(itemStyle(st.RGB(150, 50, 50)), "Item 1"),
			el.Box(itemStyle(st.RGB(50, 150, 50)), "Item 2"),
			el.Box(itemStyle(st.RGB(50, 50, 150)), "Item 3"),
			el.Box(itemStyle(st.RGB(150, 150, 50)), "Item 4"),
			el.Box(itemStyle(st.RGB(150, 50, 150)), "Item 5"),
			el.Box(itemStyle(st.RGB(50, 150, 150)), "Item 6"),
		).Ref(&gridContainer),
		el.Box(styles.ButtonWrapper,
			el.Button(styles.Button, buttonLabel).Ref(&triggerBtn),
		),
	)

	startCols := styles.GridContainer.GridTemplateColumnsOpt().Value()
	endCols := []st.GridTrackSize{st.Fr(3), st.Fr(1), st.Cells(10)}

	var playback *animation.Playback
	forward := true

	triggerBtn.OnPress(func() {
		if !playback.IsDone() {
			return
		}
		triggerBtn.SetText("Animating...")

		start, end := startCols, endCols
		if !forward {
			start, end = end, start
		}

		from := st.S().
			GridTemplateColumns(start...)
		to := st.S().
			GridTemplateColumns(end...)
		opts := animation.Options{
			Duration: time.Second,
			Easing:   animation.EaseInOutCubic,
			OnComplete: func() {
				forward = !forward
				triggerBtn.SetText(buttonLabel)
			},
		}
		playback = gridContainer.Animate(from, to, opts)
	})

	root.OnDisconnect(func() {
		playback.Cancel()
		triggerBtn.SetText(buttonLabel)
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
		demoutil.H("Tab", "focus"),
		demoutil.H("Space", "activate"),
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
