package main

import (
	"fmt"

	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

var (
	white  = style.Hex("#ffffff")
	ink    = style.Hex("#11262d")
	muted  = style.Hex("#486670")
	teal   = style.Hex("#116f73")
	ocean  = style.Hex("#1f6f8b")
	amber  = style.Hex("#d97706")
	slate  = style.Hex("#334155")
	line   = style.Hex("#c9d9df")
	paper  = style.Hex("#f6fafb")
	bgPage = style.Hex("#edf3f5")

	ring   = style.S().Outline(style.Outline{Width: 2, Offset: 1, Color: style.Hex("#f1ae58")})
	navHv  = style.S().Background(style.Hex("#1b3f49"))
	chipHv = style.S().Background(style.Hex("#dce9ee"))
	priHv  = style.S().Background(style.Hex("#0a5559"))
)

var (
	page = style.S().
		Display(style.DisplayFlex).
		Width(style.Pct(100)).
		Height(style.Pct(100)).
		Background(bgPage).
		Color(ink)

	sidebar = style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Width(style.Px(200)).
		Height(style.Pct(100)).
		Padding(18, 16).
		Background(style.Hex("#0f2a31")).
		Color(style.Hex("#b9d0d6"))

	eyebrow = style.S().FontSize(11).FontWeight(style.FontWeightBold).Color(style.Hex("#f1ae58"))
	brand   = style.S().FontSize(22).FontWeight(style.FontWeightBold).Color(white).MarginTop(2)
	navList = style.S().
		MarginTop(20).
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(4)
	navBtn = style.S().
		Display(style.DisplayBlock).
		Width(style.Pct(100)).
		TextAlign(style.TextAlignLeft).
		Padding(9, 12).
		Border(style.BorderRounded(0, style.Transparent, 8)).
		FocusVisible(&ring).
		Hover(&navHv)
	navActive = navBtn.Background(style.Hex("#1f4955")).Color(white)
	sideHint  = style.S().FontSize(12).Color(style.Hex("#8eb0b8")).MarginTop(20)

	mainPane = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Flex(1, 1, style.Px(0)).
			MinWidth(style.Px(0)).
			Height(style.Pct(100))

	topBar = style.S().
		Display(style.DisplayFlex).
		JustifyContent(style.JustifyBetween).
		AlignItems(style.AlignCenter).
		Padding(20, 24, 14, 24)
	heading  = style.S().FontSize(24).FontWeight(style.FontWeightBold)
	subhead  = style.S().FontSize(13).Color(muted).MarginTop(2)
	bodyArea = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(16).
			Flex(1, 1, style.Px(0)).
			Width(style.Pct(100)).
			MinWidth(style.Px(0)).
			Padding(0, 24, 20, 24).
			OverflowY(style.OverflowAuto).
			OverflowX(style.OverflowHidden)

	card = style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Width(style.Pct(100)).
		MinWidth(style.Px(0)).
		RowGap(10).
		Padding(16).
		Background(white).
		Border(style.BorderRounded(1, line, 12)).
		BoxShadow(style.BoxShadow{OffsetY: 2, Blur: 8, Color: style.RGBA(17, 38, 45, 22)})
	cardHeader = style.S().
			Display(style.DisplayFlex).
			JustifyContent(style.JustifyBetween).
			AlignItems(style.AlignCenter)
	cardTitle = style.S().FontSize(16).FontWeight(style.FontWeightBold)
	cardNote  = style.S().FontSize(12).Color(muted)
	stage     = style.S().
			Padding(12).
			Background(paper).
			Border(style.BorderRounded(1, line, 8))

	controls = style.S().
			Display(style.DisplayFlex).
			FlexWrap(style.FlexWrapOn).
			AlignItems(style.AlignCenter).
			Gap(8)
	pill = style.S().
		Padding(6, 12).
		FontSize(12).
		FontWeight(style.FontWeightMedium).
		Background(style.Hex("#e7f0f3")).
		Color(ink).
		Border(style.BorderRounded(1, line, 6)).
		FocusVisible(&ring).
		Hover(&chipHv)
	pillOn = pill.
		Background(teal).
		Color(white).
		Border(style.BorderRounded(1, teal, 6)).
		Hover(&priHv)
	pillLabel = style.S().FontSize(12).FontWeight(style.FontWeightBold).Color(muted)
)

type section struct {
	id      string
	label   string
	title   string
	summary string
}

var sections = []section{
	{"flex", "Flexbox", "Flexbox layout", "Main-axis distribution, flex-grow ratios, order, and line wrapping."},
	{"grid", "CSS Grid", "CSS Grid layout", "Fractional tracks, column/row spans, and configurable track gaps."},
	{"table", "Tables", "Table border collapse", "Toggle BorderSeparate vs BorderCollapse with spanning cells and mixed borders."},
	{"list", "Lists", "List layout & markers", "Virtual markers (disc, circle, square, decimal, none), hanging wraps, and nesting."},
	{"scroll", "Scrollbars", "Overflow & scrollbars", "Toggle Classic vs Overlay mode, custom palettes, drag-to-scroll, and paging."},
	{"responsive", "Responsive", "Responsive @media & viewport", "Declarative style.Media(...) breakpoints, color-scheme adaptation, and live gfx.UseViewport() readout."},
}

func chip(id, label string, active bool, onPress func()) kitex.Node {
	s := pill
	if active {
		s = pillOn
	}
	return gfx.Button(gfx.ButtonProps{ID: id, Style: s, OnPress: onPress}, kitex.Text(label))
}

func tile(text string, bg style.Color, extra style.Style) kitex.Node {
	base := style.S().
		Padding(10, 14).
		Background(bg).
		Color(white).
		FontWeight(style.FontWeightBold).
		FontSize(13).
		Border(style.BorderRounded(0, style.Transparent, 8))
	return gfx.View(gfx.ViewProps{Style: base.Merge(extra)}, kitex.Text(text))
}

// --- 1. Flexbox Tab ---

var FlexTab = kitex.FC("FlexTab", func(kitex.NoProps) kitex.Node {
	justify, setJustify := kitex.UseState(style.JustifyBetween)
	wrapOn, setWrapOn := kitex.UseState(true)

	wrapMode := style.FlexNoWrap
	if wrapOn() {
		wrapMode = style.FlexWrapOn
	}

	tags := make([]kitex.Node, 8)
	for i := range tags {
		tags[i] = gfx.View(gfx.ViewProps{
			Key: fmt.Sprintf("tag-%d", i),
			Style: style.S().
				Width(style.Px(110)).
				Padding(8, 10).
				Background(white).
				Border(style.BorderRounded(1, line, 6)).
				FontSize(12),
		}, kitex.Textf("Flex item %d", i+1))
	}

	return gfx.View(gfx.ViewProps{ID: "panel-flex", Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).RowGap(16)},
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Distribution & grow ratios")),
				gfx.View(gfx.ViewProps{Style: controls},
					gfx.View(gfx.ViewProps{Style: pillLabel}, kitex.Text("Justify:")),
					chip("flex-justify-start", "Start", justify() == style.JustifyStart, func() { setJustify(style.JustifyStart) }),
					chip("flex-justify-center", "Center", justify() == style.JustifyCenter, func() { setJustify(style.JustifyCenter) }),
					chip("flex-justify-between", "Between", justify() == style.JustifyBetween, func() { setJustify(style.JustifyBetween) }),
					chip("flex-justify-evenly", "Evenly", justify() == style.JustifyEvenly, func() { setJustify(style.JustifyEvenly) }),
				),
			),
			gfx.View(gfx.ViewProps{
				ID: "flex-justify-stage",
				Style: stage.
					Display(style.DisplayFlex).
					JustifyContent(justify()).
					AlignItems(style.AlignCenter).
					ColumnGap(8),
			},
				tile("Alpha", teal, style.S().Width(style.Px(90))),
				tile("Beta", ocean, style.S().Width(style.Px(90))),
				tile("Gamma", amber, style.S().Width(style.Px(90))),
			),
			gfx.View(gfx.ViewProps{
				ID: "flex-grow-stage",
				Style: stage.
					Display(style.DisplayFlex).
					ColumnGap(10),
			},
				tile("grow 1", teal, style.S().Flex(1, 1, style.Px(0))),
				tile("grow 2", ocean, style.S().Flex(2, 1, style.Px(0))),
				tile("grow 1", amber, style.S().Flex(1, 1, style.Px(0))),
			),
		),
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Wrapping & explicit order")),
				gfx.View(gfx.ViewProps{Style: controls},
					chip("flex-wrap-on", "Wrap", wrapOn(), func() { setWrapOn(true) }),
					chip("flex-wrap-off", "No wrap", !wrapOn(), func() { setWrapOn(false) }),
				),
			),
			gfx.View(gfx.ViewProps{
				ID: "flex-wrap-stage",
				Style: stage.
					Display(style.DisplayFlex).
					FlexWrap(wrapMode).
					Gap(8).
					OverflowX(style.OverflowAuto),
			}, tags...),
			gfx.View(gfx.ViewProps{
				Style: stage.
					Display(style.DisplayFlex).
					ColumnGap(10),
			},
				tile("DOM #1 (order 3)", slate, style.S().Order(3)),
				tile("DOM #2 (order 1)", teal, style.S().Order(1)),
				tile("DOM #3 (order 2)", ocean, style.S().Order(2)),
			),
		),
	)
})

// --- 2. CSS Grid Tab ---

var GridTab = kitex.FC("GridTab", func(kitex.NoProps) kitex.Node {
	cols, setCols := kitex.UseState(3)
	gapPx, setGapPx := kitex.UseState(float32(12))

	tracks := style.Repeat(cols(), style.Fr(1))

	gridCard := func(id, title, body string, bg style.Color, extra style.Style) kitex.Node {
		s := style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(4).
			Padding(12).
			Background(bg).
			Color(white).
			Border(style.BorderRounded(0, style.Transparent, 8)).
			Merge(extra)
		return gfx.View(gfx.ViewProps{ID: id, Style: s},
			gfx.View(gfx.ViewProps{Style: style.S().FontSize(14).FontWeight(style.FontWeightBold)}, kitex.Text(title)),
			gfx.View(gfx.ViewProps{Style: style.S().FontSize(12).Opacity(0.9)}, kitex.Text(body)),
		)
	}

	return gfx.View(gfx.ViewProps{ID: "panel-grid", Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).RowGap(16)},
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("2D tracks & spanning cells")),
				gfx.View(gfx.ViewProps{Style: controls},
					gfx.View(gfx.ViewProps{Style: pillLabel}, kitex.Text("Tracks:")),
					chip("grid-cols-3", "3 cols", cols() == 3, func() { setCols(3) }),
					chip("grid-cols-4", "4 cols", cols() == 4, func() { setCols(4) }),
					gfx.View(gfx.ViewProps{Style: pillLabel}, kitex.Text("Gap:")),
					chip("grid-gap-8", "8 px", gapPx() == 8, func() { setGapPx(8) }),
					chip("grid-gap-16", "16 px", gapPx() == 16, func() { setGapPx(16) }),
				),
			),
			gfx.View(gfx.ViewProps{
				ID: "grid-stage",
				Style: stage.
					Display(style.DisplayGrid).
					GridTemplateColumns(tracks...).
					GridGap(gapPx()),
			},
				gridCard("grid-hero", "Hero (col span 2)", "Spans two fractional tracks.", teal, style.S().GridColumn(style.Span(2))),
				gridCard("grid-tall", "Sidebar (row span 2)", "Occupies two grid rows.", slate, style.S().GridRow(style.Span(2))),
				gridCard("grid-c1", "Metric A", "1fr cell", ocean, style.S()),
				gridCard("grid-c2", "Metric B", "1fr cell", amber, style.S()),
				gridCard("grid-c3", "Footer (span 3)", "Full-width summary track.", style.Hex("#2b5b6c"), style.S().GridColumn(style.Span(3))),
			),
		),
	)
})

// --- 3. Tables Tab ---

var TableTab = kitex.FC("TableTab", func(kitex.NoProps) kitex.Node {
	mode, setMode := kitex.UseState(style.BorderCollapse)
	theme, setTheme := kitex.UseState("solid")

	var outerBorder, headBorder, cellBorder style.Border
	switch theme() {
	case "translucent":
		c := style.RGBA(17, 38, 45, 70)
		outerBorder = style.BorderAll(1, c)
		headBorder = style.BorderAll(1, c)
		cellBorder = style.BorderAll(1, c)
	case "mixed":
		outerBorder = style.BorderAll(2, teal)
		headBorder = style.BorderAll(2, teal)
		cellBorder = style.BorderAll(1, line)
	default:
		outerBorder = style.BorderAll(1, line)
		headBorder = style.BorderAll(1, line)
		cellBorder = style.BorderAll(1, line)
	}

	tblStyle := style.S().
		Width(style.Pct(100)).
		BorderCollapse(mode()).
		Border(outerBorder)
	thStyle := style.S().
		Padding(8, 12).
		Background(style.Hex("#e2eef1")).
		Color(ink).
		FontSize(12).
		FontWeight(style.FontWeightBold).
		Border(headBorder)
	tdStyle := style.S().
		Padding(8, 12).
		Background(white).
		FontSize(13).
		Border(cellBorder)
	spanStyle := tdStyle.Background(paper).FontWeight(style.FontWeightBold).Color(teal)
	footStyle := style.S().
		Padding(7, 12).
		Background(style.Hex("#eef5f7")).
		FontSize(12).
		Color(muted).
		Border(cellBorder)

	th := func(label string) kitex.Node {
		return gfx.TH(gfx.TableCellProps{Style: thStyle}, kitex.Text(label))
	}
	td := func(id, label string) kitex.Node {
		return gfx.TD(gfx.TableCellProps{ID: id, Style: tdStyle}, kitex.Text(label))
	}

	return gfx.View(gfx.ViewProps{ID: "panel-table", Style: style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).RowGap(16)},
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("BorderCollapse & spanning cells")),
				gfx.View(gfx.ViewProps{Style: controls},
					gfx.View(gfx.ViewProps{Style: pillLabel}, kitex.Text("Mode:")),
					chip("table-collapse", "Collapse", mode() == style.BorderCollapse, func() { setMode(style.BorderCollapse) }),
					chip("table-separate", "Separate", mode() == style.BorderSeparate, func() { setMode(style.BorderSeparate) }),
					gfx.View(gfx.ViewProps{Style: pillLabel}, kitex.Text("Borders:")),
					chip("table-solid", "Solid 1px", theme() == "solid", func() { setTheme("solid") }),
					chip("table-rgba", "Translucent", theme() == "translucent", func() { setTheme("translucent") }),
					chip("table-mixed", "2px header", theme() == "mixed", func() { setTheme("mixed") }),
				),
			),
			gfx.View(gfx.ViewProps{Style: cardNote},
				kitex.Text("Notice how Collapse merges adjacent borders into a single seam without double-darkening translucent borders or letting 1px cells overwrite 2px headers.")),
			gfx.View(gfx.ViewProps{Style: stage},
				gfx.Table(gfx.TableProps{ID: "layout-table", Style: tblStyle},
					gfx.THead(gfx.TableGroupProps{},
						gfx.TR(gfx.TableRowProps{}, th("Group"), th("Package"), th("Pipeline"), th("Status")),
					),
					gfx.TBody(gfx.TableGroupProps{},
						gfx.TR(gfx.TableRowProps{},
							gfx.TD(gfx.TableCellProps{ID: "cell-release", RowSpan: 2, Style: spanStyle}, kitex.Text("Release")),
							td("cell-gfx", "gfx"),
							td("cell-gpu", "Metal / Vulkan / D3D11 / WebGL2"),
							td("cell-st1", "Active"),
						),
						gfx.TR(gfx.TableRowProps{},
							td("cell-term", "term"),
							td("cell-tty", "UV / WASM cell grid"),
							td("cell-st2", "Active"),
						),
						gfx.TR(gfx.TableRowProps{},
							gfx.TD(gfx.TableCellProps{Style: spanStyle}, kitex.Text("Core")),
							td("cell-layout", "internal/layout"),
							td("cell-ng", "Flex + Grid + Table + Inline"),
							td("cell-st3", "Port-neutral"),
						),
					),
					gfx.TFoot(gfx.TableGroupProps{},
						gfx.TR(gfx.TableRowProps{},
							gfx.TD(gfx.TableCellProps{ColSpan: 4, Style: footStyle}, kitex.Text("Border collapse is inherited and resolved per edge in internal/layout.")),
						),
					),
				),
			),
		),
	)
})

// --- 4. Scrollbars Tab ---

var ScrollTab = kitex.FC("ScrollTab", func(kitex.NoProps) kitex.Node {
	sbMode, setSbMode := kitex.UseState(style.ScrollbarClassic)
	palette, setPalette := kitex.UseState("default")

	var sbStyle style.Scrollbar
	switch palette() {
	case "minimal":
		sbStyle = style.Scrollbar{
			Mode:             style.Some(sbMode()),
			Width:            style.Some(float32(8)),
			Radius:           style.Some(float32(4)),
			Inset:            style.Some(float32(1)),
			TrackColor:       style.Some(style.Transparent),
			TrackBorderColor: style.Some(style.Transparent),
			ThumbColor:       style.Some(style.RGBA(17, 38, 45, 90)),
			ThumbHoverColor:  style.Some(style.RGBA(17, 38, 45, 150)),
			ThumbActiveColor: style.Some(style.RGBA(17, 111, 115, 220)),
		}
	case "amber":
		sbStyle = style.Scrollbar{
			Mode:             style.Some(sbMode()),
			Width:            style.Some(float32(12)),
			Radius:           style.Some(float32(6)),
			Inset:            style.Some(float32(2)),
			TrackColor:       style.Some(style.Hex("#fef3c7")),
			TrackBorderColor: style.Some(style.Hex("#fcd34d")),
			ThumbColor:       style.Some(amber),
			ThumbHoverColor:  style.Some(style.Hex("#b45309")),
			ThumbActiveColor: style.Some(style.Hex("#78350f")),
		}
	default:
		sbStyle = style.Scrollbar{
			Mode: style.Some(sbMode()),
		}
	}

	items := make([]kitex.Node, 24)
	for i := range items {
		items[i] = gfx.View(gfx.ViewProps{
			Key: fmt.Sprintf("row-%d", i),
			Style: style.S().
				Display(style.DisplayFlex).
				JustifyContent(style.JustifyBetween).
				Padding(8, 12).
				MarginBottom(6).
				Background(white).
				Border(style.BorderRounded(1, line, 6)).
				FontSize(13),
		},
			gfx.View(gfx.ViewProps{}, kitex.Textf("Scrollable entry #%02d", i+1)),
			gfx.View(gfx.ViewProps{Style: style.S().Color(muted).FontSize(12)}, kitex.Text("Drag thumb or click track")),
		)
	}

	return gfx.View(gfx.ViewProps{
		ID: "panel-scroll",
		Style: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Width(style.Pct(100)).
			MinWidth(style.Px(0)).
			RowGap(16).
			Scrollbar(sbStyle),
	},
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Classic vs Overlay scrollbars (inherited)")),
				gfx.View(gfx.ViewProps{Style: controls},
					gfx.View(gfx.ViewProps{Style: pillLabel}, kitex.Text("Mode:")),
					chip("sb-classic", "Classic", sbMode() == style.ScrollbarClassic, func() { setSbMode(style.ScrollbarClassic) }),
					chip("sb-overlay", "Overlay", sbMode() == style.ScrollbarOverlay, func() { setSbMode(style.ScrollbarOverlay) }),
					gfx.View(gfx.ViewProps{Style: pillLabel}, kitex.Text("Style:")),
					chip("sb-default", "Default", palette() == "default", func() { setPalette("default") }),
					chip("sb-minimal", "Minimal", palette() == "minimal", func() { setPalette("minimal") }),
					chip("sb-amber", "Amber 12px", palette() == "amber", func() { setPalette("amber") }),
				),
			),
			gfx.View(gfx.ViewProps{Style: cardNote},
				kitex.Text("Scrollbars sit flush inside the container border-box (even with 14px padding) and inherit palette + mode from this panel.")),
			gfx.View(gfx.ViewProps{
				ID: "scroll-vertical",
				Style: style.S().
					Width(style.Pct(100)).
					MinWidth(style.Px(0)).
					Height(style.Px(210)).
					Padding(14).
					Background(paper).
					Border(style.BorderRounded(1, line, 10)).
					OverflowY(style.OverflowAuto).
					OverflowX(style.OverflowHidden),
			},
				gfx.View(gfx.ViewProps{ID: "scroll-vertical-inner"}, items...),
			),
		),
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Two-axis scrolling with corner clearance")),
			gfx.View(gfx.ViewProps{
				ID: "scroll-both",
				Style: style.S().
					Width(style.Pct(100)).
					MinWidth(style.Px(0)).
					Height(style.Px(140)).
					Padding(10).
					Background(paper).
					Border(style.BorderRounded(1, line, 10)).
					OverflowX(style.OverflowScroll).
					OverflowY(style.OverflowScroll),
			},
				gfx.View(gfx.ViewProps{
					Style: style.S().
						Width(style.Px(1100)).
						Height(style.Px(360)).
						Padding(16).
						Background(style.Hex("#e5f0f3")).
						Border(style.BorderRounded(1, line, 8)),
				},
					gfx.View(gfx.ViewProps{Style: style.S().FontWeight(style.FontWeightBold)}, kitex.Text("1100 x 360 wide canvas")),
					gfx.View(gfx.ViewProps{Style: style.S().FontSize(12).Color(muted).MarginTop(6)},
						kitex.Text("Drag either the horizontal or vertical thumb, or click anywhere on the tracks to page.")),
				),
			),
		),
	)
})

// --- 4. Lists Tab ---

var ListTab = kitex.FC("ListTab", func(kitex.NoProps) kitex.Node {
	marker, setMarker := kitex.UseState(style.ListStyleDisc)

	liStyle := style.S().FontSize(13).MarginBottom(4)
	subHeading := style.S().FontSize(12).FontWeight(style.FontWeightBold).Color(muted).MarginBottom(6)

	return gfx.View(gfx.ViewProps{
		ID: "panel-list",
		Style: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Width(style.Pct(100)).
			MinWidth(style.Px(0)).
			RowGap(16),
	},
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Virtual markers & hanging alignment")),
				gfx.View(gfx.ViewProps{Style: controls},
					gfx.View(gfx.ViewProps{Style: pillLabel}, kitex.Text("Marker:")),
					chip("list-disc", "Disc", marker() == style.ListStyleDisc, func() { setMarker(style.ListStyleDisc) }),
					chip("list-circle", "Circle", marker() == style.ListStyleCircle, func() { setMarker(style.ListStyleCircle) }),
					chip("list-square", "Square", marker() == style.ListStyleSquare, func() { setMarker(style.ListStyleSquare) }),
					chip("list-decimal", "Decimal", marker() == style.ListStyleDecimal, func() { setMarker(style.ListStyleDecimal) }),
					chip("list-none", "None", marker() == style.ListStyleNone, func() { setMarker(style.ListStyleNone) }),
				),
			),
			gfx.View(gfx.ViewProps{Style: cardNote},
				kitex.Text("Markers are synthesized during layout as virtual fragments so multi-line items stay aligned with the content column.")),
			gfx.View(gfx.ViewProps{Style: stage},
				gfx.UL(gfx.ULProps{
					ID:    "list-interactive",
					Style: style.S().ListStyleType(marker()).PaddingLeft(12),
				},
					gfx.LI(gfx.LIProps{ID: "list-item-1", Style: liStyle}, kitex.Text("Synchronize logical DOM nodes into the render tree")),
					gfx.LI(gfx.LIProps{ID: "list-item-2", Style: liStyle},
						kitex.Text("Longer list items wrap naturally inside their content column without sliding underneath the bullet or ordinal marker on subsequent lines.")),
					gfx.LI(gfx.LIProps{ID: "list-item-3", Style: liStyle}, kitex.Text("Paint immutable fragments to the active GPU scene")),
				),
			),
		),
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Nested unordered & ordered lists")),
			gfx.View(gfx.ViewProps{
				Style: stage.
					Display(style.DisplayFlex).
					ColumnGap(24),
			},
				gfx.View(gfx.ViewProps{Style: style.S().Flex(1, 1, style.Px(0)).MinWidth(style.Px(0))},
					gfx.View(gfx.ViewProps{Style: subHeading}, kitex.Text("Unordered (UL)")),
					gfx.UL(gfx.ULProps{ID: "list-nested-ul", Style: style.S().PaddingLeft(12)},
						gfx.LI(gfx.LIProps{Style: liStyle}, kitex.Text("Layout algorithms"),
							gfx.UL(gfx.ULProps{Style: style.S().ListStyleType(style.ListStyleCircle).PaddingLeft(16).MarginTop(4)},
								gfx.LI(gfx.LIProps{Style: liStyle}, kitex.Text("Flexbox & CSS Grid")),
								gfx.LI(gfx.LIProps{Style: liStyle}, kitex.Text("Tables & Virtual Lists")),
							),
						),
						gfx.LI(gfx.LIProps{Style: liStyle}, kitex.Text("Overflow clipping & scrollbars")),
					),
				),
				gfx.View(gfx.ViewProps{Style: style.S().Flex(1, 1, style.Px(0)).MinWidth(style.Px(0))},
					gfx.View(gfx.ViewProps{Style: subHeading}, kitex.Text("Ordered (OL)")),
					gfx.OL(gfx.OLProps{ID: "list-nested-ol", Style: style.S().PaddingLeft(12)},
						gfx.LI(gfx.LIProps{Style: liStyle}, kitex.Text("Resolve sparse styles")),
						gfx.LI(gfx.LIProps{Style: liStyle}, kitex.Text("Compute fragment tree"),
							gfx.UL(gfx.ULProps{Style: style.S().ListStyleType(style.ListStyleSquare).PaddingLeft(16).MarginTop(4)},
								gfx.LI(gfx.LIProps{Style: liStyle}, kitex.Text("Measure intrinsic widths")),
								gfx.LI(gfx.LIProps{Style: liStyle}, kitex.Text("Place positioned children")),
							),
						),
						gfx.LI(gfx.LIProps{Style: liStyle}, kitex.Text("Submit GPU batches")),
					),
				),
			),
		),
	)
})

// --- 6. Responsive Tab ---

var (
	respBadge = style.S().
			Padding(6, 12).
			Background(style.Hex("#e7f0f3")).
			Color(ink).
			FontSize(12).
			FontWeight(style.FontWeightBold).
			Border(style.BorderRounded(1, line, 6)).
			Media(style.Q().Dark(), style.S().
				Background(style.Hex("#1e343d")).
				Color(style.Hex("#e2eef1")).
				Border(style.BorderRounded(1, style.Hex("#33515d"), 6)))

	respWorkspace = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Gap(10).
			Padding(12).
			Background(paper).
			Color(ink).
			Border(style.BorderRounded(1, line, 10)).
			MediaFunc(style.Q().MinWidth(760), func(s style.Style) style.Style {
			return s.
				FlexDirection(style.FlexRow).
				Gap(14).
				Padding(16)
		}).
		MediaFunc(style.Q().Dark(), func(s style.Style) style.Style {
			return s.
				Background(style.Hex("#16262d")).
				Color(style.Hex("#e2eef1")).
				Border(style.BorderRounded(1, style.Hex("#2a4048"), 10))
		})

	respSidebar = style.S().
			Display(style.DisplayNone).
			Width(style.Px(150)).
			Padding(12).
			Background(style.Hex("#0f2a31")).
			Color(style.Hex("#d5e6eb")).
			Border(style.BorderRounded(0, style.Transparent, 8)).
			Media(style.Q().MinWidth(760), style.S().
				Display(style.DisplayFlex).
				FlexDirection(style.FlexColumn).
				RowGap(6))

	respGrid = style.S().
			Display(style.DisplayGrid).
			GridTemplateColumns(style.Fr(1)).
			GridGap(8).
			Flex(1, 1, style.Px(0)).
			MinWidth(style.Px(0)).
			Media(style.Q().MinWidth(760), style.S().
				GridTemplateColumns(style.Fr(1), style.Fr(1)).
				GridGap(12)).
			Media(style.Q().MinWidth(1040), style.S().
				GridTemplateColumns(style.Fr(1), style.Fr(1), style.Fr(1)).
				GridGap(14))

	respTile = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(4).
			Padding(12).
			Background(white).
			Color(ink).
			Border(style.BorderRounded(1, line, 8)).
			Media(style.Q().Dark(), style.S().
				Background(style.Hex("#1f353f")).
				Color(style.Hex("#eef5f7")).
				Border(style.BorderRounded(1, style.Hex("#35525e"), 8)))

	respTileSub = style.S().
			FontSize(12).
			Color(muted).
			Media(style.Q().Dark(), style.S().
				Color(style.Hex("#9ebcc5")))
)

var ResponsiveTab = kitex.FC("ResponsiveTab", func(kitex.NoProps) kitex.Node {
	vp := gfx.UseViewport()
	scheme := gfx.UseColorScheme()

	bp := "Compact (< 760px)"
	switch {
	case vp.Width >= 1040:
		bp = "Wide (>= 1040px)"
	case vp.Width >= 760:
		bp = "Medium (760–1039px)"
	}

	respCard := func(id, title, detail string, accent style.Color) kitex.Node {
		return gfx.View(gfx.ViewProps{ID: id, Style: respTile},
			gfx.View(gfx.ViewProps{Style: style.S().
				Width(style.Px(28)).
				Height(style.Px(4)).
				Background(accent).
				Border(style.BorderRounded(0, style.Transparent, 2)).
				MarginBottom(4),
			}),
			gfx.View(gfx.ViewProps{Style: style.S().FontSize(14).FontWeight(style.FontWeightBold)}, kitex.Text(title)),
			gfx.View(gfx.ViewProps{Style: respTileSub}, kitex.Text(detail)),
		)
	}

	return gfx.View(gfx.ViewProps{
		ID: "panel-responsive",
		Style: style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Width(style.Pct(100)).
			MinWidth(style.Px(0)).
			RowGap(16),
	},
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardHeader},
				gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Live viewport hook (gfx.UseViewport)")),
				gfx.View(gfx.ViewProps{Style: controls},
					gfx.View(gfx.ViewProps{ID: "responsive-viewport", Style: respBadge},
						kitex.Textf("%.0f x %.0f px", vp.Width, vp.Height)),
					gfx.View(gfx.ViewProps{ID: "responsive-breakpoint", Style: respBadge},
						kitex.Text(bp)),
					gfx.View(gfx.ViewProps{ID: "responsive-scheme", Style: respBadge},
						kitex.Textf("Scheme: %s", scheme)),
				),
			),
			gfx.View(gfx.ViewProps{Style: cardNote},
				kitex.Text("Resize the window to see gfx.UseViewport() update live while the workspace below adapts purely through declarative style.Media(...) rules.")),
		),
		gfx.View(gfx.ViewProps{Style: card},
			gfx.View(gfx.ViewProps{Style: cardTitle}, kitex.Text("Declarative @media breakpoints & color-scheme adaptation")),
			gfx.View(gfx.ViewProps{Style: cardNote},
				kitex.Text("Below 760px: column stack, sidebar hidden, 1-column grid. 760–1039px: row layout, sidebar shown, 2-column grid. 1040px+: 3-column grid.")),
			gfx.View(gfx.ViewProps{ID: "responsive-workspace", Style: respWorkspace},
				gfx.View(gfx.ViewProps{ID: "responsive-sidebar", Style: respSidebar},
					gfx.View(gfx.ViewProps{Style: style.S().FontSize(11).FontWeight(style.FontWeightBold).Color(style.Hex("#f1ae58"))}, kitex.Text("SIDEBAR")),
					gfx.View(gfx.ViewProps{Style: style.S().FontSize(12)}, kitex.Text("Visible at >= 760px")),
					gfx.View(gfx.ViewProps{Style: style.S().FontSize(11).Opacity(0.8)}, kitex.Text("Hidden on narrow viewports via style.Media.")),
				),
				gfx.View(gfx.ViewProps{ID: "responsive-cards", Style: respGrid},
					respCard("resp-card-1", "Adaptive direction", "Workspace switches column -> row at 760px.", teal),
					respCard("resp-card-2", "Responsive grid", "Tracks scale 1 -> 2 -> 3 columns with width.", ocean),
					respCard("resp-card-3", "Color scheme", "Surface and borders follow prefers-color-scheme.", amber),
				),
			),
		),
	)
})

var App = kitex.FC("LayoutShowcase", func(kitex.NoProps) kitex.Node {
	active, setActive := kitex.UseState("flex")

	cur := sections[0]
	navItems := make([]kitex.Node, len(sections))
	for i, sec := range sections {
		s := navBtn
		if sec.id == active() {
			s = navActive
			cur = sec
		}
		id := sec.id
		navItems[i] = gfx.Button(gfx.ButtonProps{
			Key:     id,
			ID:      "nav-" + id,
			Style:   s,
			OnPress: func() { setActive(id) },
		}, kitex.Text(sec.label))
	}

	var body kitex.Node
	switch active() {
	case "grid":
		body = GridTab()
	case "table":
		body = TableTab()
	case "list":
		body = ListTab()
	case "scroll":
		body = ScrollTab()
	case "responsive":
		body = ResponsiveTab()
	default:
		body = FlexTab()
	}

	return gfx.View(gfx.ViewProps{Style: page},
		gfx.View(gfx.ViewProps{Style: sidebar},
			gfx.View(gfx.ViewProps{Style: eyebrow}, kitex.Text("KITE  /  GFX")),
			gfx.View(gfx.ViewProps{Style: brand}, kitex.Text("Layout")),
			gfx.View(gfx.ViewProps{Style: navList}, navItems...),
			gfx.View(gfx.ViewProps{Style: sideHint},
				kitex.Text("Interactive playground for Flexbox, Grid, Tables, Lists, Scrollbars, and Responsive @media.")),
		),
		gfx.View(gfx.ViewProps{Style: mainPane},
			gfx.View(gfx.ViewProps{Style: topBar},
				gfx.View(gfx.ViewProps{},
					gfx.View(gfx.ViewProps{ID: "section-title", Style: heading}, kitex.Text(cur.title)),
					gfx.View(gfx.ViewProps{Style: subhead}, kitex.Text(cur.summary)),
				),
			),
			gfx.View(gfx.ViewProps{Style: bodyArea}, body),
		),
	)
})

func main() {
	preview.Run("Layout engine", 960, 680, App())
}
