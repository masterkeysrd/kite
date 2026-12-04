package main

import (
	"context"
	"errors"
	"fmt"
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
	Root            st.Style
	Focus           st.Style
	Checkbox        st.Style
	Title           st.Style
	CheckboxLabel   st.Style
	CheckboxStatus  st.Style
	CheckboxRow     st.Style
	RadioGroupLabel st.Style
	RadioGroup      st.Style
	RadioStatus     st.Style
	ContentWrapper  st.Style
}

var styles = Styles{
	Root: st.S().
		Display(st.DisplayFlex).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Background(st.RGB(15, 15, 15)),

	Focus: st.S().
		Focus(st.S().
			Foreground(st.RGB(255, 215, 0))),

	Checkbox: st.S().
		Focus(st.S().
			Foreground(st.RGB(255, 215, 0))).
		Margin(0, 1, 0, 0),

	Title: st.S().
		Margin(0, 0, 1, 0).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	CheckboxLabel: st.S().
		Margin(0, 1, 0, 0).
		Bold(true),

	CheckboxStatus: st.S().
		Foreground(st.RGB(100, 200, 255)),

	CheckboxRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		AlignItems(st.AlignCenter).
		Margin(0, 0, 2, 0),

	RadioGroupLabel: st.S().
		Margin(0, 0, 1, 0).
		Bold(true),

	RadioGroup: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn),

	RadioStatus: st.S().
		Margin(1, 0, 0, 0).
		Foreground(st.RGB(100, 255, 100)),

	ContentWrapper: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignStart).
		Width(st.Percent(80)).
		Height(st.Percent(80)).
		Padding(1, 2).
		Border(st.SingleBorder()).
		Background(st.RGB(30, 30, 30)),
}

func App() dom.Element {
	var (
		cb          *el.CheckboxElement
		cbStatus    *el.BoxElement
		rg          *el.RadioGroupElement
		radioStatus *el.BoxElement
	)

	root := el.Box(styles.Root,
		el.Box(styles.ContentWrapper,
			el.Box(styles.Title, "Checkbox and Radio Components"),
			el.Label(styles.CheckboxRow,
				el.Span(styles.CheckboxLabel, "Checkbox:"),
				el.Checkbox(false).Style(styles.Checkbox).Ref(&cb),
				el.Box(styles.CheckboxStatus, "Unchecked").Ref(&cbStatus),
			),
			el.Box(styles.RadioGroupLabel, "Radio Group:"),
			el.RadioGroup(styles.RadioGroup,
				el.Label(el.Radio("option1").Style(styles.Focus), " Option 1"),
				el.Label(el.Radio("option2").Style(styles.Focus), " Option 2"),
				el.Label(el.Radio("option3").Style(styles.Focus), " Option 3"),
			).Ref(&rg),
			el.Box(styles.RadioStatus, "None selected").Ref(&radioStatus),
		),
	)

	cb.OnChange(func(checked bool) {
		if checked {
			cbStatus.SetText("Checked")
			return
		}
		cbStatus.SetText("Unchecked")
	})

	rg.OnChange(func(val string) {
		radioStatus.SetText("Selected: " + val)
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
		demoutil.H("Click / Space", "toggle or select"),
		demoutil.H("Tab", "focus"),
		demoutil.H("Arrows", "select radio"),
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
