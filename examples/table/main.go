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
	DefaultCell       st.Style
	TableGrid         st.Style
	Row               st.Style
	NameColumn        st.Style
	RoleColumn        st.Style
	WellFormedTable   st.Style
	SectionHeader     st.Style
	Col1Width         st.Style
	Col2Width         st.Style
	MalformedTable    st.Style
	TableHeaderBorder st.Style
	TableFooterBorder st.Style
	Root              st.Style
}

var styles = Styles{
	DefaultCell: st.S().
		Width(st.Percent(100)).
		Border(cellBorder),

	TableGrid: st.S().
		Width(st.Percent(100)).
		Border(st.SingleBorder().Color(st.RGB(100, 255, 100))),

	Row: st.S().
		Width(st.Percent(50)).
		Border(cellBorder),

	NameColumn: st.S().
		Width(st.Cells(15)).
		Border(cellBorder),

	RoleColumn: st.S().
		Width(st.Cells(20)).
		Border(cellBorder),

	WellFormedTable: st.S().
		Width(st.Percent(100)).
		Border(st.SingleBorder().Color(st.RGB(100, 100, 255))),

	SectionHeader: st.S().
		Margin(1, 0),

	Col1Width: st.S().
		Width(st.Cells(15)),

	Col2Width: st.S().
		Width(st.Cells(20)),

	MalformedTable: st.S().
		Width(st.Percent(100)).
		Border(st.SingleBorder().Color(st.RGB(255, 100, 100))),

	TableHeaderBorder: st.S().
		Border(st.SingleBorder().
			Top(false).
			Right(false).
			Left(false)),

	TableFooterBorder: st.S().
		Border(st.SingleBorder().
			Bottom(false).
			Right(false).
			Left(false)),

	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Gap(2, 0).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		OverflowY(st.OverflowAuto).
		Padding(2, 4).
		Background(st.RGB(30, 30, 30)),
}

var cellBorder = st.SingleBorder().Color(st.RGB(255, 255, 100))

func App() dom.Element {
	return el.Box(styles.Root,
		el.Box(styles.SectionHeader, "Well-formed Table"),
		el.Table(styles.WellFormedTable,
			el.TR(styles.Row,
				el.TD(styles.NameColumn, "Name"),
				el.TD(styles.RoleColumn, "Role"),
			),
			el.TR(styles.Row,
				el.TD(styles.DefaultCell, "Alice"),
				el.TD(styles.DefaultCell, "Developer"),
			),
			el.TR(styles.Row,
				el.TD(styles.DefaultCell, "Total Users: 1 (Spanning)").SetColSpan(2),
			),
		),
		el.Box(styles.SectionHeader, "Malformed Table (Cells without Rows)"),
		el.Table(styles.MalformedTable,
			el.TD(styles.Col1Width, "Direct Cell 1"),
			el.TD(styles.Col2Width, "Direct Cell 2"),
		),
		el.Box(styles.SectionHeader, "Grouped Table (thead, tbody, tfoot)"),
		el.Table(styles.TableGrid,
			el.THead(styles.TableHeaderBorder,
				el.TR(
					el.TD(styles.Col1Width, "Header Col 1"),
					el.TD(styles.Col2Width, "Header Col 2"),
				),
			),
			el.TBody(
				el.TR(
					el.TD("Body Row 1, C1"),
					el.TD("Body Row 1, C2"),
				),
				el.TR(
					el.TD("Body Row 2, C1"),
					el.TD("Body Row 2, C2"),
				),
			),
			el.TFoot(styles.TableFooterBorder,
				el.TR(
					el.TD("Footer 1"),
					el.TD("Footer 2"),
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
