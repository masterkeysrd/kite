package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/style"
)

var (
	defaultCellStyle = style.S().
				Width(style.Percent(100)).
				Border(style.SingleBorder().Color(style.RGB(255, 255, 100)))

	tableGridStyle = style.S().
			Width(style.Percent(100)).
			Border(style.SingleBorder().Color(style.RGB(100, 255, 100)))

	rowStyle = style.S().
			Width(style.Percent(50)).
			Border(style.SingleBorder().Color(style.RGB(255, 255, 100)))

	nameColumnStyle = style.S().
			Width(style.Cells(15)).
			Border(style.SingleBorder().Color(style.RGB(255, 255, 100)))

	roleColumnStyle = style.S().
			Width(style.Cells(20)).
			Border(style.SingleBorder().Color(style.RGB(255, 255, 100)))

	wellFormedTableStyle = style.S().
				Width(style.Percent(100)).
				Border(style.SingleBorder().Color(style.RGB(100, 100, 255)))

	sectionHeaderStyle = style.S().Margin(1, 0)
	col1WidthStyle     = style.S().Width(style.Cells(15))
	col2WidthStyle     = style.S().Width(style.Cells(20))

	malformedTableStyle = style.S().
				Width(style.Percent(100)).
				Border(style.SingleBorder().Color(style.RGB(255, 100, 100)))

	tableHeaderBorderStyle = style.S().
				Border(style.SingleBorder().Top(false).Right(false).Left(false))

	tableFooterBorderStyle = style.S().
				Border(style.SingleBorder().Bottom(false).Right(false).Left(false))

	rootStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Gap(2, 0).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Padding(2, 4).
			Background(style.RGB(30, 30, 30))
)

var styles = map[string]style.Style{
	"title":     defaultCellStyle,
	"table":     tableGridStyle,
	"th":        rowStyle,
	"tr":        rowStyle,
	"name_cell": nameColumnStyle,
	"role_cell": roleColumnStyle,
	"cell":      defaultCellStyle,
}

func main() {
	defer demoutil.SetupLogging()()
	parent, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := engine.New(b, engine.Options{})
	eng.Mount(App())

	fmt.Println("Starting engine...")
	time.Sleep(1 * time.Second) // allow terminal to catch up
	ctx, cancel := demoutil.ExitContext(parent, eng, "q", "ctrl+c")
	defer cancel()

	if _, err := devtools.Install(eng, devtools.Options{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}

func App() dom.Element {
	return element.Box(
		// Table 1: Well-formed
		element.Box("Well-formed Table").Style(styles["title"]),
		element.Table(
			element.TR(
				element.TD("Name").Style(styles["name_cell"]),
				element.TD("Role").Style(styles["role_cell"]),
			).Style(styles["tr"]),
			element.TR(
				element.TD("Alice").Style(styles["cell"]),
				element.TD("Developer").Style(styles["cell"]),
			).Style(styles["tr"]),
			element.TR(
				element.TD("Total Users: 1 (Spanning)").
					Style(styles["cell"]).
					SetColSpan(2),
			).Style(styles["tr"]),
		).Style(wellFormedTableStyle),

		// Table 2: Malformed Table
		element.Box("Malformed Table (Cells without Rows)").Style(sectionHeaderStyle),
		element.Table(
			// Directly add cells to table
			element.TD("Direct Cell 1").Style(col1WidthStyle),
			element.TD("Direct Cell 2").Style(col2WidthStyle),
		).Style(malformedTableStyle),

		// Table 3: Grouped Table (thead, tbody, tfoot)
		element.Box("Grouped Table (thead, tbody, tfoot)").Style(sectionHeaderStyle),
		element.Table(
			element.THead(
				element.TR(
					element.TD("Header Col 1").Style(col1WidthStyle),
					element.TD("Header Col 2").Style(col2WidthStyle),
				),
			).Style(tableHeaderBorderStyle),
			element.TBody(
				element.TR(
					element.TD("Body Row 1, C1"),
					element.TD("Body Row 1, C2"),
				),
				element.TR(
					element.TD("Body Row 2, C1"),
					element.TD("Body Row 2, C2"),
				),
			),
			element.TFoot(
				element.TR(
					element.TD("Footer 1"),
					element.TD("Footer 2"),
				),
			).Style(tableFooterBorderStyle),
		).Style(tableGridStyle),
	).Style(rootStyle)
}
