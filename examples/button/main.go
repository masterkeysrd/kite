package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	el "github.com/masterkeysrd/kite/ports/tui/element"
	st "github.com/masterkeysrd/kite/ports/tui/style"
)

type Styles struct {
	Root       st.Style
	PrimaryBtn st.Style
	DefaultBtn st.Style
	DangerBtn  st.Style
	Title      st.Style
	Counter    st.Style
	HoverBtn   st.Style
}

var styles = Styles{
	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Background(st.RGB(20, 20, 20)),

	PrimaryBtn: st.S().
		Padding(0, 2).
		Background(st.RGB(60, 60, 100)).
		Foreground(color.White).
		Focus(st.S().
			Bold(true)).
		Hover(st.S().
			Background(st.RGB(80, 80, 140))).
		Active(st.S().
			Background(st.RGB(50, 50, 80))),

	DefaultBtn: st.S().
		Margin(1, 0, 0, 0),

	DangerBtn: st.S().
		Margin(1, 0, 0, 0).
		Padding(0, 2).
		Border(st.DoubleBorder()).
		Background(st.RGB(150, 40, 40)).
		Foreground(color.White).
		Bold(true).
		Hover(st.S().
			Background(st.RGB(200, 50, 50))),

	Title: st.S().
		Margin(0, 0, 1, 0).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	Counter: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(100, 255, 100)),

	HoverBtn: st.S().
		Padding(0, 2).
		Margin(1, 0, 0, 0).
		Hover(st.S().
			Background(st.RGB(70, 70, 70)).
			Foreground(color.White)),
}

func App() dom.Element {
	var (
		counter   *el.BoxElement
		increment *el.ButtonElement
		reset     *el.ButtonElement
	)

	root := el.Box(styles.Root,
		el.Box(styles.Title, "Button Component Demonstration"),
		el.Box(styles.Counter, "Clicks: 0").Ref(&counter),
		el.Button(styles.PrimaryBtn, "Click Me").Ref(&increment),
		el.Button(styles.HoverBtn, "Hover Me"),
		el.Button(styles.DefaultBtn, "Disabled").Disabled(true),
		el.Button(styles.DangerBtn, "DANGER").Ref(&reset),
	)

	count := 0

	increment.OnPress(func() {
		count++
		counter.SetTextf("Clicks: %d", count)
	})

	reset.OnPress(func() {
		count = 0
		counter.SetText("Clicks: 0 (Reset!)")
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

	eng := tui.New(b, tui.WithMouseMode(tui.MouseModeTrack))

	eng.Mount(demoutil.WithExitBar(App(),
		demoutil.H("Click", "activate"),
		demoutil.H("Tab", "focus"),
		demoutil.H("Space / Enter", "activate"),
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
