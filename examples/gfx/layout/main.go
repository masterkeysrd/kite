package main

import (
	"fmt"

	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// App is the layout showcase: one tab per layout algorithm.
var App = kitex.FC("LayoutShowcase", func(kitex.NoProps) kitex.Node {
	active, setActive := kitex.UseState("flex")

	cur := sectionFor(active())

	return demoutil.Showcase.Props(demoutil.ShowcaseProps{
		Brand: "Layout",
		Hint: "Interactive playground for Flexbox, Grid, Tables, Lists, " +
			"Scrollbars, and Responsive @media.",
		Items:    sections,
		ActiveID: cur.ID,
		OnSelect: setActive,
		Title:    cur.Title,
		Summary:  cur.Summary,
	}, tabs[cur.ID]())
})

// FlexTabStyle holds the styles for FlexTab.
type FlexTabStyle struct {
	Panel style.Style
}

var flexTabStyle = FlexTabStyle{Panel: panelStyle}

// FlexTab shows justify-content, flex-grow ratios, wrapping and order.
var FlexTab = kitex.FC("FlexTab", func(kitex.NoProps) kitex.Node {
	s := flexTabStyle

	return gfx.View(gfx.ViewProps{ID: "panel-flex", Style: s.Panel},
		JustifyCard(),
		WrapCard(),
	)
})

// JustifyCardStyle holds the styles for JustifyCard.
type JustifyCardStyle struct {
	JustifyStage style.Style
	GrowStage    style.Style
}

var justifyCardStyle = JustifyCardStyle{
	JustifyStage: demoutil.StageStyle.
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		ColumnGap(8),
	GrowStage: demoutil.StageStyle.
		Display(style.DisplayFlex).
		ColumnGap(10),
}

// JustifyCard shows justify-content values and flex-grow ratios.
var JustifyCard = kitex.FC("JustifyCard", func(kitex.NoProps) kitex.Node {
	s := justifyCardStyle

	justify, setJustify := kitex.UseState(style.JustifyBetween)

	return LabCard.Props(labCardProps{
		Title: "Distribution & grow ratios",
		Controls: kitex.Fragment(
			ControlLabel.Props(controlLabelProps{Text: "Justify:"}),
			ChipRow.Props(chipRowProps{
				Chips: chipsFor(justifyOptions, justify(), setJustify),
			}),
		),
	},
		gfx.View(gfx.ViewProps{
			ID:    "flex-justify-stage",
			Style: s.JustifyStage.JustifyContent(justify()),
		},
			kitex.Map(justifyTiles, func(t tileProps, _ int) kitex.Node {
				return Tile.Props(t)
			}),
		),
		gfx.View(gfx.ViewProps{ID: "flex-grow-stage", Style: s.GrowStage},
			kitex.Map(growTiles, func(t tileProps, _ int) kitex.Node {
				return Tile.Props(t)
			}),
		),
	)
})

// WrapCardStyle holds the styles for WrapCard.
type WrapCardStyle struct {
	WrapStage  style.Style
	OrderStage style.Style
	Tag        style.Style
}

var wrapCardStyle = WrapCardStyle{
	WrapStage: demoutil.StageStyle.
		Display(style.DisplayFlex).
		Gap(8).
		OverflowX(style.OverflowAuto),
	OrderStage: demoutil.StageStyle.
		Display(style.DisplayFlex).
		ColumnGap(10),
	Tag: demoutil.TileStyle.
		Width(style.Px(110)).
		Padding(8, 10).
		Border(style.BorderRounded(1, demoutil.Line, 6)).
		FontSize(12).
		Media(demoutil.DarkQuery, style.S().
			Border(style.BorderRounded(1, demoutil.DarkLine, 6))),
}

// WrapCard shows line wrapping and explicit order.
var WrapCard = kitex.FC("WrapCard", func(kitex.NoProps) kitex.Node {
	s := wrapCardStyle

	wrapOn, setWrapOn := kitex.UseState(true)

	wrapMode := style.FlexNoWrap
	if wrapOn() {
		wrapMode = style.FlexWrapOn
	}

	return LabCard.Props(labCardProps{
		Title: "Wrapping & explicit order",
		Controls: ChipRow.Props(chipRowProps{
			Chips: chipsFor(wrapOptions, wrapOn(), setWrapOn),
		}),
	},
		gfx.View(gfx.ViewProps{
			ID:    "flex-wrap-stage",
			Style: s.WrapStage.FlexWrap(wrapMode),
		},
			kitex.Map(flexItems, func(_ struct{}, i int) kitex.Node {
				return gfx.View(gfx.ViewProps{
					Key:   fmt.Sprintf("tag-%d", i),
					Style: s.Tag,
				},
					kitex.Textf("Flex item %d", i+1),
				)
			}),
		),
		gfx.View.Style(s.OrderStage,
			kitex.Map(orderTiles, func(t tileProps, _ int) kitex.Node {
				return Tile.Props(t)
			}),
		),
	)
})

// GridTabStyle holds the styles for GridTab.
type GridTabStyle struct {
	Panel style.Style
	Stage style.Style
}

var gridTabStyle = GridTabStyle{
	Panel: panelStyle,
	Stage: demoutil.StageStyle.Display(style.DisplayGrid),
}

// GridTab shows 2D tracks, spanning cells and track gaps.
var GridTab = kitex.FC("GridTab", func(kitex.NoProps) kitex.Node {
	s := gridTabStyle

	cols, setCols := kitex.UseState(3)
	gapPx, setGapPx := kitex.UseState(float32(12))

	tracks := style.Repeat(cols(), style.Fr(1))

	return gfx.View(gfx.ViewProps{ID: "panel-grid", Style: s.Panel},
		LabCard.Props(labCardProps{
			Title: "2D tracks & spanning cells",
			Controls: kitex.Fragment(
				ControlLabel.Props(controlLabelProps{Text: "Tracks:"}),
				ChipRow.Props(chipRowProps{
					Chips: chipsFor(columnOptions, cols(), setCols),
				}),
				ControlLabel.Props(controlLabelProps{Text: "Gap:"}),
				ChipRow.Props(chipRowProps{
					Chips: chipsFor(gapOptions, gapPx(), setGapPx),
				}),
			),
		},
			gfx.View(gfx.ViewProps{
				ID:    "grid-stage",
				Style: s.Stage.GridTemplateColumns(tracks...).GridGap(gapPx()),
			},
				kitex.Map(gridCards, func(c gridCardProps, _ int) kitex.Node {
					return GridCard.Props(c)
				}),
			),
		),
	)
})

// GridCardStyle holds the styles for GridCard.
type GridCardStyle struct {
	Card  style.Style
	Title style.Style
	Body  style.Style
}

var gridCardStyle = GridCardStyle{
	Card: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(4).
		Padding(12).
		Color(demoutil.White).
		Border(style.BorderRounded(0, style.Transparent, 8)),
	Title: style.S().FontSize(14).FontWeight(style.FontWeightBold),
	Body:  style.S().FontSize(12).Opacity(0.9),
}

type gridCardProps struct {
	ID    string
	Title string
	Body  string
	Color style.Color
	Style style.Style
}

// GridCard is a colored grid cell with a title and a line of detail.
var GridCard = kitex.FC("GridCard", func(p gridCardProps) kitex.Node {
	s := gridCardStyle

	return gfx.View(gfx.ViewProps{
		Key:   p.ID,
		ID:    p.ID,
		Style: s.Card.Background(p.Color).Merge(p.Style),
	},
		gfx.View.Style(s.Title,
			kitex.Text(p.Title),
		),
		gfx.View.Style(s.Body,
			kitex.Text(p.Body),
		),
	)
})

// TableTabStyle holds the styles for TableTab.
type TableTabStyle struct {
	Panel style.Style
	Stage style.Style
}

var tableTabStyle = TableTabStyle{
	Panel: panelStyle,
	Stage: demoutil.StageStyle,
}

// TableTab shows border-collapse modes, border themes and spanning cells.
var TableTab = kitex.FC("TableTab", func(kitex.NoProps) kitex.Node {
	s := tableTabStyle

	mode, setMode := kitex.UseState(style.BorderCollapse)
	theme, setTheme := kitex.UseState("solid")
	clip, setClip := kitex.UseState(style.BackgroundClipBorderBox)

	return gfx.View(gfx.ViewProps{ID: "panel-table", Style: s.Panel},
		LabCard.Props(labCardProps{
			Title: "BorderCollapse & spanning cells",
			Note: "Notice how Collapse merges adjacent borders into a single seam " +
				"without double-darkening translucent borders or letting 1px " +
				"cells overwrite 2px headers.",
			Controls: kitex.Fragment(
				ControlLabel.Props(controlLabelProps{Text: "Mode:"}),
				ChipRow.Props(chipRowProps{
					Chips: chipsFor(borderModeOptions, mode(), setMode),
				}),
				ControlLabel.Props(controlLabelProps{Text: "Borders:"}),
				ChipRow.Props(chipRowProps{
					Chips: chipsFor(borderThemeOptions, theme(), setTheme),
				}),
				ControlLabel.Props(controlLabelProps{Text: "Clip:"}),
				ChipRow.Props(chipRowProps{
					Chips: chipsFor(clipOptions, clip(), setClip),
				}),
			),
		},
			gfx.View.Style(s.Stage,
				BorderTable.Props(borderTableProps{Mode: mode(), Theme: theme(), Clip: clip()}),
			),
		),
	)
})

// BorderTableStyle holds the styles for BorderTable.
type BorderTableStyle struct {
	Table style.Style
	Head  style.Style
	Cell  style.Style
	Span  style.Style
	Foot  style.Style
}

var borderTableStyle = newBorderTableStyle()

func newBorderTableStyle() BorderTableStyle {
	cell := style.S().
		Padding(8, 12).
		Background(demoutil.White).
		Color(demoutil.Ink).
		FontSize(13).
		Media(style.Q().Dark(), style.S().
			Background(style.Hex("#111622")).
			Color(style.Hex("#e2e8f0")))

	return BorderTableStyle{
		Table: style.S().Width(style.Pct(100)),
		Head: style.S().
			Padding(8, 12).
			Background(style.Hex("#f1f5f9")).
			Color(demoutil.Ink).
			FontSize(12).
			FontWeight(style.FontWeightBold).
			Media(style.Q().Dark(), style.S().
				Background(style.Hex("#1e2738")).
				Color(style.Hex("#f1f5f9"))),
		Cell: cell,
		Span: cell.
			Background(demoutil.SubtleBg).
			FontWeight(style.FontWeightBold).
			Color(demoutil.Accent).
			Media(style.Q().Dark(), style.S().
				Background(style.Hex("#182235")).
				Color(demoutil.Sky)),
		Foot: style.S().
			Padding(7, 12).
			Background(demoutil.SubtleBg).
			FontSize(12).
			Color(demoutil.Muted).
			Media(style.Q().Dark(), style.S().
				Background(style.Hex("#181f2e")).
				Color(style.Hex("#94a3b8"))),
	}
}

type borderTableProps struct {
	Mode  style.BorderCollapseMode
	Theme string
	Clip  style.BackgroundClip
}

// BorderTable is the sample table drawn with one border mode and theme.
var BorderTable = kitex.FC("BorderTable", func(p borderTableProps) kitex.Node {
	s := borderTableStyle

	outerBorder, headBorder, cellBorder := tableBorders(p.Theme)

	table := s.Table.BorderCollapse(p.Mode).Merge(outerBorder)
	head := s.Head.Merge(headBorder).BackgroundClip(p.Clip)
	cell := s.Cell.Merge(cellBorder)
	span := s.Span.Merge(cellBorder)
	foot := s.Foot.Merge(cellBorder)

	return gfx.Table(gfx.TableProps{ID: "layout-table", Style: table},
		gfx.THead(gfx.TableGroupProps{},
			gfx.TR(gfx.TableRowProps{},
				kitex.Map(tableHeaders, func(h string, _ int) kitex.Node {
					return gfx.TH(gfx.TableCellProps{
						Key:   h,
						ID:    "table-head-" + h,
						Style: head,
					},
						kitex.Text(h),
					)
				}),
			),
		),
		gfx.TBody(gfx.TableGroupProps{},
			kitex.Map(tableRows, func(r tableRow, _ int) kitex.Node {
				return gfx.TR(gfx.TableRowProps{Key: r.Key},
					kitex.If(r.Group != "", func() kitex.Node {
						return gfx.TD(gfx.TableCellProps{
							ID:      r.GroupID,
							RowSpan: r.GroupSpan,
							Style:   span,
						},
							kitex.Text(r.Group),
						)
					}),
					kitex.Map(r.Cells, func(c tableCell, _ int) kitex.Node {
						return gfx.TD(gfx.TableCellProps{
							Key:   c.Text,
							ID:    c.ID,
							Style: cell,
						},
							kitex.Text(c.Text),
						)
					}),
				)
			}),
		),
		gfx.TFoot(gfx.TableGroupProps{},
			gfx.TR(gfx.TableRowProps{},
				gfx.TD(gfx.TableCellProps{ColSpan: 4, Style: foot},
					kitex.Text("Border collapse is inherited and resolved "+
						"per edge in internal/layout."),
				),
			),
		),
	)
})

// ScrollTabStyle holds the styles for ScrollTab.
type ScrollTabStyle struct {
	Panel    style.Style
	Row      style.Style
	RowHint  style.Style
	Viewport style.Style
}

var scrollTabStyle = ScrollTabStyle{
	Panel: wideColumnStyle,
	Row: demoutil.TileStyle.
		Display(style.DisplayFlex).
		JustifyContent(style.JustifyBetween).
		Padding(8, 12).
		MarginBottom(6).
		Border(style.BorderRounded(1, demoutil.Line, 6)).
		FontSize(13).
		Media(demoutil.DarkQuery, style.S().
			Border(style.BorderRounded(1, demoutil.DarkLine, 6))),
	RowHint: demoutil.HintStyle,
	Viewport: style.S().
		Width(style.Pct(100)).
		MinWidth(style.Px(0)).
		Height(style.Px(210)).
		Padding(14).
		Background(demoutil.SubtleBg).
		Border(style.BorderRounded(1, demoutil.Line, 10)).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden),
}

// ScrollTab shows classic and overlay scrollbars and two-axis scrolling.
var ScrollTab = kitex.FC("ScrollTab", func(kitex.NoProps) kitex.Node {
	s := scrollTabStyle

	sbMode, setSbMode := kitex.UseState(style.ScrollbarClassic)
	palette, setPalette := kitex.UseState("default")

	sbStyle := scrollbarFor(palette(), sbMode())

	return gfx.View(gfx.ViewProps{ID: "panel-scroll", Style: s.Panel.Scrollbar(sbStyle)},
		LabCard.Props(labCardProps{
			Title: "Classic vs Overlay scrollbars (inherited)",
			Note: "Scrollbars sit flush inside the container border-box (even with " +
				"14px padding) and inherit palette + mode from this panel.",
			Controls: kitex.Fragment(
				ControlLabel.Props(controlLabelProps{Text: "Mode:"}),
				ChipRow.Props(chipRowProps{
					Chips: chipsFor(scrollModeOptions, sbMode(), setSbMode),
				}),
				ControlLabel.Props(controlLabelProps{Text: "Style:"}),
				ChipRow.Props(chipRowProps{
					Chips: chipsFor(paletteOptions, palette(), setPalette),
				}),
			),
		},
			gfx.View(gfx.ViewProps{ID: "scroll-vertical", Style: s.Viewport},
				gfx.View(gfx.ViewProps{ID: "scroll-vertical-inner"},
					kitex.Map(scrollRows, func(_ struct{}, i int) kitex.Node {
						return gfx.View(gfx.ViewProps{
							Key:   fmt.Sprintf("row-%d", i),
							Style: s.Row,
						},
							gfx.View(gfx.ViewProps{},
								kitex.Textf("Scrollable entry #%02d", i+1),
							),
							gfx.View.Style(s.RowHint,
								kitex.Text("Drag thumb or click track"),
							),
						)
					}),
				),
			),
		),
		TwoAxisCard(),
	)
})

// TwoAxisCardStyle holds the styles for TwoAxisCard.
type TwoAxisCardStyle struct {
	Both       style.Style
	Canvas     style.Style
	CanvasHead style.Style
	CanvasNote style.Style
}

var twoAxisCardStyle = TwoAxisCardStyle{
	Both: style.S().
		Width(style.Pct(100)).
		MinWidth(style.Px(0)).
		Height(style.Px(140)).
		Padding(10).
		Background(demoutil.SubtleBg).
		Border(style.BorderRounded(1, demoutil.Line, 10)).
		OverflowX(style.OverflowScroll).
		OverflowY(style.OverflowScroll),
	Canvas: style.S().
		Width(style.Px(1100)).
		Height(style.Px(360)).
		Padding(16).
		Background(style.Hex("#f1f5f9")).
		Border(style.BorderRounded(1, demoutil.Line, 8)).
		Media(style.Q().Dark(), style.S().
			Background(style.Hex("#182235")).
			Border(style.BorderRounded(1, demoutil.DarkLine, 8))),
	CanvasHead: style.S().FontWeight(style.FontWeightBold),
	CanvasNote: style.S().FontSize(12).Color(demoutil.Muted).MarginTop(6),
}

// TwoAxisCard shows a canvas that scrolls on both axes.
var TwoAxisCard = kitex.FC("TwoAxisCard", func(kitex.NoProps) kitex.Node {
	s := twoAxisCardStyle

	return LabCard.Props(labCardProps{Title: "Two-axis scrolling with corner clearance"},
		gfx.View(gfx.ViewProps{ID: "scroll-both", Style: s.Both},
			gfx.View.Style(s.Canvas,
				gfx.View.Style(s.CanvasHead,
					kitex.Text("1100 x 360 wide canvas"),
				),
				gfx.View.Style(s.CanvasNote,
					kitex.Text("Drag either the horizontal or vertical thumb, "+
						"or click anywhere on the tracks to page."),
				),
			),
		),
	)
})

// ListTabStyle holds the styles for ListTab.
type ListTabStyle struct {
	Panel style.Style
}

var listTabStyle = ListTabStyle{Panel: wideColumnStyle}

// ListTab shows list markers, hanging alignment and nested lists.
var ListTab = kitex.FC("ListTab", func(kitex.NoProps) kitex.Node {
	s := listTabStyle

	return gfx.View(gfx.ViewProps{ID: "panel-list", Style: s.Panel},
		MarkerCard(),
		NestedListsCard(),
	)
})

// MarkerCardStyle holds the styles for MarkerCard.
type MarkerCardStyle struct {
	Stage style.Style
	List  style.Style
	Item  style.Style
}

var markerCardStyle = MarkerCardStyle{
	Stage: demoutil.StageStyle,
	List:  style.S().PaddingLeft(12),
	Item:  style.S().FontSize(13).MarginBottom(4),
}

// MarkerCard lets you pick the list marker of a list with wrapping items.
var MarkerCard = kitex.FC("MarkerCard", func(kitex.NoProps) kitex.Node {
	s := markerCardStyle

	marker, setMarker := kitex.UseState(style.ListStyleDisc)

	return LabCard.Props(labCardProps{
		Title: "Virtual markers & hanging alignment",
		Note: "Markers are synthesized during layout as virtual fragments so " +
			"multi-line items stay aligned with the content column.",
		Controls: kitex.Fragment(
			ControlLabel.Props(controlLabelProps{Text: "Marker:"}),
			ChipRow.Props(chipRowProps{
				Chips: chipsFor(markerOptions, marker(), setMarker),
			}),
		),
	},
		gfx.View.Style(s.Stage,
			gfx.UL(gfx.ULProps{
				ID:    "list-interactive",
				Style: s.List.ListStyleType(marker()),
			},
				gfx.LI(gfx.LIProps{ID: "list-item-1", Style: s.Item},
					kitex.Text("Synchronize logical DOM nodes into the render tree"),
				),
				gfx.LI(gfx.LIProps{ID: "list-item-2", Style: s.Item},
					kitex.Text("Longer list items wrap naturally inside their "+
						"content column without sliding underneath the bullet or "+
						"ordinal marker on subsequent lines."),
				),
				gfx.LI(gfx.LIProps{ID: "list-item-3", Style: s.Item},
					kitex.Text("Paint immutable fragments to the active GPU scene"),
				),
			),
		),
	)
})

// NestedListsCardStyle holds the styles for NestedListsCard.
type NestedListsCardStyle struct {
	Stage      style.Style
	Column     style.Style
	SubHeading style.Style
	List       style.Style
	CircleList style.Style
	SquareList style.Style
	Item       style.Style
}

var nestedListsCardStyle = NestedListsCardStyle{
	Stage: demoutil.StageStyle.
		Display(style.DisplayFlex).
		ColumnGap(24),
	Column: style.S().
		Flex(1, 1, style.Px(0)).
		MinWidth(style.Px(0)),
	SubHeading: style.S().
		FontSize(12).
		FontWeight(style.FontWeightBold).
		Color(demoutil.Muted).
		MarginBottom(6),
	List: style.S().PaddingLeft(12),
	CircleList: style.S().
		ListStyleType(style.ListStyleCircle).
		PaddingLeft(16).
		MarginTop(4),
	SquareList: style.S().
		ListStyleType(style.ListStyleSquare).
		PaddingLeft(16).
		MarginTop(4),
	Item: style.S().FontSize(13).MarginBottom(4),
}

// NestedListsCard shows nested unordered and ordered lists side by side.
var NestedListsCard = kitex.FC("NestedListsCard", func(kitex.NoProps) kitex.Node {
	s := nestedListsCardStyle

	return LabCard.Props(labCardProps{Title: "Nested unordered & ordered lists"},
		gfx.View.Style(s.Stage,
			gfx.View.Style(s.Column,
				gfx.View.Style(s.SubHeading,
					kitex.Text("Unordered (UL)"),
				),
				gfx.UL(gfx.ULProps{ID: "list-nested-ul", Style: s.List},
					gfx.LI.Style(s.Item,
						kitex.Text("Layout algorithms"),
						gfx.UL.Style(s.CircleList,
							gfx.LI.Style(s.Item,
								kitex.Text("Flexbox & CSS Grid"),
							),
							gfx.LI.Style(s.Item,
								kitex.Text("Tables & Virtual Lists"),
							),
						),
					),
					gfx.LI.Style(s.Item,
						kitex.Text("Overflow clipping & scrollbars"),
					),
				),
			),
			gfx.View.Style(s.Column,
				gfx.View.Style(s.SubHeading,
					kitex.Text("Ordered (OL)"),
				),
				gfx.OL(gfx.OLProps{ID: "list-nested-ol", Style: s.List},
					gfx.LI.Style(s.Item,
						kitex.Text("Resolve sparse styles"),
					),
					gfx.LI.Style(s.Item,
						kitex.Text("Compute fragment tree"),
						gfx.UL.Style(s.SquareList,
							gfx.LI.Style(s.Item,
								kitex.Text("Measure intrinsic widths"),
							),
							gfx.LI.Style(s.Item,
								kitex.Text("Place positioned children"),
							),
						),
					),
					gfx.LI.Style(s.Item,
						kitex.Text("Submit GPU batches"),
					),
				),
			),
		),
	)
})

// ResponsiveTabStyle holds the styles for ResponsiveTab.
type ResponsiveTabStyle struct {
	Panel style.Style
}

var responsiveTabStyle = ResponsiveTabStyle{Panel: wideColumnStyle}

// ResponsiveTab shows the live viewport hook and declarative @media rules.
var ResponsiveTab = kitex.FC("ResponsiveTab", func(kitex.NoProps) kitex.Node {
	s := responsiveTabStyle

	return gfx.View(gfx.ViewProps{ID: "panel-responsive", Style: s.Panel},
		ViewportCard(),
		WorkspaceCard(),
	)
})

// ViewportCardStyle holds the styles for ViewportCard.
type ViewportCardStyle struct {
	Badge style.Style
}

var viewportCardStyle = ViewportCardStyle{
	Badge: style.S().
		Padding(6, 12).
		Background(style.Hex("#f1f5f9")).
		Color(demoutil.Ink).
		FontSize(12).
		FontWeight(style.FontWeightBold).
		Border(style.BorderRounded(1, demoutil.Line, 6)).
		Media(style.Q().Dark(), style.S().
			Background(style.Hex("#222b3d")).
			Color(style.Hex("#e2e8f0")).
			Border(style.BorderRounded(1, demoutil.DarkLine, 6))),
}

// ViewportCard reads the viewport and color scheme hooks live.
var ViewportCard = kitex.FC("ViewportCard", func(kitex.NoProps) kitex.Node {
	s := viewportCardStyle

	vp := gfx.UseViewport()
	scheme := gfx.UseColorScheme()

	bp := breakpointFor(vp.Width)

	return LabCard.Props(labCardProps{
		Title: "Live viewport hook (gfx.UseViewport)",
		Note: "Resize the window to see gfx.UseViewport() update live while the " +
			"workspace below adapts purely through declarative " +
			"style.Media(...) rules.",
		Controls: kitex.Fragment(
			gfx.View(gfx.ViewProps{ID: "responsive-viewport", Style: s.Badge},
				kitex.Textf("%.0f x %.0f px", vp.Width, vp.Height),
			),
			gfx.View(gfx.ViewProps{ID: "responsive-breakpoint", Style: s.Badge},
				kitex.Text(bp),
			),
			gfx.View(gfx.ViewProps{ID: "responsive-scheme", Style: s.Badge},
				kitex.Textf("Scheme: %s", scheme),
			),
		),
	})
})

// WorkspaceCardStyle holds the styles for WorkspaceCard.
type WorkspaceCardStyle struct {
	Workspace style.Style
	Sidebar   style.Style
	Eyebrow   style.Style
	Line      style.Style
	Small     style.Style
	Grid      style.Style
}

var workspaceCardStyle = WorkspaceCardStyle{
	Workspace: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		Gap(10).
		Padding(12).
		Background(demoutil.SubtleBg).
		Color(demoutil.Ink).
		Border(style.BorderRounded(1, demoutil.Line, 10)).
		MediaFunc(style.Q().MinWidth(760), func(s style.Style) style.Style {
			return s.
				FlexDirection(style.FlexRow).
				Gap(14).
				Padding(16)
		}).
		MediaFunc(style.Q().Dark(), func(s style.Style) style.Style {
			return s.
				Background(style.Hex("#161d2b")).
				Color(style.Hex("#e2e8f0")).
				Border(style.BorderRounded(1, demoutil.DarkLine, 10))
		}),
	Sidebar: style.S().
		Display(style.DisplayNone).
		Width(style.Px(150)).
		Padding(12).
		Background(style.Hex("#111622")).
		Color(style.Hex("#cbd5e1")).
		Border(style.BorderRounded(0, style.Transparent, 8)).
		Media(style.Q().MinWidth(760), style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(6)),
	Eyebrow: style.S().
		FontSize(11).
		FontWeight(style.FontWeightBold).
		Color(demoutil.Sky),
	Line:  style.S().FontSize(12),
	Small: style.S().FontSize(11).Opacity(0.8),
	Grid: style.S().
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
			GridGap(14)),
}

// WorkspaceCard shows a workspace that adapts through @media rules.
var WorkspaceCard = kitex.FC("WorkspaceCard", func(kitex.NoProps) kitex.Node {
	s := workspaceCardStyle

	return LabCard.Props(labCardProps{
		Title: "Declarative @media breakpoints & color-scheme adaptation",
		Note: "Below 760px: column stack, sidebar hidden, 1-column grid. " +
			"760–1039px: row layout, sidebar shown, 2-column grid. " +
			"1040px+: 3-column grid.",
	},
		gfx.View(gfx.ViewProps{ID: "responsive-workspace", Style: s.Workspace},
			gfx.View(gfx.ViewProps{ID: "responsive-sidebar", Style: s.Sidebar},
				gfx.View.Style(s.Eyebrow,
					kitex.Text("SIDEBAR"),
				),
				gfx.View.Style(s.Line,
					kitex.Text("Visible at >= 760px"),
				),
				gfx.View.Style(s.Small,
					kitex.Text("Hidden on narrow viewports via style.Media."),
				),
			),
			gfx.View(gfx.ViewProps{ID: "responsive-cards", Style: s.Grid},
				kitex.Map(responsiveCards, func(c responsiveCardProps, _ int) kitex.Node {
					return ResponsiveCard.Props(c)
				}),
			),
		),
	)
})

// ResponsiveCardStyle holds the styles for ResponsiveCard.
type ResponsiveCardStyle struct {
	Card   style.Style
	Accent style.Style
	Title  style.Style
	Detail style.Style
}

var responsiveCardStyle = ResponsiveCardStyle{
	Card: style.S().
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(4).
		Padding(12).
		Background(demoutil.White).
		Color(demoutil.Ink).
		Border(style.BorderRounded(1, demoutil.Line, 8)).
		Media(style.Q().Dark(), style.S().
			Background(style.Hex("#1e2738")).
			Color(style.Hex("#f1f5f9")).
			Border(style.BorderRounded(1, demoutil.DarkLine, 8))),
	Accent: style.S().
		Width(style.Px(28)).
		Height(style.Px(4)).
		Border(style.BorderRounded(0, style.Transparent, 2)).
		MarginBottom(4),
	Title: style.S().FontSize(14).FontWeight(style.FontWeightBold),
	Detail: style.S().
		FontSize(12).
		Color(demoutil.Muted).
		Media(style.Q().Dark(), style.S().Color(style.Hex("#94a3b8"))),
}

type responsiveCardProps struct {
	ID     string
	Title  string
	Detail string
	Accent style.Color
}

// ResponsiveCard is one tile of the responsive grid.
var ResponsiveCard = kitex.FC("ResponsiveCard", func(p responsiveCardProps) kitex.Node {
	s := responsiveCardStyle

	return gfx.View(gfx.ViewProps{Key: p.ID, ID: p.ID, Style: s.Card},
		gfx.View.Style(s.Accent.Background(p.Accent)),
		gfx.View.Style(s.Title,
			kitex.Text(p.Title),
		),
		gfx.View.Style(s.Detail,
			kitex.Text(p.Detail),
		),
	)
})

// LabCardStyle holds the styles for LabCard.
type LabCardStyle struct {
	Card     style.Style
	Header   style.Style
	Title    style.Style
	Controls style.Style
	Note     style.Style
}

var labCardStyle = LabCardStyle{
	Card:     demoutil.CardStyle,
	Header:   demoutil.CardHeaderStyle,
	Title:    demoutil.CardTitleStyle,
	Controls: demoutil.ControlsStyle,
	Note:     demoutil.CardNoteStyle,
}

type labCardProps struct {
	Title    string
	Note     string
	Controls kitex.Node
}

// LabCard is a titled card with an optional control strip and note.
var LabCard = kitex.FCC("LabCard", func(p labCardProps, body ...kitex.Node) kitex.Node {
	s := labCardStyle

	return gfx.View.Style(s.Card,
		kitex.IfElseFn(p.Controls != nil,
			func() kitex.Node {
				return gfx.View.Style(s.Header,
					gfx.View.Style(s.Title,
						kitex.Text(p.Title),
					),
					gfx.View.Style(s.Controls,
						p.Controls,
					),
				)
			},
			func() kitex.Node {
				return gfx.View.Style(s.Title,
					kitex.Text(p.Title),
				)
			},
		),
		kitex.If(p.Note != "", func() kitex.Node {
			return gfx.View.Style(s.Note,
				kitex.Text(p.Note),
			)
		}),
		kitex.Fragment(body...),
	)
})

// TileStyle holds the styles for Tile.
type TileStyle struct {
	Box style.Style
}

var tileStyle = TileStyle{
	Box: style.S().
		Padding(10, 14).
		Color(demoutil.White).
		FontWeight(style.FontWeightBold).
		FontSize(13).
		Border(style.BorderRounded(0, style.Transparent, 8)),
}

type tileProps struct {
	Key   string
	Text  string
	Color style.Color
	Style style.Style
}

// Tile is a colored flex item; Style is merged over its defaults.
var Tile = kitex.FC("Tile", func(p tileProps) kitex.Node {
	s := tileStyle

	return gfx.View.Style(s.Box.Background(p.Color).Merge(p.Style),
		kitex.Text(p.Text),
	)
})

// ControlLabelStyle holds the styles for ControlLabel.
type ControlLabelStyle struct {
	Label style.Style
}

var controlLabelStyle = ControlLabelStyle{Label: demoutil.ChipLabelStyle}

type controlLabelProps struct {
	Text string
}

// ControlLabel names a group of chips.
var ControlLabel = kitex.FC("ControlLabel", func(p controlLabelProps) kitex.Node {
	s := controlLabelStyle

	return gfx.View.Style(s.Label,
		kitex.Text(p.Text),
	)
})

type chipRowProps struct {
	Chips []demoutil.ChipProps
}

// ChipRow renders a group of selectable chips side by side.
var ChipRow = kitex.FC("ChipRow", func(p chipRowProps) kitex.Node {
	return kitex.Map(p.Chips, func(c demoutil.ChipProps, _ int) kitex.Node {
		return demoutil.Chip.Props(c)
	})
})

var (
	panelStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			RowGap(16)
	wideColumnStyle = panelStyle.
			Width(style.Pct(100)).
			MinWidth(style.Px(0))
)

var sections = []demoutil.NavItem{
	{
		ID:      "flex",
		Label:   "Flexbox",
		Title:   "Flexbox layout",
		Summary: "Main-axis distribution, flex-grow ratios, order, and line wrapping.",
	},
	{
		ID:      "grid",
		Label:   "CSS Grid",
		Title:   "CSS Grid layout",
		Summary: "Fractional tracks, column/row spans, and configurable track gaps.",
	},
	{
		ID:    "table",
		Label: "Tables",
		Title: "Table border collapse",
		Summary: "Toggle BorderSeparate vs BorderCollapse with spanning cells and " +
			"mixed borders.",
	},
	{
		ID:    "list",
		Label: "Lists",
		Title: "List layout & markers",
		Summary: "Virtual markers (disc, circle, square, decimal, none), hanging " +
			"wraps, and nesting.",
	},
	{
		ID:    "scroll",
		Label: "Scrollbars",
		Title: "Overflow & scrollbars",
		Summary: "Toggle Classic vs Overlay mode, custom palettes, drag-to-scroll, " +
			"and paging.",
	},
	{
		ID:    "responsive",
		Label: "Responsive",
		Title: "Responsive @media & viewport",
		Summary: "Declarative style.Media(...) breakpoints, color-scheme adaptation, " +
			"and live gfx.UseViewport() readout.",
	},
}

var tabs = map[string]kitex.Component[kitex.NoProps]{
	"flex":       FlexTab,
	"grid":       GridTab,
	"table":      TableTab,
	"list":       ListTab,
	"scroll":     ScrollTab,
	"responsive": ResponsiveTab,
}

func sectionFor(id string) demoutil.NavItem {
	for _, sec := range sections {
		if sec.ID == id {
			return sec
		}
	}

	return sections[0]
}

type option[T comparable] struct {
	ID    string
	Label string
	Value T
}

func chipsFor[T comparable](
	options []option[T],
	current T,
	set func(T),
) []demoutil.ChipProps {
	chips := make([]demoutil.ChipProps, len(options))
	for i, o := range options {
		chips[i] = demoutil.ChipProps{
			Key:    o.ID,
			ID:     o.ID,
			Label:  o.Label,
			Active: o.Value == current,
			OnPress: func() {
				set(o.Value)
			},
		}
	}

	return chips
}

var justifyOptions = []option[style.Justify]{
	{"flex-justify-start", "Start", style.JustifyStart},
	{"flex-justify-center", "Center", style.JustifyCenter},
	{"flex-justify-between", "Between", style.JustifyBetween},
	{"flex-justify-evenly", "Evenly", style.JustifyEvenly},
}

var wrapOptions = []option[bool]{
	{"flex-wrap-on", "Wrap", true},
	{"flex-wrap-off", "No wrap", false},
}

var columnOptions = []option[int]{
	{"grid-cols-3", "3 cols", 3},
	{"grid-cols-4", "4 cols", 4},
}

var gapOptions = []option[float32]{
	{"grid-gap-8", "8 px", 8},
	{"grid-gap-16", "16 px", 16},
}

var borderModeOptions = []option[style.BorderCollapseMode]{
	{"table-collapse", "Collapse", style.BorderCollapse},
	{"table-separate", "Separate", style.BorderSeparate},
}

var borderThemeOptions = []option[string]{
	{"table-solid", "Solid 1px", "solid"},
	{"table-rgba", "Translucent", "translucent"},
	{"table-mixed", "2px header", "mixed"},
}

var clipOptions = []option[style.BackgroundClip]{
	{"table-clip-border", "Border", style.BackgroundClipBorderBox},
	{"table-clip-padding", "Padding", style.BackgroundClipPaddingBox},
	{"table-clip-content", "Content", style.BackgroundClipContentBox},
}

var scrollModeOptions = []option[style.ScrollbarMode]{
	{"sb-classic", "Classic", style.ScrollbarClassic},
	{"sb-overlay", "Overlay", style.ScrollbarOverlay},
}

var paletteOptions = []option[string]{
	{"sb-default", "Default", "default"},
	{"sb-minimal", "Minimal", "minimal"},
	{"sb-amber", "Amber 12px", "amber"},
}

var markerOptions = []option[style.ListStyleType]{
	{"list-disc", "Disc", style.ListStyleDisc},
	{"list-circle", "Circle", style.ListStyleCircle},
	{"list-square", "Square", style.ListStyleSquare},
	{"list-decimal", "Decimal", style.ListStyleDecimal},
	{"list-none", "None", style.ListStyleNone},
}

var flexItems = make([]struct{}, 8)

var scrollRows = make([]struct{}, 24)

var justifyTiles = []tileProps{
	{Key: "alpha", Text: "Alpha", Color: demoutil.Accent, Style: style.S().Width(style.Px(90))},
	{Key: "beta", Text: "Beta", Color: demoutil.Ocean, Style: style.S().Width(style.Px(90))},
	{Key: "gamma", Text: "Gamma", Color: demoutil.Amber, Style: style.S().Width(style.Px(90))},
}

var growTiles = []tileProps{
	{
		Key:   "grow-a",
		Text:  "grow 1",
		Color: demoutil.Accent,
		Style: style.S().Flex(1, 1, style.Px(0)),
	},
	{
		Key:   "grow-b",
		Text:  "grow 2",
		Color: demoutil.Ocean,
		Style: style.S().Flex(2, 1, style.Px(0)),
	},
	{
		Key:   "grow-c",
		Text:  "grow 1",
		Color: demoutil.Amber,
		Style: style.S().Flex(1, 1, style.Px(0)),
	},
}

var orderTiles = []tileProps{
	{Key: "o1", Text: "DOM #1 (order 3)", Color: demoutil.Slate, Style: style.S().Order(3)},
	{Key: "o2", Text: "DOM #2 (order 1)", Color: demoutil.Accent, Style: style.S().Order(1)},
	{Key: "o3", Text: "DOM #3 (order 2)", Color: demoutil.Ocean, Style: style.S().Order(2)},
}

var gridCards = []gridCardProps{
	{
		ID:    "grid-hero",
		Title: "Hero (col span 2)",
		Body:  "Spans two fractional tracks.",
		Color: demoutil.Accent,
		Style: style.S().GridColumn(style.Span(2)),
	},
	{
		ID:    "grid-tall",
		Title: "Sidebar (row span 2)",
		Body:  "Occupies two grid rows.",
		Color: demoutil.Slate,
		Style: style.S().GridRow(style.Span(2)),
	},
	{
		ID:    "grid-c1",
		Title: "Metric A",
		Body:  "1fr cell",
		Color: demoutil.Ocean,
		Style: style.S(),
	},
	{
		ID:    "grid-c2",
		Title: "Metric B",
		Body:  "1fr cell",
		Color: demoutil.Amber,
		Style: style.S(),
	},
	{
		ID:    "grid-c3",
		Title: "Footer (span 3)",
		Body:  "Full-width summary track.",
		Color: demoutil.Slate,
		Style: style.S().GridColumn(style.Span(3)),
	},
}

var tableHeaders = []string{"Group", "Package", "Pipeline", "Status"}

type tableCell struct {
	ID   string
	Text string
}

type tableRow struct {
	Key       string
	Group     string
	GroupID   string
	GroupSpan int
	Cells     []tableCell
}

var tableRows = []tableRow{
	{
		Key:       "gfx",
		Group:     "Release",
		GroupID:   "cell-release",
		GroupSpan: 2,
		Cells: []tableCell{
			{"cell-gfx", "gfx"},
			{"cell-gpu", "Metal / Vulkan / D3D11 / WebGL2"},
			{"cell-st1", "Active"},
		},
	},
	{
		Key: "term",
		Cells: []tableCell{
			{"cell-term", "term"},
			{"cell-tty", "UV / WASM cell grid"},
			{"cell-st2", "Active"},
		},
	},
	{
		Key:   "core",
		Group: "Core",
		Cells: []tableCell{
			{"cell-layout", "internal/layout"},
			{"cell-ng", "Flex + Grid + Table + Inline"},
			{"cell-st3", "Port-neutral"},
		},
	},
}

var responsiveCards = []responsiveCardProps{
	{
		ID:     "resp-card-1",
		Title:  "Adaptive direction",
		Detail: "Workspace switches column -> row at 760px.",
		Accent: demoutil.Accent,
	},
	{
		ID:     "resp-card-2",
		Title:  "Responsive grid",
		Detail: "Tracks scale 1 -> 2 -> 3 columns with width.",
		Accent: demoutil.Ocean,
	},
	{
		ID:     "resp-card-3",
		Title:  "Color scheme",
		Detail: "Surface and borders follow prefers-color-scheme.",
		Accent: demoutil.Amber,
	},
}

var (
	tableLine           = demoutil.Border
	darkTableLine       = style.Hex("#334155")
	translucentLine     = style.RGBA(15, 23, 42, 64)
	darkTranslucentLine = style.RGBA(148, 163, 184, 72)
)

func tableBorders(theme string) (outer, head, cell style.Style) {
	switch theme {
	case "translucent":
		line := tableBorder(1, translucentLine, darkTranslucentLine)

		return line, line, line
	case "mixed":
		accent := tableBorder(2, demoutil.Accent, demoutil.Sky)

		return accent, accent, tableBorder(1, tableLine, darkTableLine)
	default:
		line := tableBorder(1, tableLine, darkTableLine)

		return line, line, line
	}
}

func tableBorder(width float32, light, dark style.Color) style.Style {
	return style.S().
		Border(style.BorderAll(width, light)).
		Media(style.Q().Dark(), style.S().Border(style.BorderAll(width, dark)))
}

func scrollbarFor(palette string, mode style.ScrollbarMode) style.Scrollbar {
	switch palette {
	case "minimal":
		return style.Scrollbar{
			Mode:             style.Some(mode),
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
		return style.Scrollbar{
			Mode:             style.Some(mode),
			Width:            style.Some(float32(12)),
			Radius:           style.Some(float32(6)),
			Inset:            style.Some(float32(2)),
			TrackColor:       style.Some(style.Hex("#fef3c7")),
			TrackBorderColor: style.Some(style.Hex("#fcd34d")),
			ThumbColor:       style.Some(demoutil.Amber),
			ThumbHoverColor:  style.Some(style.Hex("#b45309")),
			ThumbActiveColor: style.Some(style.Hex("#78350f")),
		}
	default:
		return style.Scrollbar{Mode: style.Some(mode)}
	}
}

func breakpointFor(width float32) string {
	switch {
	case width >= 1040:
		return "Wide (>= 1040px)"
	case width >= 760:
		return "Medium (760–1039px)"
	default:
		return "Compact (< 760px)"
	}
}

func main() {
	preview.Run("Layout engine", 960, 680, App())
}
