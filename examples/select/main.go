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
	Dropdown       st.Style
	Title          st.Style
	PickLabel      st.Style
	PickerRow      st.Style
	SelectedStatus st.Style
	StatusRow      st.Style
	Card           st.Style
	Root           st.Style
}

var styles = Styles{
	Dropdown: st.S().
		Width(st.Cells(25)),

	Title: st.S().
		Margin(0, 0, 1, 0).
		Background(st.RGB(60, 60, 120)).
		Foreground(color.White).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	PickLabel: st.S().
		Bold(true),

	PickerRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter).
		Gap(0, 1).
		Margin(1, 0, 2, 0),

	SelectedStatus: st.S().
		Foreground(st.RGB(100, 255, 100)).
		Bold(true),

	StatusRow: st.S().
		Margin(0, 0, 2, 0).
		Border(
			st.SingleBorder().
				Left(false).
				Right(false).
				Top(false).
				Color(st.RGB(50, 50, 50)),
		),

	Card: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		JustifyContent(st.JustifyStart).
		AlignItems(st.AlignStart).
		Width(st.Cells(50)).
		Height(st.Auto).
		Padding(1, 3).
		Border(st.SingleBorder().Color(st.RGB(100, 100, 100))).
		Background(st.RGB(30, 30, 30)),

	Root: st.S().
		Display(st.DisplayFlex).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Background(st.RGB(15, 15, 20)),
}

func App() dom.Element {
	var (
		sel    *el.SelectElement
		status *el.SpanElement
	)

	root := el.Box(styles.Root,
		el.Box(styles.Card,
			el.Box(styles.Title, "Select Component Demo"),
			el.Box(styles.PickerRow,
				el.Span(styles.PickLabel, "Pick a language:"),
				el.Select(styles.Dropdown,
					el.Option("Go", "go"),
					el.Option("Rust", "rust"),
					el.Option("C++", "cpp"),
					el.Option("Zig", "zig"),
					el.Option("Python", "python"),
					el.Option("TypeScript", "ts"),
				).Ref(&sel),
			),
			el.Box(styles.StatusRow,
				"Selected: ",
				el.Span(styles.SelectedStatus, "(none)").Ref(&status),
			),
		),
	)

	sel.OnChange(func(value string) { status.SetText(value) })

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
		demoutil.H("Click / Space / Enter", "toggle"),
		demoutil.H("Arrows", "navigate"),
		demoutil.H("Enter", "select"),
		demoutil.H("Esc / click outside", "close"),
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
