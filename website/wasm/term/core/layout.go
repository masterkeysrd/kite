package core

import (
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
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

var gridStyles = struct {
	Container style.Style
	Columns   style.Style
	Details   style.Style
	Waiting   style.Style
}{
	Container: demo.Default.Container,
	Columns: style.S().
		Display(style.DisplayGrid).
		GridTemplateColumns(style.Cells(18), style.Fr(2), style.Fr(1)).
		GridColumnGap(1),
	Details: style.S().GridColumn(style.GridLine(2)),
	Waiting: style.S().GridColumn(style.Span(2)),
}

var tableStyles = struct {
	Container style.Style
	Cell      style.Style
}{
	Container: demo.Default.Container,
	Cell: style.S().
		Border(style.SingleBorder().Color(demo.Default.Colors.Border)).
		Background(demo.Default.Colors.CardBg).
		Foreground(demo.Default.Colors.Text).
		Padding(0, 1),
}

var scrollStyles = struct {
	Column   style.Style
	PaneBase style.Style
	Row      style.Style
	Primary  style.Style
	Button   style.Style
}{
	Column: demo.Default.Container.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Gap(1, 0),
	PaneBase: style.S().
		Border(style.SingleBorder().Color(demo.Default.Colors.Border)).
		Background(demo.Default.Colors.CardBg).
		Foreground(demo.Default.Colors.Text).
		Padding(0, 1),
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
	Column:      demo.Default.Column(),
	SummaryBase: style.S().Background(demo.Default.Colors.AccentSoft),
	Primary:     demo.Default.PrimaryButton,
	Toggle:      demo.Default.Button,
}

var listStyles = struct {
	Column style.Style
	Title  style.Style
	Button style.Style
}{
	Column: demo.Default.Column(),
	Title: style.S().
		Width(style.Cells(17)).
		WhiteSpace(style.WhiteSpaceNoWrap).
		TextOverflow(style.TextOverflowEllipsis),
	Button: demo.Default.Button,
}

func GridLayout() dom.Element {
	//snippet:start doc-layout-grid
	columns := style.S().
		Display(style.DisplayGrid).
		GridTemplateColumns(style.Cells(18), style.Fr(2), style.Fr(1)).
		GridColumnGap(1)
	details := style.S().GridColumn(style.GridLine(2))
	waiting := style.S().GridColumn(style.Span(2))

	jobs := element.Box(columns,
		element.Box("Job"),
		element.Box(details, "Details"),
		element.Box("Status"),
		element.Box("Build"),
		element.Box(waiting, "Waiting for a runner"),
	)
	//snippet:end

	return element.Box(gridStyles.Container, jobs)
}

func SpanningTable() dom.Element {
	//snippet:start doc-layout-table
	root := element.Box(tableStyles.Container,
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
		Height(style.Cells(4)).
		OverflowY(style.OverflowAuto).
		ScrollbarY(true)

	var (
		logPane *element.BoxElement
		nextBtn *element.ButtonElement
		topBtn  *element.ButtonElement
	)

	root := element.Box(scrollStyles.Column,
		element.Box(pane,
			element.Box("Queued"),
			element.Box("Building"),
			element.Box("Testing"),
			element.Box("Done"),
		).Ref(&logPane),
		element.Box(scrollStyles.Row,
			element.Button(scrollStyles.Primary, "Next line").
				Ref(&nextBtn),
			element.Button(scrollStyles.Button, "Back to top").
				Ref(&topBtn),
		),
	)

	nextBtn.OnPress(func() {
		logPane.ScrollBy(0, 1)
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
		Width(style.Cells(34)).
		Gap(1)
	summary := flexStyles.SummaryBase.Flex(2)
	publish := flexStyles.Primary.Flex(1)

	var (
		status     *element.BoxElement
		toolbar    *element.BoxElement
		publishBtn *element.ButtonElement
		toggleBtn  *element.ButtonElement
	)

	root := element.Box(flexStyles.Column,
		element.Box(track,
			element.Box(summary, "All changes saved").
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
		list      *element.BoxElement
		toggleBtn *element.ButtonElement
	)

	root := element.Box(listStyles.Column,
		element.Box(listStyles.Title, "Continuous integration checks"),
		element.Box(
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
