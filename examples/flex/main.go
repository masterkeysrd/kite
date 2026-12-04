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
	Header                  st.Style
	InlineFlexItem          st.Style
	ColumnFlexItem          st.Style
	InlineFlexContainer     st.Style
	InlineFlexWrapper       st.Style
	FlexRowContainer        st.Style
	FlexColContainer        st.Style
	ReverseItemRed          st.Style
	ReverseItemGreen        st.Style
	ReverseItemBlue         st.Style
	FlexRowReverseContainer st.Style
	FlexOrderContainer      st.Style
	FlexWrapContainer       st.Style
	FlexWrapItem            st.Style
	Root                    st.Style
}

var styles = Styles{
	Header: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(255, 255, 0)),

	InlineFlexItem: st.S().
		Padding(0, 1).
		Background(st.RGB(150, 0, 0)),

	ColumnFlexItem: st.S().
		Width(st.Auto).
		Padding(0, 2).
		Background(st.RGB(180, 80, 0)),

	InlineFlexContainer: st.S().
		Display(st.DisplayInlineFlex).
		Gap(0, 1).
		Padding(0, 1).
		Border(st.SingleBorder()).
		Background(st.RGB(0, 80, 150)),

	InlineFlexWrapper: st.S().
		Margin(0, 0, 2, 0),

	FlexRowContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		JustifyContent(st.JustifyBetween).
		AlignItems(st.AlignCenter).
		Height(st.Cells(5)).
		Margin(0, 0, 2, 0).
		Padding(0, 2).
		Background(st.RGB(40, 40, 40)),

	FlexColContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		AlignItems(st.AlignEnd).
		Gap(1, 0).
		Width(st.Percent(50)).
		Margin(0, 0, 2, 0).
		Padding(1, 2).
		Background(st.RGB(30, 30, 60)),

	ReverseItemRed: st.S().
		Padding(0, 1).
		Background(st.RGB(200, 0, 0)),

	ReverseItemGreen: st.S().
		Padding(0, 1).
		Background(st.RGB(0, 200, 0)),

	ReverseItemBlue: st.S().
		Padding(0, 1).
		Background(st.RGB(0, 0, 200)),

	FlexRowReverseContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRowReverse).
		Gap(0, 2).
		Margin(0, 0, 2, 0).
		Padding(0, 2).
		Background(st.RGB(60, 30, 30)),

	FlexOrderContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Gap(2).
		Width(st.Percent(100)).
		Padding(0, 2).
		Border(st.SingleBorder()).
		Background(st.RGB(30, 60, 30)),

	FlexWrapContainer: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		FlexWrap(st.FlexWrapOn).
		Gap(1, 1).
		Width(st.Percent(100)).
		Margin(0, 0, 2, 0).
		Padding(1, 2).
		Background(st.RGB(80, 30, 80)),

	FlexWrapItem: st.S().
		Padding(0, 2).
		Border(st.SingleBorder()).
		Background(st.RGB(120, 60, 180)),

	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		OverflowY(st.OverflowAuto).
		Padding(1, 2).
		Background(st.RGB(15, 15, 15)),
}

func orderedItemStyle(base st.Style, order int) st.Style {
	return base.
		Flex(1).
		Order(order).
		Border(st.SingleBorder())
}

func rowItemStyle(i int) st.Style {
	return st.S().
		Height(st.Cells(1+i%2)).
		Padding(0, 2).
		Background(st.RGB(0, 120, 0))
}

// App constructs the portable Flexbox layout showcase UI tree.
func App() dom.Element {
	return el.Box(styles.Root,
		el.Box(styles.Header, "1. Inline Flex (Shrink-wrap content)"),
		el.Box(styles.InlineFlexWrapper,
			"Text before -> ",
			el.Box(styles.InlineFlexContainer,
				el.Box(styles.InlineFlexItem, "Item 1"),
				el.Box(styles.InlineFlexItem, "Item 2"),
				el.Box(styles.InlineFlexItem, "Item 3"),
			),
			" <- Text after",
		),
		el.Box(styles.Header, "2. Flex Row (Justify: Space-Between, Align: Center)"),
		el.Box(styles.FlexRowContainer,
			el.Box(rowItemStyle(1), "Row Item 1"),
			el.Box(rowItemStyle(2), "Row Item 2"),
			el.Box(rowItemStyle(3), "Row Item 3"),
			el.Box(rowItemStyle(4), "Row Item 4"),
		),
		el.Box(styles.Header, "3. Flex Column (Align: End)"),
		el.Box(styles.FlexColContainer,
			el.Box(styles.ColumnFlexItem, "Column Item 1 (Stays Right)"),
			el.Box(styles.ColumnFlexItem, "Column Item 2 (Stays Right)"),
			el.Box(styles.ColumnFlexItem, "Column Item 3 (Stays Right)"),
		),
		el.Box(styles.Header, "4. Flex Row Reverse"),
		el.Box(styles.FlexRowReverseContainer,
			el.Box(styles.ReverseItemRed, "Reverse Item 1"),
			el.Box(styles.ReverseItemGreen, "Reverse Item 2"),
			el.Box(styles.ReverseItemBlue, "Reverse Item 3"),
		),
		el.Box(styles.Header, "5. Flex Order Property"),
		el.Box(styles.FlexOrderContainer,
			el.Box(orderedItemStyle(styles.ReverseItemRed, 3), "First in DOM (Order 3)"),
			el.Box(orderedItemStyle(styles.ReverseItemGreen, 1), "Second in DOM (Order 1)"),
			el.Box(orderedItemStyle(styles.ReverseItemBlue, 2), "Third in DOM (Order 2)"),
		),
		el.Box(styles.Header, "6. Flex Wrap (Wrap items onto multiple lines)"),
		el.Box(styles.FlexWrapContainer,
			el.Box(styles.FlexWrapItem, "Long Item 1"),
			el.Box(styles.FlexWrapItem, "Long Item 2"),
			el.Box(styles.FlexWrapItem, "Long Item 3"),
			el.Box(styles.FlexWrapItem, "Long Item 4"),
			el.Box(styles.FlexWrapItem, "Long Item 5"),
			el.Box(styles.FlexWrapItem, "Long Item 6"),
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
