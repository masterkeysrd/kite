package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"

	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	kx "github.com/masterkeysrd/kite/kitex"
	"github.com/masterkeysrd/kite/kitex/kitexdt"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	st "github.com/masterkeysrd/kite/term/style"
)

var tabs = []demoutil.TabSpec{
	{ID: "flex", Label: "1: Flex"},
	{ID: "grid", Label: "2: Grid"},
	{ID: "table", Label: "3: Table"},
	{ID: "list", Label: "4: List"},
	{ID: "responsive", Label: "5: Responsive"},
}

// --- 1. Flex Tab ---

var (
	inlineFlexItem = st.S().Padding(0, 1).Background(st.RGB(150, 0, 0))
	colFlexItem    = st.S().Width(st.Auto).Padding(0, 2).Background(st.RGB(180, 80, 0))
	inlineFlexBox  = st.S().
			Display(st.DisplayInlineFlex).
			Gap(0, 1).
			Padding(0, 1).
			Border(st.SingleBorder().Color(demoutil.Line)).
			Background(st.RGB(0, 80, 150))
	flexRowBox = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexRow).
			JustifyContent(st.JustifyBetween).
			AlignItems(st.AlignCenter).
			Height(st.Cells(3)).
			Margin(0, 0, 1, 0).
			Padding(0, 2).
			Background(demoutil.StageBg)
	flexColBox = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexColumn).
			AlignItems(st.AlignEnd).
			Gap(0, 0).
			Width(st.Percent(55)).
			Margin(0, 0, 1, 0).
			Padding(0, 2).
			Background(st.RGB(30, 30, 60))
	revRed     = st.S().Padding(0, 1).Background(st.RGB(200, 0, 0))
	revGreen   = st.S().Padding(0, 1).Background(st.RGB(0, 170, 0))
	revBlue    = st.S().Padding(0, 1).Background(st.RGB(0, 0, 200))
	flexRevBox = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexRowReverse).
			Gap(0, 2).
			Margin(0, 0, 1, 0).
			Padding(0, 2).
			Background(st.RGB(60, 30, 30))
	flexOrderBox = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexRow).
			Gap(0, 2).
			Width(st.Percent(100)).
			Margin(0, 0, 1, 0).
			Padding(0, 2).
			Border(st.SingleBorder().Color(demoutil.Line)).
			Background(st.RGB(30, 60, 30))
	flexWrapBox = st.S().
			Display(st.DisplayFlex).
			FlexDirection(st.FlexRow).
			FlexWrap(st.FlexWrapOn).
			Gap(1, 1).
			Width(st.Percent(100)).
			Padding(1, 2).
			Background(st.RGB(80, 30, 80))
	flexWrapItem = st.S().
			Padding(0, 2).
			Border(st.SingleBorder().Color(demoutil.Line)).
			Background(st.RGB(120, 60, 180))
)

func orderedItemStyle(base st.Style, order int) st.Style {
	return base.Flex(1).Order(order).Border(st.SingleBorder().Color(demoutil.Line))
}

func rowItemStyle(i int) st.Style {
	return st.S().Height(st.Cells(1+i%2)).Padding(0, 2).Background(st.RGB(0, 120, 0))
}

var FlexTab = kx.FC("FlexTab", func(kx.NoProps) kx.Node {
	return term.Box(term.BoxProps{ID: "tab-panel-flex", Style: demoutil.PanelStyle},
		term.Box.Style(demoutil.SectionTitleStyle, kx.Text("1. Inline Flex (Shrink-wrap content)")),
		term.Box.Style(st.S().Margin(0, 0, 1, 0),
			kx.Text("Text before -> "),
			term.Box.Style(inlineFlexBox,
				term.Box.Style(inlineFlexItem, kx.Text("Item 1")),
				term.Box.Style(inlineFlexItem, kx.Text("Item 2")),
				term.Box.Style(inlineFlexItem, kx.Text("Item 3")),
			),
			kx.Text(" <- Text after"),
		),
		term.Box.Style(demoutil.SectionTitleStyle, kx.Text("2. Flex Row (Justify: Space-Between, Align: Center)")),
		term.Box.Style(flexRowBox,
			term.Box.Style(rowItemStyle(1), kx.Text("Row Item 1")),
			term.Box.Style(rowItemStyle(2), kx.Text("Row Item 2")),
			term.Box.Style(rowItemStyle(3), kx.Text("Row Item 3")),
			term.Box.Style(rowItemStyle(4), kx.Text("Row Item 4")),
		),
		term.Box.Style(demoutil.SectionTitleStyle, kx.Text("3. Flex Column (Align: End)")),
		term.Box.Style(flexColBox,
			term.Box.Style(colFlexItem, kx.Text("Column Item 1 (Stays Right)")),
			term.Box.Style(colFlexItem, kx.Text("Column Item 2 (Stays Right)")),
			term.Box.Style(colFlexItem, kx.Text("Column Item 3 (Stays Right)")),
		),
		term.Box.Style(demoutil.SectionTitleStyle, kx.Text("4. Flex Row Reverse")),
		term.Box.Style(flexRevBox,
			term.Box.Style(revRed, kx.Text("Reverse Item 1")),
			term.Box.Style(revGreen, kx.Text("Reverse Item 2")),
			term.Box.Style(revBlue, kx.Text("Reverse Item 3")),
		),
		term.Box.Style(demoutil.SectionTitleStyle, kx.Text("5. Flex Order Property")),
		term.Box.Style(flexOrderBox,
			term.Box.Style(orderedItemStyle(revRed, 3), kx.Text("First in DOM (Order 3)")),
			term.Box.Style(orderedItemStyle(revGreen, 1), kx.Text("Second in DOM (Order 1)")),
			term.Box.Style(orderedItemStyle(revBlue, 2), kx.Text("Third in DOM (Order 2)")),
		),
		term.Box.Style(demoutil.SectionTitleStyle, kx.Text("6. Flex Wrap (Wrap items onto multiple lines)")),
		term.Box.Style(flexWrapBox,
			term.Box.Style(flexWrapItem, kx.Text("Long Item 1")),
			term.Box.Style(flexWrapItem, kx.Text("Long Item 2")),
			term.Box.Style(flexWrapItem, kx.Text("Long Item 3")),
			term.Box.Style(flexWrapItem, kx.Text("Long Item 4")),
			term.Box.Style(flexWrapItem, kx.Text("Long Item 5")),
			term.Box.Style(flexWrapItem, kx.Text("Long Item 6")),
		),
	)
})

// --- 2. Grid Tab ---

var (
	gridBasic = st.S().
			Display(st.DisplayGrid).
			GridTemplateColumns(st.Repeat(2, st.Fr(1))...).
			GridTemplateRows(st.Repeat(2, st.Fr(1))...).
			Height(st.Auto).
			Border(st.SingleBorder().Color(demoutil.Line))

	gridSpanItem = st.S().
			GridColumn(st.Span(2)).
			Border(st.SingleBorder().Color(demoutil.Line)).
			Background(st.RGB(150, 0, 150))

	gridSpanning = st.S().
			Display(st.DisplayGrid).
			Gap(1).
			GridTemplateColumns(st.Repeat(2, st.Fr(1))...).
			GridTemplateRows(st.Repeat(2, st.Fr(1))...).
			Height(st.Auto).
			Border(st.SingleBorder().Color(demoutil.Line))

	gridAuto = st.S().
			Display(st.DisplayGrid).
			GridTemplateColumns(st.Repeat(3, st.Fr(1))...).
			GridColumnGap(4).
			GridRowGap(1).
			Height(st.Auto).
			Padding(1).
			Border(st.SingleBorder().Color(demoutil.Line))

	gridMixed = st.S().
			Display(st.DisplayGrid).
			GridTemplateColumns(st.Cells(10), st.Auto, st.Fr(1)).
			Height(st.Auto).
			Border(st.SingleBorder().Color(demoutil.Line))

	gridExp1 = st.S().GridColumn(st.GridLine(1)).GridRow(st.GridLine(1)).Border(st.SingleBorder()).Background(st.RGB(100, 0, 0))
	gridExp2 = st.S().GridColumn(st.GridLine(2)).GridRow(st.GridLine(2)).Border(st.SingleBorder()).Background(st.RGB(0, 100, 0))
	gridExp3 = st.S().GridColumn(st.GridLine(3)).GridRow(st.GridLine(3)).Border(st.SingleBorder()).Background(st.RGB(0, 0, 100))

	gridExplicit = st.S().
			Display(st.DisplayGrid).
			GridTemplateColumns(st.Repeat(3, st.Fr(1))...).
			GridTemplateRows(st.Repeat(3, st.Cells(3))...).
			Height(st.Auto).
			Border(st.SingleBorder().Color(demoutil.Line))

	holyHeaderFooter = st.S().
				GridColumn(st.Span(3)).
				Border(st.SingleBorder()).
				Background(st.RGB(150, 150, 150)).
				Foreground(demoutil.Black)
	holySidebar = st.S().Border(st.SingleBorder()).Background(st.RGB(100, 100, 100))
	holyContent = st.S().Border(st.SingleBorder()).Background(st.RGB(50, 50, 50))
	holyGrid    = st.S().
			Display(st.DisplayGrid).
			GridTemplateColumns(st.Cells(12), st.Fr(1), st.Cells(10)).
			GridTemplateRows(st.Cells(3), st.Fr(1), st.Cells(3)).
			Width(st.Percent(100)).
			Height(st.Cells(15)).
			Border(st.SingleBorder().Color(demoutil.Line))
)

func gridItemStyle(bg color.Color) st.Style {
	return st.S().
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Border(st.SingleBorder()).
		Background(bg)
}

type gridPreset struct {
	Label string
	Build func() kx.Node
}

var gridPresets = []gridPreset{
	{
		Label: "Basic",
		Build: func() kx.Node {
			return term.Box.Style(st.S().Width(st.Percent(100)),
				term.Box.Style(demoutil.SectionTitleStyle, kx.Text("1. Basic 2x2 Grid (1fr tracks)")),
				term.Box.Style(gridBasic,
					term.Box.Style(gridItemStyle(st.RGB(150, 0, 0)), kx.Text("1")),
					term.Box.Style(gridItemStyle(st.RGB(0, 150, 0)), kx.Text("2")),
					term.Box.Style(gridItemStyle(st.RGB(0, 0, 150)), kx.Text("3")),
					term.Box.Style(gridItemStyle(st.RGB(150, 150, 0)), kx.Text("4")),
				),
			)
		},
	},
	{
		Label: "Span",
		Build: func() kx.Node {
			return term.Box.Style(st.S().Width(st.Percent(100)),
				term.Box.Style(demoutil.SectionTitleStyle, kx.Text("2. Spanning Grid")),
				term.Box.Style(gridSpanning,
					term.Box.Style(gridSpanItem, kx.Text("Spans 2 Cols")),
					term.Box.Style(gridItemStyle(st.RGB(0, 150, 150)), kx.Text("3")),
					term.Box.Style(gridItemStyle(st.RGB(150, 150, 150)), kx.Text("4")),
				),
			)
		},
	},
	{
		Label: "Auto",
		Build: func() kx.Node {
			return term.Box.Style(st.S().Width(st.Percent(100)),
				term.Box.Style(demoutil.SectionTitleStyle, kx.Text("3. Auto Placement (with Gaps)")),
				term.Box.Style(gridAuto,
					term.Box.Style(gridItemStyle(st.RGB(100, 50, 0)), kx.Text("A")),
					term.Box.Style(gridItemStyle(st.RGB(0, 100, 50)), kx.Text("B")),
					term.Box.Style(gridItemStyle(st.RGB(50, 0, 100)), kx.Text("C")),
					term.Box.Style(gridItemStyle(st.RGB(100, 100, 100)), kx.Text("D")),
					term.Box.Style(gridItemStyle(st.RGB(50, 50, 50)), kx.Text("E")),
					term.Box.Style(gridItemStyle(st.RGB(0, 0, 0)), kx.Text("F")),
				),
			)
		},
	},
	{
		Label: "Mixed",
		Build: func() kx.Node {
			return term.Box.Style(st.S().Width(st.Percent(100)),
				term.Box.Style(demoutil.SectionTitleStyle, kx.Text("4. Mixed Tracks (Fixed, Auto, Fr)")),
				term.Box.Style(gridMixed,
					term.Box.Style(gridItemStyle(st.RGB(150, 0, 0)), kx.Text("Fixed 10")),
					term.Box.Style(gridItemStyle(st.RGB(0, 150, 0)), kx.Text("Auto (Shrink)")),
					term.Box.Style(gridItemStyle(st.RGB(0, 0, 150)), kx.Text("1fr (Rest)")),
				),
			)
		},
	},
	{
		Label: "Coords",
		Build: func() kx.Node {
			return term.Box.Style(st.S().Width(st.Percent(100)),
				term.Box.Style(demoutil.SectionTitleStyle, kx.Text("5. Explicit Coordinates")),
				term.Box.Style(gridExplicit,
					term.Box.Style(gridExp1, kx.Text("1,1")),
					term.Box.Style(gridExp2, kx.Text("2,2")),
					term.Box.Style(gridExp3, kx.Text("3,3")),
				),
			)
		},
	},
	{
		Label: "Grail",
		Build: func() kx.Node {
			return term.Box.Style(st.S().Width(st.Percent(100)),
				term.Box.Style(demoutil.SectionTitleStyle, kx.Text("6. Holy Grail Layout")),
				term.Box.Style(holyGrid,
					term.Box.Style(holyHeaderFooter, kx.Text("HEADER")),
					term.Box.Style(holySidebar, kx.Text("SIDEBAR")),
					term.Box.Style(holyContent, kx.Text("CONTENT")),
					term.Box.Style(holySidebar, kx.Text("RIGHT")),
					term.Box.Style(holyHeaderFooter, kx.Text("FOOTER")),
				),
			)
		},
	},
}

var GridTab = kx.FC("GridTab", func(kx.NoProps) kx.Node {
	viewIdx, setViewIdx := kx.UseState(0)

	selectView := func(idx int) {
		n := len(gridPresets)
		setViewIdx(((idx % n) + n) % n)
	}

	term.UseKeyboard(func(e event.KeyEvent) {
		switch {
		case e.MatchString("n") || e.MatchString(" "):
			selectView(viewIdx() + 1)
		case e.MatchString("p"):
			selectView(viewIdx() - 1)
		}
	}, viewIdx())

	buttons := make([]kx.Node, 0, len(gridPresets)+2)
	buttons = append(buttons, term.Button(term.ButtonProps{
		ID:      "grid-prev",
		Style:   demoutil.BtnStyle,
		OnPress: func() { selectView(viewIdx() - 1) },
	}, kx.Text("< Prev")))

	for i, preset := range gridPresets {
		idx := i
		s := demoutil.BtnStyle
		if idx == viewIdx() {
			s = demoutil.BtnActiveStyle
		}
		buttons = append(buttons, term.Button(term.ButtonProps{
			Key:     preset.Label,
			ID:      fmt.Sprintf("grid-preset-%d", idx),
			Style:   s,
			OnPress: func() { selectView(idx) },
		}, kx.Text(preset.Label)))
	}

	buttons = append(buttons, term.Button(term.ButtonProps{
		ID:      "grid-next",
		Style:   demoutil.BtnStyle,
		OnPress: func() { selectView(viewIdx() + 1) },
	}, kx.Text("Next >")))

	return term.Box(term.BoxProps{ID: "tab-panel-grid", Style: demoutil.PanelStyle},
		term.Box.Style(demoutil.HintStyle, kx.Textf("View %d/%d · Click a preset or press [Space / n] next, [p] prev", viewIdx()+1, len(gridPresets))),
		term.Box.Style(demoutil.ToolbarStyle, buttons...),
		gridPresets[viewIdx()].Build(),
	)
})

// --- 3. Table Tab ---

var (
	cellBorder = st.SingleBorder().Color(demoutil.Amber)

	tblDefaultCell = st.S().Width(st.Percent(100)).Border(cellBorder)
	tblRow         = st.S().Width(st.Percent(50)).Border(cellBorder)
	tblNameCol     = st.S().Width(st.Cells(15)).Border(cellBorder)
	tblRoleCol     = st.S().Width(st.Cells(20)).Border(cellBorder)
	tblWellFormed  = st.S().Width(st.Percent(100)).Border(st.SingleBorder().Color(demoutil.Accent))
	tblMalformed   = st.S().Width(st.Percent(100)).Border(st.SingleBorder().Color(demoutil.Rose))
	tblGrid        = st.S().Width(st.Percent(100)).Border(st.SingleBorder().Color(demoutil.Mint))
	tblCol1        = st.S().Width(st.Cells(15))
	tblCol2        = st.S().Width(st.Cells(20))
	tblHeaderBrd   = st.S().Border(st.SingleBorder().Top(false).Right(false).Left(false))
	tblFooterBrd   = st.S().Border(st.SingleBorder().Bottom(false).Right(false).Left(false))
)

var TableTab = kx.FC("TableTab", func(kx.NoProps) kx.Node {
	return term.Box(term.BoxProps{ID: "tab-panel-table", Style: demoutil.PanelStyle.Gap(1, 0)},
		term.Box.Style(demoutil.SectionTitleStyle, kx.Text("Well-formed Table")),
		term.Table(term.TableProps{Style: tblWellFormed},
			term.TR(term.TRProps{Style: tblRow},
				term.TD(term.TDProps{Style: tblNameCol}, kx.Text("Name")),
				term.TD(term.TDProps{Style: tblRoleCol}, kx.Text("Role")),
			),
			term.TR(term.TRProps{Style: tblRow},
				term.TD(term.TDProps{Style: tblDefaultCell}, kx.Text("Alice")),
				term.TD(term.TDProps{Style: tblDefaultCell}, kx.Text("Developer")),
			),
			term.TR(term.TRProps{Style: tblRow},
				term.TD(term.TDProps{Style: tblDefaultCell, ColSpan: 2}, kx.Text("Total Users: 1 (Spanning)")),
			),
		),
		term.Box.Style(demoutil.SectionTitleStyle, kx.Text("Malformed Table (Cells without Rows)")),
		term.Table(term.TableProps{Style: tblMalformed},
			term.TD(term.TDProps{Style: tblCol1}, kx.Text("Direct Cell 1")),
			term.TD(term.TDProps{Style: tblCol2}, kx.Text("Direct Cell 2")),
		),
		term.Box.Style(demoutil.SectionTitleStyle, kx.Text("Grouped Table (thead, tbody, tfoot)")),
		term.Table(term.TableProps{Style: tblGrid},
			term.THead(term.THeadProps{Style: tblHeaderBrd},
				term.TR(term.TRProps{},
					term.TD(term.TDProps{Style: tblCol1}, kx.Text("Header Col 1")),
					term.TD(term.TDProps{Style: tblCol2}, kx.Text("Header Col 2")),
				),
			),
			term.TBody(term.TBodyProps{},
				term.TR(term.TRProps{},
					term.TD(term.TDProps{}, kx.Text("Body Row 1, C1")),
					term.TD(term.TDProps{}, kx.Text("Body Row 1, C2")),
				),
				term.TR(term.TRProps{},
					term.TD(term.TDProps{}, kx.Text("Body Row 2, C1")),
					term.TD(term.TDProps{}, kx.Text("Body Row 2, C2")),
				),
			),
			term.TFoot(term.TFootProps{Style: tblFooterBrd},
				term.TR(term.TRProps{},
					term.TD(term.TDProps{}, kx.Text("Footer 1")),
					term.TD(term.TDProps{}, kx.Text("Footer 2")),
				),
			),
		),
	)
})

// --- 4. List Tab ---

var (
	listHeaderStyle = st.S().Margin(1, 0, 0, 0).Underline(true).Foreground(demoutil.Cyan)
	squareListStyle = st.S().ListStyleType(st.ListStyleSquare)
)

var ListTab = kx.FC("ListTab", func(kx.NoProps) kx.Node {
	return term.Box(term.BoxProps{ID: "tab-panel-list", Style: demoutil.PanelStyle},
		demoutil.SectionCard("layout-list-card", "Kite List Components Demonstration", "UL · OL · LI",
			term.Box.Style(listHeaderStyle.Margin(0, 0, 0, 0), kx.Text("Unordered List (Default: Disc)")),
			term.UL(term.ULProps{},
				term.LI(term.LIProps{}, kx.Text("First item")),
				term.LI(term.LIProps{}, kx.Text("Second item with long text that should wrap around the marker correctly if the container is narrow enough.")),
				term.LI(term.LIProps{}, kx.Text("Third item")),
			),
			term.Box.Style(listHeaderStyle, kx.Text("Ordered List (Default: Decimal)")),
			term.OL(term.OLProps{},
				term.LI(term.LIProps{}, kx.Text("Initialize engine")),
				term.LI(term.LIProps{}, kx.Text("Build DOM tree")),
				term.LI(term.LIProps{}, kx.Text("Run frame loop")),
			),
			term.Box.Style(listHeaderStyle, kx.Text("Custom Markers (Square)")),
			term.UL(term.ULProps{Style: squareListStyle},
				term.LI(term.LIProps{}, kx.Text("Customized UL")),
				term.LI(term.LIProps{}, kx.Text("Uses Square markers via inheritance")),
			),
			term.Box.Style(listHeaderStyle, kx.Text("Nested Lists")),
			term.UL(term.ULProps{},
				term.LI(term.LIProps{},
					kx.Text("Item with nested list:"),
					term.OL(term.OLProps{},
						term.LI(term.LIProps{}, kx.Text("Nested Step A")),
						term.LI(term.LIProps{}, kx.Text("Nested Step B")),
					),
				),
				term.LI(term.LIProps{}, kx.Text("Another parent item")),
			),
		),
	)
})

// --- 5. Responsive Tab ---

var (
	respContainerStyle = st.S().
				Display(st.DisplayFlex).
				FlexDirection(st.FlexColumn).
				JustifyContent(st.JustifyCenter).
				AlignItems(st.AlignCenter).
				Width(st.Percent(100)).
				Flex(1).
				Padding(1, 2).
				Background(st.RGB(24, 48, 128)).
				Media(
			st.Query().MinWidth(80),
			st.S().Background(st.RGB(20, 120, 68)),
		)

	respCardStyle = demoutil.CardStyle.
			Width(st.Auto).
			Border(st.RoundedBorder(), demoutil.White)
)

var ResponsiveTab = kx.FC("ResponsiveTab", func(kx.NoProps) kx.Node {
	viewport := term.UseViewportSize()
	_, setTitle := term.UseTitle("Kite Responsive Demo")
	windowFocused := term.UseWindowFocus()

	infoText := fmt.Sprintf("SMALL SCREEN DETECTED (%v cells wide) - Background is BLUE", viewport.Width)
	if viewport.Width >= 80 {
		infoText = fmt.Sprintf("WIDE SCREEN DETECTED (%v cells wide) - Background is GREEN", viewport.Width)
	}
	setTitle(fmt.Sprintf("Responsive: %v x %v", viewport.Width, viewport.Height))

	focusText := "Inactive (Blurred)"
	if windowFocused {
		focusText = "Active (Focused)"
	}

	return term.Box(term.BoxProps{ID: "tab-panel-responsive", Style: respContainerStyle},
		term.Box.Style(respCardStyle,
			term.Span.Style(demoutil.TitleStyle, kx.Text("Responsive Styling & Hook Demo")),
			kx.Text(infoText),
			kx.Textf("Current viewport dimensions: %v x %v", viewport.Width, viewport.Height),
			kx.Textf("Terminal window focus: %s", focusText),
			term.Span.Style(demoutil.HintStyle.Margin(0, 0, 0, 0),
				kx.Text("Resize your terminal to cross the 80-col @media MinWidth breakpoint.")),
		),
	)
})

// App is the portable Kitex root component for the unified layout showcase.
var App = kx.FC("LayoutShowcase", func(_ kx.NoProps) kx.Node {
	activeTab, setActiveTab := kx.UseState(0)
	demoutil.UseTabKeys(len(tabs), setActiveTab)

	var activeContent kx.Node
	switch activeTab() {
	case 0:
		activeContent = FlexTab()
	case 1:
		activeContent = GridTab()
	case 2:
		activeContent = TableTab()
	case 3:
		activeContent = ListTab()
	case 4:
		activeContent = ResponsiveTab()
	}

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix:  "layout",
		Title:     "Layout Algorithms & Responsive Showcase",
		Subtitle:  "Flex · Grid · Table · List · Responsive @media",
		Badge:     "KITE / LAYOUT",
		Tabs:      tabs,
		ActiveTab: activeTab(),
		OnTab:     setActiveTab,
	}, activeContent)
})

// AppWithBar wraps App with the shared DevTools and exit shortcut bar.
func AppWithBar() kx.Node {
	return demoutil.KitexWithExitBar(App(),
		demoutil.H("1–5", "switch tab"),
		demoutil.H("Tab", "focus"),
		demoutil.H("Ctrl+Shift+C", "pick"),
		demoutil.H("Ctrl+C", "quit"),
	)
}

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := term.New(b, term.WithMouseMode(term.MouseModeTrack))

	kx.EnableDevMode = true
	root := term.CreateRoot(eng)
	defer root.Unmount()
	root.Render(AppWithBar())

	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "ctrl+c")
	defer cancel()

	insp, err := devtools.Install(eng, devtools.Options{})
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}
	kitexdt.Register(insp)

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}
