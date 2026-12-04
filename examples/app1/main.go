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
	Header          st.Style
	HighlightSpan   st.Style
	AtomicBox       st.Style
	Paragraph       st.Style
	FeaturesSection st.Style
	FlexContainer   st.Style
	Col1            st.Style
	Col2            st.Style
	Table           st.Style
	TableSection    st.Style
	ContentWrapper  st.Style
	Root            st.Style
}

var styles = Styles{
	Header: st.S().
		Width(st.Percent(100)).
		Margin(0, 0, 1, 0).
		Background(st.RGB(100, 0, 200)).
		TextAlign(st.TextAlignCenter),

	HighlightSpan: st.S().
		Background(st.Hex("#ffffff")).
		Foreground(color.Black),

	AtomicBox: st.S().
		Display(st.DisplayInlineBlock).
		Width(st.Cells(10)).
		Height(st.Cells(3)).
		Margin(0, 1).
		Border(st.SingleBorder()).
		Background(st.RGB(0, 200, 100)),

	Paragraph: st.S().
		AlignItems(st.AlignCenter),

	FeaturesSection: st.S().
		Margin(1, 0).
		Padding(1).
		Background(st.RGB(40, 40, 60)),

	FlexContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		FlexWrap(st.FlexWrapOn).
		Gap(1, 2).
		Width(st.Percent(100)).
		Margin(1, 0).
		Padding(1).
		Background(st.RGB(50, 50, 50)),

	Col1: st.S().
		Width(st.Percent(30)),

	Col2: st.S().
		Width(st.Percent(70)),

	Table: st.S().
		Width(st.Percent(100)).
		Border(st.SingleBorder()),

	TableSection: st.S().
		Margin(1, 0).
		Padding(1).
		Background(st.RGB(20, 60, 20)),

	ContentWrapper: st.S().
		Width(st.Percent(80)).
		Height(st.Auto).
		Margin(1, 2).
		Padding(1, 2).
		Border(st.SingleBorder().
			Color(st.RGB(200, 200, 200))).
		Background(st.RGB(30, 30, 30)),

	Root: st.S().
		OverflowY(st.OverflowAuto).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(2, 4).
		Background(st.RGB(0, 0, 255)),
}

func itemStyle(i int) st.Style {
	return st.S().
		Flex(1, 1, st.Cells(10)).
		Width(st.Cells(12)).
		Height(st.Cells(3)).
		Border(st.SingleBorder()).
		Background(st.RGB(uint8(40*i), 100, 150))
}

func App() dom.Element {
	flexItems := make([]any, 0, 6)
	for i := 1; i <= 6; i++ {
		flexItems = append(flexItems, el.Box(itemStyle(i), fmt.Sprintf("Flex Item %d", i)))
	}

	return el.Box(styles.Root,
		el.Box(styles.ContentWrapper,
			el.Box(styles.Header, "Kite Layout Engine Test"),
			el.Box(styles.Paragraph,
				"This is a demonstration of ",
				el.Span(styles.HighlightSpan, "inline elements"),
				" and ",
				el.Box(styles.AtomicBox, "Atomic!"),
				" working together in a single flow.",
			),
			el.Box(styles.FeaturesSection,
				"Available Features:",
				el.UL(
					el.LI("Full LayoutNG engine"),
					el.LI("Interactive DOM components"),
					el.LI("Flexible styling system"),
				),
			),
			el.Box(styles.FlexContainer, flexItems),
			el.Box(styles.TableSection,
				"Grid Layout (Table):",
				el.Table(styles.Table,
					el.TR(
						el.TD(styles.Col1, "Header 1"),
						el.TD(styles.Col2, "Header 2"),
					),
					el.TR(
						el.TD("Row 1, Cell 1"),
						el.TD("Row 1, Cell 2"),
					),
				),
			),
		),
	)
}

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := tui.New(b)
	eng.Mount(demoutil.WithExitBar(App(), demoutil.H("q / Ctrl+C", "quit")))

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
