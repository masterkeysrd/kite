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
	ListHeader       st.Style
	Title            st.Style
	SquareList       st.Style
	ContentContainer st.Style
	Root             st.Style
}

var styles = Styles{
	ListHeader: st.S().
		Margin(1, 0, 0, 0).
		Underline(true),

	Title: st.S().
		Margin(0, 0, 1, 0).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	SquareList: st.S().
		ListStyleType(st.ListStyleSquare),

	ContentContainer: st.S().
		Width(st.Percent(90)).
		Margin(1, 0).
		Padding(1, 2).
		Border(st.SingleBorder()),

	Root: st.S().
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		OverflowY(st.OverflowAuto).
		Padding(1, 2).
		Background(st.RGB(20, 20, 20)),
}

// App constructs the portable list components demo UI tree.
func App() dom.Element {
	return el.Box(styles.Root,
		el.Box(styles.ContentContainer,
			el.Box(styles.Title, "Kite List Components Demonstration"),
			el.Box(styles.ListHeader, "Unordered List (Default: Disc)"),
			el.UL(
				el.LI("First item"),
				el.LI(
					"Second item with long text that should wrap around "+
						"the marker correctly if the container is narrow enough.",
				),
				el.LI("Third item"),
			),
			el.Box(styles.ListHeader, "Ordered List (Default: Decimal)"),
			el.OL(
				el.LI("Initialize engine"),
				el.LI("Build DOM tree"),
				el.LI("Run frame loop"),
			),
			el.Box(styles.ListHeader, "Custom Markers (Square)"),
			el.UL(styles.SquareList,
				el.LI("Customized UL"),
				el.LI("Uses Square markers via inheritance"),
			),
			el.Box(styles.ListHeader, "Nested Lists"),
			el.UL(
				el.LI(
					"Item with nested list:",
					el.OL(
						el.LI("Nested Step A"),
						el.LI("Nested Step B"),
					),
				),
				el.LI("Another parent item"),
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
