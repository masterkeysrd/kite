package core

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/ports/tui/element"
	"github.com/masterkeysrd/kite/ports/tui/style"
	"github.com/masterkeysrd/kite/website/wasm/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:    "doc-layout-grid",
		Rows:    4,
		Element: GridLayout,
	})
	demo.Register(demo.Spec{
		Name:    "doc-layout-table",
		Rows:    10,
		Element: SpanningTable,
	})
	demo.Register(demo.Spec{
		Name:    "doc-layout-scroll",
		Rows:    8,
		Element: ScrollPane,
	})
	demo.Register(demo.Spec{
		Name:    "doc-layout-flex",
		Cols:    38,
		Rows:    7,
		Element: FlexLayout,
	})
	demo.Register(demo.Spec{
		Name:    "doc-layout-list",
		Cols:    25,
		Rows:    8,
		Element: VirtualList,
	})
}

func GridLayout() dom.Element {
	//snippet:start doc-layout-grid
	columns := style.S().
		Display(style.DisplayGrid).
		GridTemplateColumns(style.Cells(18), style.Fr(2), style.Fr(1)).
		GridColumnGap(1)

	jobs := element.Box(
		element.Box("Job"),
		element.Box("Details").Style(style.S().GridColumn(style.GridLine(2))),
		element.Box("Status"),
		element.Box("Build"),
		element.Box("Waiting for a runner").Style(
			style.S().GridColumn(style.Span(2)),
		),
	).Style(columns)
	//snippet:end

	return element.Box(jobs).Style(demo.Default.Container)
}

func SpanningTable() dom.Element {
	//snippet:start doc-layout-table
	c := demo.Default.Colors
	cell := func(text string) *element.TableCellElement {
		return element.TD(text).Style(
			style.S().
				Border(style.SingleBorder().Color(c.Border)).
				Background(c.CardBg).
				Foreground(c.Text).
				Padding(0, 1),
		)
	}

	runs := element.Table(element.TBody(
		element.TR(cell("Queue").SetColSpan(2)),
		element.TR(cell("Release").SetRowSpan(2), cell("Build")),
		element.TR(cell("Publish")),
	))
	//snippet:end

	return element.Box(runs).Style(demo.Default.Container)
}

func ScrollPane() dom.Element {
	//snippet:start doc-layout-scroll
	c := demo.Default.Colors
	logPane := element.Box(
		element.Box("Queued"),
		element.Box("Building"),
		element.Box("Testing"),
		element.Box("Done"),
	).Style(
		style.S().
			Height(style.Cells(4)).
			Border(style.SingleBorder().Color(c.Border)).
			Background(c.CardBg).
			Foreground(c.Text).
			Padding(0, 1).
			OverflowY(style.OverflowAuto).
			ScrollbarY(true),
	)

	controls := element.Box(
		element.Button("Next line").
			Style(demo.Default.PrimaryButton).
			OnPress(func() { logPane.ScrollBy(0, 1) }),
		element.Button("Back to top").
			Style(demo.Default.Button).
			OnPress(func() { logPane.ScrollTo(0, 0) }),
	).Style(demo.Default.ButtonRow)
	//snippet:end

	return element.Box(logPane, controls).Style(
		demo.Default.Container.
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Gap(1, 0),
	)
}

func FlexLayout() dom.Element {
	//snippet:start doc-layout-flex
	direction := style.FlexRow
	track := style.S().
		Display(style.DisplayFlex).
		Width(style.Cells(34)).
		Gap(1)

	status := element.Text("All changes saved")
	summary := element.Box(status).Style(
		style.S().
			Flex(2).
			Background(demo.Default.Colors.AccentSoft),
	)
	publish := element.Button("Publish").
		Style(demo.Default.PrimaryButton.Flex(1)).
		OnPress(func() {
			status.SetData("Published")
		})

	toolbar := element.Box(summary, publish).Style(
		track.FlexDirection(direction),
	)
	toggle := element.Button("Switch axis").
		Style(demo.Default.Button).
		OnPress(func() {
			if direction == style.FlexRow {
				direction = style.FlexColumn
			} else {
				direction = style.FlexRow
			}
			toolbar.Style(track.FlexDirection(direction))
		})
	//snippet:end

	return element.Box(toolbar, toggle).Style(demo.Default.Column())
}

func VirtualList() dom.Element {
	//snippet:start doc-layout-list
	kinds := []style.ListStyleType{
		style.ListStyleDisc,
		style.ListStyleCircle,
		style.ListStyleDecimal,
	}
	index := 0

	checks := func(kind style.ListStyleType) dom.Node {
		lint, test := element.LI("Lint"), element.LI("Test")
		if kind == style.ListStyleDecimal {
			return element.OL(lint, test)
		}
		return element.UL(lint, test).Style(style.S().ListStyleType(kind))
	}

	list := element.Box(checks(kinds[index]))
	truncate := style.S().
		Width(style.Cells(17)).
		WhiteSpace(style.WhiteSpaceNoWrap).
		TextOverflow(style.TextOverflowEllipsis)

	title := element.Box("Continuous integration checks").Style(truncate)
	toggle := element.Button("Next marker").
		Style(demo.Default.Button).
		OnPress(func() {
			index = (index + 1) % len(kinds)
			list.RemoveChild(list.FirstChild())
			list.AddChild(checks(kinds[index]))
		})
	//snippet:end

	return element.Box(title, list, toggle).Style(demo.Default.Column())
}
