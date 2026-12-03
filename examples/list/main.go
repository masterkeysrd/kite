package main

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/masterkeysrd/kite/backend"
	"github.com/masterkeysrd/kite/backend/mock"
	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/style"
)

var (
	listHeaderStyle = style.S().
			Margin(1, 0, 0, 0).
			Underline(true)

	titleStyle = style.S().
			Margin(0, 0, 1, 0).
			Bold(true).
			TextAlign(style.TextAlignCenter)

	squareListStyle = style.S().ListStyleType(style.ListStyleSquare)

	contentContainerStyle = style.S().
				Width(style.Percent(90)).
				Margin(1, 0).
				Padding(1, 2).
				Border(style.SingleBorder())

	rootStyle = style.S().
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Padding(1, 2).
			Background(style.RGB(20, 20, 20))
)

// App constructs the portable list components demo UI tree.
func App() dom.Element {
	return element.Box(
		element.Box(
			element.Box("Kite List Components Demonstration").Style(titleStyle),

			element.Box("Unordered List (Default: Disc)").Style(listHeaderStyle),
			element.UL(
				element.LI("First item"),
				element.LI(
					"Second item with long text that should wrap around "+
						"the marker correctly if the container is narrow enough.",
				),
				element.LI("Third item"),
			),

			element.Box("Ordered List (Default: Decimal)").Style(listHeaderStyle),
			element.OL(
				element.LI("Initialize engine"),
				element.LI("Build DOM tree"),
				element.LI("Run frame loop"),
			),

			element.Box("Custom Markers (Square)").Style(listHeaderStyle),
			element.UL(
				element.LI("Customized UL"),
				element.LI("Uses Square markers via inheritance"),
			).Style(squareListStyle),

			element.Box("Nested Lists").Style(listHeaderStyle),
			element.UL(
				element.LI(
					"Item with nested list:",
					element.OL(
						element.LI("Nested Step A"),
						element.LI("Nested Step B"),
					),
				),
				element.LI("Another parent item"),
			),
		).Style(contentContainerStyle),
	).Style(rootStyle)
}

func main() {
	defer demoutil.SetupLogging()()

	var b backend.Backend
	if os.Getenv("USE_MOCK_BACKEND") == "1" {
		b = mock.New(80, 24)
	} else {
		var err error
		b, err = uv.New()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			return
		}
	}

	eng := engine.New(b, engine.Options{})
	eng.Mount(App())

	eng.Document().AddEventListener(event.EventKeyDown, func(e event.Event) {
		if ke, ok := e.(*event.KeyEvent); ok && ke.MatchString("f10") {
			eng.Dump("./example_dump.txt")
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
