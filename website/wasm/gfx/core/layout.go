package core

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/website/wasm/gfx/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:    "doc-layout-grid",
		Width:   420,
		Height:  76,
		Element: GridLayout,
	})
	demo.Register(demo.Spec{
		Name:    "doc-layout-table",
		Width:   260,
		Height:  120,
		Element: SpanningTable,
	})
	demo.Register(demo.Spec{
		Name:    "doc-layout-scroll",
		Width:   280,
		Height:  116,
		Element: ScrollPane,
	})
	demo.Register(demo.Spec{
		Name:    "doc-layout-flex",
		Width:   360,
		Height:  140,
		Element: FlexLayout,
	})
	demo.Register(demo.Spec{
		Name:    "doc-layout-list",
		Width:   240,
		Height:  132,
		Element: VirtualList,
	})
}

var gridStyles = struct {
	Container style.Style
	Columns   style.Style
	Details   style.Style
	Waiting   style.Style
}{
	Container: demo.Default.Container,
	Columns: style.S().
		Display(style.DisplayGrid).
		GridTemplateColumns(style.Px(140), style.Fr(2), style.Fr(1)).
		GridColumnGap(8),
	Details: style.S().GridColumn(style.GridLine(2)),
	Waiting: style.S().GridColumn(style.Span(2)),
}

var tableStyles = struct {
	Container style.Style
	Cell      style.Style
}{
	Container: demo.Default.Container,
	Cell: style.S().
		Border(style.BorderAll(1, demo.Default.Colors.Border)).
		Background(demo.Default.Colors.CardBg).
		Color(demo.Default.Colors.Text).
		Padding(5, 10),
}

var scrollStyles = struct {
	Column   style.Style
	PaneBase style.Style
	Row      style.Style
	Primary  style.Style
	Button   style.Style
}{
	Column: demo.Default.Column(),
	PaneBase: style.S().
		Width(style.Px(240)).
		Border(style.BorderRounded(1, demo.Default.Colors.Border, 6)).
		Background(demo.Default.Colors.CardBg).
		Color(demo.Default.Colors.Text).
		Padding(4, 10),
	Row:     demo.Default.ButtonRow,
	Primary: demo.Default.PrimaryButton,
	Button:  demo.Default.Button,
}

var flexStyles = struct {
	Column      style.Style
	SummaryBase style.Style
	Primary     style.Style
	Toggle      style.Style
}{
	Column: demo.Default.Column(),
	SummaryBase: style.S().
		Padding(6, 10).
		Background(demo.Default.Colors.AccentSoft),
	Primary: demo.Default.PrimaryButton,
	Toggle:  demo.Default.Button,
}

var listStyles = struct {
	Column style.Style
	Title  style.Style
	Button style.Style
}{
	Column: demo.Default.Column(),
	Title: style.S().
		Width(style.Px(140)).
		WhiteSpace(style.WhiteSpaceNoWrap).
		TextOverflow(style.TextOverflowEllipsis),
	Button: demo.Default.Button,
}

func GridLayout() dom.Element {
	//snippet:start doc-layout-grid
	columns := style.S().
		Display(style.DisplayGrid).
		GridTemplateColumns(style.Px(140), style.Fr(2), style.Fr(1)).
		GridColumnGap(8)
	details := style.S().GridColumn(style.GridLine(2))
	waiting := style.S().GridColumn(style.Span(2))

	jobs := element.View(columns,
		element.View("Job"),
		element.View(details, "Details"),
		element.View("Status"),
		element.View("Build"),
		element.View(waiting, "Waiting for a runner"),
	)
	//snippet:end

	return element.View(gridStyles.Container, jobs)
}

func SpanningTable() dom.Element {
	//snippet:start doc-layout-table
	root := element.View(tableStyles.Container,
		element.Table(
			element.TBody(
				element.TR(
					element.TD(tableStyles.Cell, "Queue").SetColSpan(2),
				),
				element.TR(
					element.TD(tableStyles.Cell, "Release").SetRowSpan(2),
					element.TD(tableStyles.Cell, "Build"),
				),
				element.TR(
					element.TD(tableStyles.Cell, "Publish"),
				),
			),
		).Style(style.S().BorderCollapse(style.BorderCollapse)),
	)
	//snippet:end

	return root
}

func ScrollPane() dom.Element {
	//snippet:start doc-layout-scroll
	pane := scrollStyles.PaneBase.
		Height(style.Px(48)).
		OverflowY(style.OverflowAuto).
		ScrollbarY(true)

	var (
		logPane *element.ViewElement
		nextBtn *element.ButtonElement
		topBtn  *element.ButtonElement
	)

	root := element.View(scrollStyles.Column,
		element.View(pane,
			element.View("Queued"),
			element.View("Building"),
			element.View("Testing"),
			element.View("Done"),
		).Ref(&logPane),
		element.View(scrollStyles.Row,
			element.Button(scrollStyles.Primary, "Next line").
				Ref(&nextBtn),
			element.Button(scrollStyles.Button, "Back to top").
				Ref(&topBtn),
		),
	)

	nextBtn.OnPress(func() {
		logPane.ScrollBy(0, 18)
	})

	topBtn.OnPress(func() {
		logPane.ScrollTo(0, 0)
	})
	//snippet:end

	return root
}

func FlexLayout() dom.Element {
	//snippet:start doc-layout-flex
	track := style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexRow).
		Width(style.Px(320)).
		Gap(8)
	summary := flexStyles.SummaryBase.Flex(2)
	publish := flexStyles.Primary.Flex(1)

	var (
		status     *element.ViewElement
		toolbar    *element.ViewElement
		publishBtn *element.ButtonElement
		toggleBtn  *element.ButtonElement
	)

	root := element.View(flexStyles.Column,
		element.View(track,
			element.View(summary, "All changes saved").
				Ref(&status),
			element.Button(publish, "Publish").
				Ref(&publishBtn),
		).Ref(&toolbar),
		element.Button(flexStyles.Toggle, "Switch axis").
			Ref(&toggleBtn),
	)

	direction := style.FlexRow

	publishBtn.OnPress(func() {
		status.SetText("Published")
	})

	toggleBtn.OnPress(func() {
		if direction == style.FlexRow {
			direction = style.FlexColumn
		} else {
			direction = style.FlexRow
		}
		toolbar.SetStyle(track.FlexDirection(direction))
	})
	//snippet:end

	return root
}

func VirtualList() dom.Element {
	//snippet:start doc-layout-list
	var (
		list      *element.ViewElement
		toggleBtn *element.ButtonElement
	)

	root := element.View(listStyles.Column,
		element.View(listStyles.Title, "Continuous integration checks"),
		element.View(
			element.UL(
				element.LI("Lint"),
				element.LI("Test"),
			),
		).Ref(&list),
		element.Button(listStyles.Button, "Next marker").
			Ref(&toggleBtn),
	)

	kinds := []style.ListStyleType{
		style.ListStyleDisc,
		style.ListStyleCircle,
		style.ListStyleDecimal,
	}
	index := 0

	toggleBtn.OnPress(func() {
		index = (index + 1) % len(kinds)
		lint, test := element.LI("Lint"), element.LI("Test")
		var next dom.Node
		if kinds[index] == style.ListStyleDecimal {
			next = element.OL(lint, test)
		} else {
			next = element.UL(style.S().ListStyleType(kinds[index]), lint, test)
		}
		list.RemoveChild(list.FirstChild())
		list.AddChild(next)
	})
	//snippet:end

	return root
}
