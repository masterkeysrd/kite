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
	{ID: "scrollbars", Label: "5: Scrollbars"},
	{ID: "responsive", Label: "6: Responsive"},
}

var (
	tileTeal   = st.RGB(22, 86, 94)
	tileOcean  = st.RGB(28, 72, 114)
	tileAmber  = st.RGB(134, 86, 20)
	tileSlate  = st.RGB(48, 58, 82)
	tilePurple = st.RGB(72, 50, 112)
	tableHead  = st.RGB(34, 46, 68)
	tableAlt   = st.RGB(24, 30, 44)
	stageBoxStyle = st.S().
			Width(st.Percent(100)).
			Padding(0, 1).
			Background(demoutil.StageBg)
)

func chip(id, label string, active bool, onPress func()) kx.Node {
	s := demoutil.BtnStyle
	if active {
		s = demoutil.BtnActiveStyle
	}
	return term.Button(term.ButtonProps{
		Key:     id,
		ID:      id,
		Style:   s,
		OnPress: onPress,
	}, kx.Text(label))
}

func tile(label string, bg, fg color.Color, extra st.Style) kx.Node {
	base := st.S().
		Padding(0, 1).
		Background(bg).
		Foreground(fg).
		Bold(true)
	return term.Box.Style(base.Merge(extra), kx.Text(label))
}

// --- 1. Flex Tab ---

var FlexTab = kx.FC("FlexTab", func(kx.NoProps) kx.Node {
	justify, setJustify := kx.UseState(st.JustifyBetween)
	dir, setDir := kx.UseState(st.FlexRow)
	wrapOn, setWrapOn := kx.UseState(true)
	flipOrder, setFlipOrder := kx.UseState(false)

	distStyle := stageBoxStyle.
		Display(st.DisplayFlex).
		FlexDirection(dir()).
		JustifyContent(justify()).
		Gap(0, 1)
	if dir() == st.FlexColumn {
		distStyle = distStyle.Height(st.Cells(5)).AlignItems(st.AlignStart)
	} else {
		distStyle = distStyle.Height(st.Cells(1)).AlignItems(st.AlignCenter)
	}

	wrapMode := st.FlexNoWrap
	if wrapOn() {
		wrapMode = st.FlexWrapOn
	}
	wrapStageStyle := stageBoxStyle.
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		FlexWrap(wrapMode).
		Gap(0, 1)
	if !wrapOn() {
		wrapStageStyle = wrapStageStyle.OverflowX(st.OverflowAuto).ScrollbarX(true)
	}

	wrapItems := make([]kx.Node, 8)
	for i := range wrapItems {
		wrapItems[i] = term.Box(term.BoxProps{
			Key: fmt.Sprintf("wrap-item-%d", i),
			Style: st.S().
				Width(st.Cells(13)).
				Padding(0, 1).
				Border(st.RoundedBorder(), demoutil.Line).
				Background(demoutil.CardBg),
		}, kx.Textf("Item %d", i+1))
	}

	o1, o2, o3 := 3, 1, 2
	if flipOrder() {
		o1, o2, o3 = 1, 3, 2
	}

	return term.Box(term.BoxProps{ID: "tab-panel-flex", Style: demoutil.PanelStyle.Gap(1, 0)},
		demoutil.SectionCard("flex-card-dist", "Distribution, Direction & Grow", "FLEXBOX",
			term.Box.Style(demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
				term.Span.Style(demoutil.LabelStyle, kx.Text("Justify:")),
				chip("flex-justify-start", "Start", justify() == st.JustifyStart, func() { setJustify(st.JustifyStart) }),
				chip("flex-justify-center", "Center", justify() == st.JustifyCenter, func() { setJustify(st.JustifyCenter) }),
				chip("flex-justify-between", "Between", justify() == st.JustifyBetween, func() { setJustify(st.JustifyBetween) }),
				chip("flex-justify-evenly", "Evenly", justify() == st.JustifyEvenly, func() { setJustify(st.JustifyEvenly) }),
				term.Span.Style(demoutil.LabelStyle, kx.Text("Dir:")),
				chip("flex-dir-row", "Row", dir() == st.FlexRow, func() { setDir(st.FlexRow) }),
				chip("flex-dir-col", "Col", dir() == st.FlexColumn, func() { setDir(st.FlexColumn) }),
				chip("flex-dir-rev", "RowRev", dir() == st.FlexRowReverse, func() { setDir(st.FlexRowReverse) }),
			),
			term.Box(term.BoxProps{ID: "flex-dist-stage", Style: distStyle},
				tile("Alpha", tileTeal, demoutil.White, st.S()),
				tile("Beta", tileOcean, demoutil.White, st.S()),
				tile("Gamma", tileAmber, demoutil.White, st.S()),
			),
			term.Box(term.BoxProps{
				ID:    "flex-grow-stage",
				Style: stageBoxStyle.Display(st.DisplayFlex).FlexDirection(st.FlexRow).Gap(0, 1),
			},
				tile("grow 1", tileTeal, demoutil.White, st.S().Flex(1, 1, st.Cells(0))),
				tile("grow 2", tileOcean, demoutil.White, st.S().Flex(2, 1, st.Cells(0))),
				tile("grow 1", tileAmber, demoutil.White, st.S().Flex(1, 1, st.Cells(0))),
			),
		),
		demoutil.SectionCard("flex-card-wrap", "Wrapping & Explicit Order", "WRAP · ORDER",
			term.Box.Style(demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
				chip("flex-wrap-on", "Wrap", wrapOn(), func() { setWrapOn(true) }),
				chip("flex-wrap-off", "No wrap", !wrapOn(), func() { setWrapOn(false) }),
				chip("flex-order-flip", "Flip Order", flipOrder(), func() { setFlipOrder(!flipOrder()) }),
			),
			term.Box(term.BoxProps{ID: "flex-wrap-stage", Style: wrapStageStyle}, wrapItems...),
			term.Box(term.BoxProps{
				ID:    "flex-order-stage",
				Style: stageBoxStyle.Display(st.DisplayFlex).FlexDirection(st.FlexRow).Gap(0, 1),
			},
				tile(fmt.Sprintf("DOM #1 (order %d)", o1), tileSlate, demoutil.White, st.S().Flex(1).Order(o1)),
				tile(fmt.Sprintf("DOM #2 (order %d)", o2), tileTeal, demoutil.White, st.S().Flex(1).Order(o2)),
				tile(fmt.Sprintf("DOM #3 (order %d)", o3), tileOcean, demoutil.White, st.S().Flex(1).Order(o3)),
			),
		),
	)
})

// --- 2. Grid Tab ---

func gridCard(id, title, body string, bg color.Color, extra st.Style) kx.Node {
	s := st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(0, 1).
		Border(st.RoundedBorder(), demoutil.Line).
		Background(bg).
		Foreground(demoutil.White).
		Merge(extra)
	return term.Box(term.BoxProps{ID: id, Style: s},
		term.Span.Style(st.S().Bold(true), kx.Text(title)),
		term.Span.Style(st.S().Foreground(demoutil.Muted), kx.Text(body)),
	)
}

var GridTab = kx.FC("GridTab", func(kx.NoProps) kx.Node {
	preset, setPreset := kx.UseState(0)
	cols, setCols := kx.UseState(3)
	gap, setGap := kx.UseState(1)

	cyclePreset := func(delta int) {
		const count = 3
		setPreset(((preset()+delta)%count + count) % count)
	}

	term.UseKeyboard(func(e event.KeyEvent) {
		if e.DefaultPrevented() {
			return
		}
		switch {
		case e.MatchString("n"):
			cyclePreset(1)
		case e.MatchString("p"):
			cyclePreset(-1)
		}
	}, preset())

	var toolbarItems []kx.Node
	toolbarItems = append(toolbarItems,
		term.Span.Style(demoutil.LabelStyle, kx.Text("Preset:")),
		chip("grid-preset-0", "Spanning", preset() == 0, func() { setPreset(0) }),
		chip("grid-preset-1", "Coords", preset() == 1, func() { setPreset(1) }),
		chip("grid-preset-2", "Grail", preset() == 2, func() { setPreset(2) }),
	)
	if preset() == 0 {
		toolbarItems = append(toolbarItems,
			term.Span.Style(demoutil.LabelStyle, kx.Text("Cols:")),
			chip("grid-cols-2", "2", cols() == 2, func() { setCols(2) }),
			chip("grid-cols-3", "3", cols() == 3, func() { setCols(3) }),
			term.Span.Style(demoutil.LabelStyle, kx.Text("Gap:")),
			chip("grid-gap-0", "0", gap() == 0, func() { setGap(0) }),
			chip("grid-gap-1", "1", gap() == 1, func() { setGap(1) }),
			chip("grid-gap-2", "2", gap() == 2, func() { setGap(2) }),
		)
	}

	var stageNode kx.Node
	switch preset() {
	case 1:
		stageNode = term.Box(term.BoxProps{
			ID: "grid-stage",
			Style: demoutil.StageStyle.
				Display(st.DisplayGrid).
				GridTemplateColumns(st.Repeat(3, st.Fr(1))...).
				GridTemplateRows(st.Repeat(3, st.Cells(4))...).
				GridColumnGap(1).
				GridRowGap(1),
		},
			gridCard("grid-c11", "(1,1)", "GridColumn(1) · Row(1)", tileTeal, st.S().GridColumn(st.GridLine(1)).GridRow(st.GridLine(1))),
			gridCard("grid-c22", "(2,2)", "GridColumn(2) · Row(2)", tileOcean, st.S().GridColumn(st.GridLine(2)).GridRow(st.GridLine(2))),
			gridCard("grid-c33", "(3,3)", "GridColumn(3) · Row(3)", tileAmber, st.S().GridColumn(st.GridLine(3)).GridRow(st.GridLine(3))),
		)
	case 2:
		stageNode = term.Box(term.BoxProps{
			ID: "grid-stage",
			Style: demoutil.StageStyle.
				Display(st.DisplayGrid).
				GridTemplateColumns(st.Cells(14), st.Fr(1), st.Cells(12)).
				GridTemplateRows(st.Cells(4), st.Cells(7), st.Cells(4)).
				GridColumnGap(1).
				GridRowGap(1),
		},
			gridCard("grid-grail-head", "HEADER", "GridColumn(Span(3))", tileSlate, st.S().GridColumn(st.Span(3))),
			gridCard("grid-grail-nav", "NAV", "14 cols", tileTeal, st.S()),
			gridCard("grid-grail-main", "CONTENT", "1fr flexible track", tileOcean, st.S()),
			gridCard("grid-grail-aside", "ASIDE", "12 cols", tilePurple, st.S()),
			gridCard("grid-grail-foot", "FOOTER", "GridColumn(Span(3))", tileSlate, st.S().GridColumn(st.Span(3))),
		)
	default:
		heroSpan := min(2, cols())
		stageNode = term.Box(term.BoxProps{
			ID: "grid-stage",
			Style: demoutil.StageStyle.
				Display(st.DisplayGrid).
				GridTemplateColumns(st.Repeat(cols(), st.Fr(1))...).
				GridColumnGap(gap()).
				GridRowGap(gap()),
		},
			gridCard("grid-hero", fmt.Sprintf("Hero (col span %d)", heroSpan), "Fractional tracks + spans", tileTeal, st.S().GridColumn(st.Span(heroSpan))),
			gridCard("grid-tall", "Sidebar (row span 2)", "Occupies 2 rows", tilePurple, st.S().GridRow(st.Span(2))),
			gridCard("grid-m1", "Metric A", "1fr cell", tileOcean, st.S()),
			gridCard("grid-m2", "Metric B", "1fr cell", tileAmber, st.S()),
			gridCard("grid-foot", fmt.Sprintf("Footer (span %d)", cols()), "Full-width summary track", tileSlate, st.S().GridColumn(st.Span(cols()))),
		)
	}

	return term.Box(term.BoxProps{ID: "tab-panel-grid", Style: demoutil.PanelStyle},
		demoutil.SectionCard("grid-card", "2D Tracks, Spans & Explicit Coordinates", fmt.Sprintf("PRESET %d/3", preset()+1),
			term.Box.Style(demoutil.HintStyle.Margin(0, 0, 0, 0),
				kx.Text("Click chips or press [n] next / [p] prev preset.")),
			term.Box.Style(demoutil.ToolbarStyle.Margin(0, 0, 0, 0), toolbarItems...),
			stageNode,
		),
	)
})

// --- 3. Table Tab ---

var TableTab = kx.FC("TableTab", func(kx.NoProps) kx.Node {
	collapse, setCollapse := kx.UseState(st.BorderCollapse)
	borderKind, setBorderKind := kx.UseState("single")

	var brd st.Border
	switch borderKind() {
	case "rounded":
		brd = st.RoundedBorder()
	case "double":
		brd = st.DoubleBorder()
	default:
		brd = st.SingleBorder()
	}

	tblStyle := st.S().
		Width(st.Percent(100)).
		BorderCollapse(collapse()).
		Border(brd.Color(demoutil.Accent))
	thStyle := st.S().
		Padding(0, 1).
		Background(tableHead).
		Foreground(demoutil.Cyan).
		Bold(true).
		Border(brd.Color(demoutil.Line))
	tdStyle := st.S().
		Padding(0, 1).
		Background(demoutil.CardBg).
		Border(brd.Color(demoutil.Line))
	spanStyle := tdStyle.
		Background(tableAlt).
		Foreground(demoutil.Mint).
		Bold(true)
	footStyle := st.S().
		Padding(0, 1).
		Background(tableAlt).
		Foreground(demoutil.Muted).
		Border(brd.Color(demoutil.Line))

	th := func(label string) kx.Node {
		return term.TH(term.THProps{Style: thStyle}, kx.Text(label))
	}
	td := func(id, label string) kx.Node {
		return term.TD(term.TDProps{ID: id, Style: tdStyle}, kx.Text(label))
	}

	return term.Box(term.BoxProps{ID: "tab-panel-table", Style: demoutil.PanelStyle},
		demoutil.SectionCard("table-card", "Table Border Collapse & Cell Spanning", "THEAD · TBODY · TFOOT",
			term.Box.Style(demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
				term.Span.Style(demoutil.LabelStyle, kx.Text("Mode:")),
				chip("table-collapse", "Collapse", collapse() == st.BorderCollapse, func() { setCollapse(st.BorderCollapse) }),
				chip("table-separate", "Separate", collapse() == st.BorderSeparate, func() { setCollapse(st.BorderSeparate) }),
				term.Span.Style(demoutil.LabelStyle, kx.Text("Border:")),
				chip("table-border-single", "Single", borderKind() == "single", func() { setBorderKind("single") }),
				chip("table-border-rounded", "Rounded", borderKind() == "rounded", func() { setBorderKind("rounded") }),
				chip("table-border-double", "Double", borderKind() == "double", func() { setBorderKind("double") }),
			),
			term.Box.Style(demoutil.HintStyle.Margin(0, 0, 0, 0),
				kx.Text("BorderCollapse merges touching row and cell borders into shared Unicode junctions.")),
			term.Box.Style(demoutil.StageStyle,
				term.Table(term.TableProps{ID: "layout-table", Style: tblStyle},
					term.THead(term.THeadProps{},
						term.TR(term.TRProps{}, th("Group"), th("Port"), th("Pipeline"), th("Status")),
					),
					term.TBody(term.TBodyProps{},
						term.TR(term.TRProps{},
							term.TD(term.TDProps{ID: "cell-release", RowSpan: 2, Style: spanStyle}, kx.Text("Release")),
							td("cell-gfx", "gfx"),
							td("cell-gpu", "Metal / Vulkan / D3D11 / WebGL2"),
							td("cell-st1", "Active"),
						),
						term.TR(term.TRProps{},
							td("cell-term", "term"),
							td("cell-tty", "UV / WASM cell grid"),
							td("cell-st2", "Active"),
						),
						term.TR(term.TRProps{},
							term.TD(term.TDProps{Style: spanStyle}, kx.Text("Core")),
							td("cell-layout", "internal/layout"),
							td("cell-ng", "Flex + Grid + Table + Inline"),
							td("cell-st3", "Port-neutral"),
						),
					),
					term.TFoot(term.TFootProps{},
						term.TR(term.TRProps{},
							term.TD(term.TDProps{ColSpan: 4, Style: footStyle},
								kx.Text("Grouped table with RowSpan=2 and ColSpan=4 footer.")),
						),
					),
				),
			),
		),
	)
})

// --- 4. List Tab ---

var listEntries = []string{
	"Initialize layout context and metrics",
	"Resolve inherited markers across list items (with wrapping support across narrow terminals)",
	"Synthesize virtual marker fragments without phantom DOM nodes",
	"Run line breaking and fragment placement",
	"Paint borders and scrollbars",
	"Present final cell grid",
}

var ListTab = kx.FC("ListTab", func(kx.NoProps) kx.Node {
	marker, setMarker := kx.UseState(st.ListStyleDisc)
	count, setCount := kx.UseState(3)

	items := make([]kx.Node, count())
	for i := range count() {
		items[i] = term.LI(term.LIProps{Key: fmt.Sprintf("li-%d", i)}, kx.Text(listEntries[i]))
	}

	return term.Box(term.BoxProps{ID: "tab-panel-list", Style: demoutil.PanelStyle},
		demoutil.SectionCard("layout-list-card", "Virtual List Markers & Nested Lists", "UL · OL · LI",
			term.Box.Style(demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
				term.Span.Style(demoutil.LabelStyle, kx.Text("Marker:")),
				chip("list-disc", "Disc •", marker() == st.ListStyleDisc, func() { setMarker(st.ListStyleDisc) }),
				chip("list-circle", "Circle ◦", marker() == st.ListStyleCircle, func() { setMarker(st.ListStyleCircle) }),
				chip("list-square", "Square ▪", marker() == st.ListStyleSquare, func() { setMarker(st.ListStyleSquare) }),
				chip("list-decimal", "Decimal 1.", marker() == st.ListStyleDecimal, func() { setMarker(st.ListStyleDecimal) }),
				chip("list-none", "None", marker() == st.ListStyleNone, func() { setMarker(st.ListStyleNone) }),
				term.Span.Style(demoutil.LabelStyle, kx.Text("Items:")),
				chip("list-add", "+ Add", false, func() {
					if count() < len(listEntries) {
						setCount(count() + 1)
					}
				}),
				chip("list-remove", "- Remove", false, func() {
					if count() > 1 {
						setCount(count() - 1)
					}
				}),
			),
			term.Box(term.BoxProps{ID: "list-stage", Style: demoutil.StageStyle},
				term.Span.Style(st.S().Foreground(demoutil.Cyan).Bold(true),
					kx.Textf("Dynamic List (%d items)", count())),
				term.UL(term.ULProps{ID: "list-primary", Style: st.S().ListStyleType(marker())}, items...),
				term.Span.Style(st.S().Foreground(demoutil.Cyan).Bold(true).Margin(1, 0, 0, 0),
					kx.Text("Nested Lists (OL inside UL)")),
				term.UL(term.ULProps{},
					term.LI(term.LIProps{},
						kx.Text("Parent item with nested ordered steps:"),
						term.OL(term.OLProps{},
							term.LI(term.LIProps{}, kx.Text("Nested Step A")),
							term.LI(term.LIProps{}, kx.Text("Nested Step B")),
						),
					),
					term.LI(term.LIProps{}, kx.Text("Trailing sibling item")),
				),
			),
		),
	)
})

// --- 5. Scrollbars Tab ---

var ScrollbarsTab = kx.FC("ScrollbarsTab", func(kx.NoProps) kx.Node {
	sbTheme, setSbTheme := kx.UseState("default")

	baseSb := st.S().
		Padding(0, 1).
		Background(demoutil.StageBg).
		Border(st.RoundedBorder(), demoutil.Line)

	switch sbTheme() {
	case "amber":
		baseSb = baseSb.
			ScrollbarColor(demoutil.Amber, st.RGB(58, 44, 24)).
			ScrollbarThumbHover(st.RGB(255, 215, 130)).
			ScrollbarThumbActive(demoutil.White)
	case "mint":
		baseSb = baseSb.
			ScrollbarColor(demoutil.Mint, st.RGB(24, 52, 46)).
			ScrollbarThumbHover(demoutil.Cyan).
			ScrollbarThumbActive(demoutil.White)
	default:
		baseSb = baseSb.
			ScrollbarColor(demoutil.Accent, st.RGB(36, 44, 62)).
			ScrollbarThumbHover(demoutil.Cyan).
			ScrollbarThumbActive(demoutil.Amber)
	}

	vertStyle := baseSb.
		Width(st.Percent(100)).
		Height(st.Cells(9)).
		OverflowY(st.OverflowAuto).
		OverflowX(st.OverflowHidden).
		ScrollbarY(true)

	bothStyle := baseSb.
		Width(st.Percent(100)).
		Height(st.Cells(8)).
		OverflowX(st.OverflowScroll).
		OverflowY(st.OverflowScroll).
		ScrollbarX(true).
		ScrollbarY(true)

	scrollRows := make([]kx.Node, 16)
	for i := range scrollRows {
		scrollRows[i] = term.Box(term.BoxProps{
			Key: fmt.Sprintf("sb-row-%d", i),
			Style: st.S().
				Display(st.DisplayFlex).
				FlexDirection(st.FlexRow).
				JustifyContent(st.JustifyBetween).
				Width(st.Percent(100)).
				Padding(0, 1).
				Background(demoutil.CardBg),
		},
			kx.Textf("Scrollable entry #%02d", i+1),
			term.Span.Style(st.S().Foreground(demoutil.Muted), kx.Text("drag thumb or click track")),
		)
	}

	wideCanvasRows := make([]kx.Node, 14)
	for i := range wideCanvasRows {
		wideCanvasRows[i] = term.Box(term.BoxProps{
			Key: fmt.Sprintf("wide-row-%d", i),
			Style: st.S().
				Width(st.Cells(130)).
				Padding(0, 1).
				Background(demoutil.CardBg),
		}, kx.Textf("Wide canvas line %02d — drag the horizontal or vertical scrollbar thumb, or click any track to page across this 130-column surface.", i+1))
	}

	return term.Box(term.BoxProps{ID: "tab-panel-scrollbars", Style: demoutil.PanelStyle.Gap(1, 0)},
		demoutil.SectionCard("scroll-card", "Overflow & Interactive Scrollbars", "OVERFLOWAUTO",
			term.Box.Style(demoutil.ToolbarStyle.Margin(0, 0, 0, 0),
				term.Span.Style(demoutil.LabelStyle, kx.Text("Palette:")),
				chip("sb-default", "Accent", sbTheme() == "default", func() { setSbTheme("default") }),
				chip("sb-amber", "Amber", sbTheme() == "amber", func() { setSbTheme("amber") }),
				chip("sb-mint", "Mint", sbTheme() == "mint", func() { setSbTheme("mint") }),
			),
			term.Box.Style(demoutil.HintStyle.Margin(0, 0, 0, 0),
				kx.Text("Scrollbars reserve a 1-cell gutter flush inside the border-box and support thumb drag + track paging.")),
			term.Box(term.BoxProps{ID: "scroll-box", Style: vertStyle}, scrollRows...),
		),
		demoutil.SectionCard("scroll-both-card", "Two-Axis Scrolling with Corner Clearance", "X + Y SCROLLBARS",
			term.Box(term.BoxProps{ID: "scroll-both", Style: bothStyle}, wideCanvasRows...),
		),
	)
})

// --- 6. Responsive Tab ---

var (
	respMediaStyle = demoutil.StageStyle.
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Gap(1, 1).
		Border(st.RoundedBorder(), demoutil.Accent).
		Media(
			st.Query().MinWidth(80),
			st.S().FlexDirection(st.FlexRow).Border(st.RoundedBorder(), demoutil.Mint),
		)
)

var ResponsiveTab = kx.FC("ResponsiveTab", func(kx.NoProps) kx.Node {
	viewport := term.UseViewportSize()
	_, setTitle := term.UseTitle("Kite Layout Showcase")
	windowFocused := term.UseWindowFocus()

	kx.UseEffect(func() {
		setTitle(fmt.Sprintf("Kite Layout: %dx%d", int(viewport.Width), int(viewport.Height)))
	}, viewport.Width, viewport.Height)

	modeLabel := "COMPACT (< 80 cols) · FlexColumn"
	modeColor := demoutil.Accent
	if viewport.Width >= 80 {
		modeLabel = "WIDE (>= 80 cols) · FlexRow"
		modeColor = demoutil.Mint
	}

	focusText := "Blurred"
	if windowFocused {
		focusText = "Focused"
	}

	return term.Box(term.BoxProps{ID: "tab-panel-responsive", Style: demoutil.PanelStyle},
		demoutil.SectionCard("resp-card", "Responsive @media Breakpoints & Viewport Hooks", "@MEDIA >= 80",
			term.Box.Style(demoutil.HintStyle.Margin(0, 0, 0, 0),
				kx.Text("Resize the terminal across 80 columns to switch layout direction and border accent.")),
			term.Box(term.BoxProps{ID: "resp-media-stage", Style: respMediaStyle},
				tile(fmt.Sprintf("Breakpoint: %s", modeLabel), tileSlate, modeColor, st.S().Flex(1)),
				tile(fmt.Sprintf("Viewport: %dx%d", int(viewport.Width), int(viewport.Height)), tileOcean, demoutil.White, st.S().Flex(1)),
				tile(fmt.Sprintf("Window: %s", focusText), tileTeal, demoutil.White, st.S().Flex(1)),
			),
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
		activeContent = ScrollbarsTab()
	case 5:
		activeContent = ResponsiveTab()
	}

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix:  "layout",
		Title:     "Layout Algorithms & Responsive Showcase",
		Subtitle:  "Flex · Grid · Table · List · Scrollbars · @media",
		Badge:     "KITE / LAYOUT",
		Tabs:      tabs,
		ActiveTab: activeTab(),
		OnTab:     setActiveTab,
	}, activeContent)
})

// AppWithBar wraps App with the shared DevTools and exit shortcut bar.
func AppWithBar() kx.Node {
	return demoutil.KitexWithExitBar(App(),
		demoutil.H("1–6", "switch tab"),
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
