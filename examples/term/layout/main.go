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

// App is the portable Kitex root component for the unified layout showcase.
var App = kx.FC("LayoutShowcase", func(_ kx.NoProps) kx.Node {
	activeTab, setActiveTab := kx.UseState(0)
	demoutil.UseTabKeys(len(tabs), setActiveTab)

	return demoutil.Showcase(demoutil.ShowcaseProps{
		IDPrefix:  "layout",
		Title:     "Layout Algorithms & Responsive Showcase",
		Subtitle:  "Flex · Grid · Table · List · Scrollbars · @media",
		Badge:     "KITE / LAYOUT",
		Tabs:      tabs,
		ActiveTab: activeTab(),
		OnTab:     setActiveTab,
	},
		kx.If(activeTab() == 0, func() kx.Node {
			return FlexTab()
		}),
		kx.If(activeTab() == 1, func() kx.Node {
			return GridTab()
		}),
		kx.If(activeTab() == 2, func() kx.Node {
			return TableTab()
		}),
		kx.If(activeTab() == 3, func() kx.Node {
			return ListTab()
		}),
		kx.If(activeTab() == 4, func() kx.Node {
			return ScrollbarsTab()
		}),
		kx.If(activeTab() == 5, func() kx.Node {
			return ResponsiveTab()
		}),
	)
})

// FlexTabStyle holds the styles of FlexTab.
type FlexTabStyle struct {
	Panel st.Style
}

var flexTabStyle = FlexTabStyle{
	Panel: demoutil.PanelStyle.Gap(1, 0),
}

// FlexTab demonstrates flex distribution, direction, grow, wrap and order.
var FlexTab = kx.FC("FlexTab", func(kx.NoProps) kx.Node {
	s := flexTabStyle

	return term.Box(term.BoxProps{ID: "tab-panel-flex", Style: s.Panel},
		DistributionCard(),
		WrapOrderCard(),
	)
})

// DistributionCardStyle holds the styles of DistributionCard.
type DistributionCardStyle struct {
	Toolbar    st.Style
	Label      st.Style
	Dist       st.Style
	DistColumn st.Style
	DistRow    st.Style
	Row        st.Style
}

var distributionCardStyle = DistributionCardStyle{
	Toolbar: flushToolbarStyle,
	Label:   demoutil.LabelStyle,
	Dist: stageBoxStyle.
		Display(st.DisplayFlex).
		Gap(0, 1),
	DistColumn: st.S().Height(st.Cells(5)).AlignItems(st.AlignStart),
	DistRow:    st.S().Height(st.Cells(1)).AlignItems(st.AlignCenter),
	Row: stageBoxStyle.
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Gap(0, 1),
}

// DistributionCard picks flex justification and direction, and shows flex-grow.
var DistributionCard = kx.FC("DistributionCard", func(kx.NoProps) kx.Node {
	s := distributionCardStyle
	justify, setJustify := kx.UseState(st.JustifyBetween)
	dir, setDir := kx.UseState(st.FlexRow)

	distStyle := s.Dist.FlexDirection(dir()).JustifyContent(justify())
	if dir() == st.FlexColumn {
		distStyle = distStyle.Merge(s.DistColumn)
	} else {
		distStyle = distStyle.Merge(s.DistRow)
	}

	return demoutil.SectionCard(
		"flex-card-dist",
		"Distribution, Direction & Grow",
		"FLEXBOX",
		term.Box.Style(s.Toolbar,
			term.Span.Style(s.Label,
				kx.Text("Justify:"),
			),
			kx.Map(justifyChoices, func(c choice[st.Justify], _ int) kx.Node {
				return Chip.Props(ChipProps{
					Key:    c.ID,
					ID:     c.ID,
					Label:  c.Label,
					Active: justify() == c.Value,
					OnPress: func() {
						setJustify(c.Value)
					},
				})
			}),
			term.Span.Style(s.Label,
				kx.Text("Dir:"),
			),
			kx.Map(directionChoices, func(c choice[st.FlexDirection], _ int) kx.Node {
				return Chip.Props(ChipProps{
					Key:    c.ID,
					ID:     c.ID,
					Label:  c.Label,
					Active: dir() == c.Value,
					OnPress: func() {
						setDir(c.Value)
					},
				})
			}),
		),
		term.Box(term.BoxProps{ID: "flex-dist-stage", Style: distStyle},
			Tile.Props(TileProps{Label: "Alpha", Bg: tileTeal, Fg: demoutil.White}),
			Tile.Props(TileProps{Label: "Beta", Bg: tileOcean, Fg: demoutil.White}),
			Tile.Props(TileProps{Label: "Gamma", Bg: tileAmber, Fg: demoutil.White}),
		),
		term.Box(term.BoxProps{ID: "flex-grow-stage", Style: s.Row},
			kx.Map(growTiles, func(g growTile, _ int) kx.Node {
				return Tile.Props(TileProps{
					Label: g.Label,
					Bg:    g.Bg,
					Fg:    demoutil.White,
					Style: st.S().Flex(g.Grow, 1, st.Cells(0)),
				})
			}),
		),
	)
})

// WrapOrderCardStyle holds the styles of WrapOrderCard.
type WrapOrderCardStyle struct {
	Toolbar  st.Style
	Row      st.Style
	Wrap     st.Style
	NoWrap   st.Style
	WrapItem st.Style
	Ordered  st.Style
}

var wrapOrderCardStyle = WrapOrderCardStyle{
	Toolbar: flushToolbarStyle,
	Row: stageBoxStyle.
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		Gap(0, 1),
	Wrap: stageBoxStyle.
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		FlexWrap(st.FlexWrapOn).
		Gap(0, 1),
	NoWrap: stageBoxStyle.
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		FlexWrap(st.FlexNoWrap).
		Gap(0, 1).
		OverflowX(st.OverflowAuto).
		ScrollbarX(true),
	WrapItem: st.S().
		Width(st.Cells(13)).
		Padding(0, 1).
		Border(st.RoundedBorder(), demoutil.Line).
		Background(demoutil.CardBg),
	Ordered: st.S().Flex(1),
}

// WrapOrderCard toggles flex wrapping and flips the explicit order of items.
var WrapOrderCard = kx.FC("WrapOrderCard", func(kx.NoProps) kx.Node {
	s := wrapOrderCardStyle
	wrapOn, setWrapOn := kx.UseState(true)
	flipOrder, setFlipOrder := kx.UseState(false)

	wrapStyle := s.NoWrap
	if wrapOn() {
		wrapStyle = s.Wrap
	}

	orders := [3]int{3, 1, 2}
	if flipOrder() {
		orders = [3]int{1, 3, 2}
	}

	wrapNormally := func() {
		setWrapOn(true)
	}

	wrapNever := func() {
		setWrapOn(false)
	}

	flip := func() {
		setFlipOrder(!flipOrder())
	}

	return demoutil.SectionCard(
		"flex-card-wrap",
		"Wrapping & Explicit Order",
		"WRAP · ORDER",
		term.Box.Style(s.Toolbar,
			Chip.Props(ChipProps{
				ID:      "flex-wrap-on",
				Label:   "Wrap",
				Active:  wrapOn(),
				OnPress: wrapNormally,
			}),
			Chip.Props(ChipProps{
				ID:      "flex-wrap-off",
				Label:   "No wrap",
				Active:  !wrapOn(),
				OnPress: wrapNever,
			}),
			Chip.Props(ChipProps{
				ID:      "flex-order-flip",
				Label:   "Flip Order",
				Active:  flipOrder(),
				OnPress: flip,
			}),
		),
		term.Box(term.BoxProps{ID: "flex-wrap-stage", Style: wrapStyle},
			kx.Map(indexes(8), func(i int, _ int) kx.Node {
				return term.Box(term.BoxProps{
					Key:   fmt.Sprintf("wrap-item-%d", i),
					Style: s.WrapItem,
				},
					kx.Textf("Item %d", i+1),
				)
			}),
		),
		term.Box(term.BoxProps{ID: "flex-order-stage", Style: s.Row},
			kx.Map(orderTiles, func(t orderTile, i int) kx.Node {
				return Tile.Props(TileProps{
					Label: fmt.Sprintf("DOM #%d (order %d)", i+1, orders[i]),
					Bg:    t.Bg,
					Fg:    demoutil.White,
					Style: s.Ordered.Order(orders[i]),
				})
			}),
		),
	)
})

// GridTabStyle holds the styles of GridTab.
type GridTabStyle struct {
	Panel st.Style
	Hint  st.Style
}

var gridTabStyle = GridTabStyle{
	Panel: demoutil.PanelStyle,
	Hint:  flushHintStyle,
}

// GridTab demonstrates grid spans, explicit coordinates and a holy-grail layout.
var GridTab = kx.FC("GridTab", func(kx.NoProps) kx.Node {
	s := gridTabStyle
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

	return term.Box(term.BoxProps{ID: "tab-panel-grid", Style: s.Panel},
		demoutil.SectionCard(
			"grid-card",
			"2D Tracks, Spans & Explicit Coordinates",
			fmt.Sprintf("PRESET %d/3", preset()+1),
			term.Box.Style(s.Hint,
				kx.Text("Click chips or press [n] next / [p] prev preset."),
			),
			GridToolbar.Props(GridToolbarProps{
				Preset:   preset(),
				Cols:     cols(),
				Gap:      gap(),
				OnPreset: setPreset,
				OnCols:   setCols,
				OnGap:    setGap,
			}),
			GridStage.Props(GridStageProps{Preset: preset(), Cols: cols(), Gap: gap()}),
		),
	)
})

// GridToolbarStyle holds the styles of GridToolbar.
type GridToolbarStyle struct {
	Bar   st.Style
	Label st.Style
}

var gridToolbarStyle = GridToolbarStyle{
	Bar:   flushToolbarStyle,
	Label: demoutil.LabelStyle,
}

// GridToolbarProps configures GridToolbar.
type GridToolbarProps struct {
	Preset   int
	Cols     int
	Gap      int
	OnPreset func(preset int)
	OnCols   func(cols int)
	OnGap    func(gap int)
}

// GridToolbar picks a grid preset and, for the first one, columns and gap.
var GridToolbar = kx.FC("GridToolbar", func(p GridToolbarProps) kx.Node {
	s := gridToolbarStyle

	return term.Box.Style(s.Bar,
		term.Span.Style(s.Label,
			kx.Text("Preset:"),
		),
		kx.Map(gridPresets, func(c choice[int], _ int) kx.Node {
			return Chip.Props(ChipProps{
				Key:    c.ID,
				ID:     c.ID,
				Label:  c.Label,
				Active: p.Preset == c.Value,
				OnPress: func() {
					p.OnPreset(c.Value)
				},
			})
		}),
		kx.If(p.Preset == 0, func() kx.Node {
			return kx.Fragment(
				term.Span.Style(s.Label,
					kx.Text("Cols:"),
				),
				kx.Map(gridColumnChoices, func(c choice[int], _ int) kx.Node {
					return Chip.Props(ChipProps{
						Key:    c.ID,
						ID:     c.ID,
						Label:  c.Label,
						Active: p.Cols == c.Value,
						OnPress: func() {
							p.OnCols(c.Value)
						},
					})
				}),
				term.Span.Style(s.Label,
					kx.Text("Gap:"),
				),
				kx.Map(gridGapChoices, func(c choice[int], _ int) kx.Node {
					return Chip.Props(ChipProps{
						Key:    c.ID,
						ID:     c.ID,
						Label:  c.Label,
						Active: p.Gap == c.Value,
						OnPress: func() {
							p.OnGap(c.Value)
						},
					})
				}),
			)
		}),
	)
})

// GridStageStyle holds the styles of GridStage.
type GridStageStyle struct {
	Spanning st.Style
	Coords   st.Style
	Grail    st.Style
}

var gridStageStyle = GridStageStyle{
	Spanning: demoutil.StageStyle.Display(st.DisplayGrid),
	Coords: demoutil.StageStyle.
		Display(st.DisplayGrid).
		GridTemplateColumns(st.Repeat(3, st.Fr(1))...).
		GridTemplateRows(st.Repeat(3, st.Cells(4))...).
		GridColumnGap(1).
		GridRowGap(1),
	Grail: demoutil.StageStyle.
		Display(st.DisplayGrid).
		GridTemplateColumns(st.Cells(14), st.Fr(1), st.Cells(12)).
		GridTemplateRows(st.Cells(4), st.Cells(7), st.Cells(4)).
		GridColumnGap(1).
		GridRowGap(1),
}

// GridStageProps configures GridStage.
type GridStageProps struct {
	Preset int
	Cols   int
	Gap    int
}

// GridStage hosts the cards of the selected grid preset in one grid container.
var GridStage = kx.FC("GridStage", func(p GridStageProps) kx.Node {
	s := gridStageStyle

	stage := s.Spanning.
		GridTemplateColumns(st.Repeat(p.Cols, st.Fr(1))...).
		GridColumnGap(p.Gap).
		GridRowGap(p.Gap)
	switch p.Preset {
	case 1:
		stage = s.Coords
	case 2:
		stage = s.Grail
	}

	return term.Box(term.BoxProps{ID: "grid-stage", Style: stage},
		kx.If(p.Preset == 0, func() kx.Node {
			return SpanningCards.Props(SpanningCardsProps{Cols: p.Cols})
		}),
		kx.If(p.Preset == 1, func() kx.Node {
			return CoordsCards()
		}),
		kx.If(p.Preset == 2, func() kx.Node {
			return GrailCards()
		}),
	)
})

// SpanningCardsProps configures SpanningCards.
type SpanningCardsProps struct {
	Cols int
}

// SpanningCards lays cards out with column and row spans.
var SpanningCards = kx.FC("SpanningCards", func(p SpanningCardsProps) kx.Node {
	heroSpan := min(2, p.Cols)
	hero := st.S().GridColumn(st.Span(heroSpan))
	tall := st.S().GridRow(st.Span(2))
	foot := st.S().GridColumn(st.Span(p.Cols))

	return kx.Fragment(
		GridCard.Props(GridCardProps{
			Key:   "grid-hero",
			ID:    "grid-hero",
			Title: fmt.Sprintf("Hero (col span %d)", heroSpan),
			Body:  "Fractional tracks + spans",
			Bg:    tileTeal,
			Style: hero,
		}),
		GridCard.Props(GridCardProps{
			Key:   "grid-tall",
			ID:    "grid-tall",
			Title: "Sidebar (row span 2)",
			Body:  "Occupies 2 rows",
			Bg:    tilePurple,
			Style: tall,
		}),
		GridCard.Props(GridCardProps{
			Key:   "grid-m1",
			ID:    "grid-m1",
			Title: "Metric A",
			Body:  "1fr cell",
			Bg:    tileOcean,
		}),
		GridCard.Props(GridCardProps{
			Key:   "grid-m2",
			ID:    "grid-m2",
			Title: "Metric B",
			Body:  "1fr cell",
			Bg:    tileAmber,
		}),
		GridCard.Props(GridCardProps{
			Key:   "grid-foot",
			ID:    "grid-foot",
			Title: fmt.Sprintf("Footer (span %d)", p.Cols),
			Body:  "Full-width summary track",
			Bg:    tileSlate,
			Style: foot,
		}),
	)
})

// CoordsCards places cards on explicit grid coordinates.
var CoordsCards = kx.FC("CoordsCards", func(kx.NoProps) kx.Node {
	return kx.Fragment(
		kx.Map(coordCards, func(c coordCard, _ int) kx.Node {
			return GridCard.Props(GridCardProps{
				Key:   c.ID,
				ID:    c.ID,
				Title: fmt.Sprintf("(%d,%d)", c.Line, c.Line),
				Body:  fmt.Sprintf("GridColumn(%d) · Row(%d)", c.Line, c.Line),
				Bg:    c.Bg,
				Style: st.S().
					GridColumn(st.GridLine(c.Line)).
					GridRow(st.GridLine(c.Line)),
			})
		}),
	)
})

// GrailCardsStyle holds the styles of GrailCards.
type GrailCardsStyle struct {
	Span st.Style
}

var grailCardsStyle = GrailCardsStyle{
	Span: st.S().GridColumn(st.Span(3)),
}

// GrailCards renders the holy-grail layout with spanning header and footer.
var GrailCards = kx.FC("GrailCards", func(kx.NoProps) kx.Node {
	s := grailCardsStyle

	return kx.Fragment(
		GridCard.Props(GridCardProps{
			Key:   "grid-grail-head",
			ID:    "grid-grail-head",
			Title: "HEADER",
			Body:  "GridColumn(Span(3))",
			Bg:    tileSlate,
			Style: s.Span,
		}),
		GridCard.Props(GridCardProps{
			Key:   "grid-grail-nav",
			ID:    "grid-grail-nav",
			Title: "NAV",
			Body:  "14 cols",
			Bg:    tileTeal,
		}),
		GridCard.Props(GridCardProps{
			Key:   "grid-grail-main",
			ID:    "grid-grail-main",
			Title: "CONTENT",
			Body:  "1fr flexible track",
			Bg:    tileOcean,
		}),
		GridCard.Props(GridCardProps{
			Key:   "grid-grail-aside",
			ID:    "grid-grail-aside",
			Title: "ASIDE",
			Body:  "12 cols",
			Bg:    tilePurple,
		}),
		GridCard.Props(GridCardProps{
			Key:   "grid-grail-foot",
			ID:    "grid-grail-foot",
			Title: "FOOTER",
			Body:  "GridColumn(Span(3))",
			Bg:    tileSlate,
			Style: s.Span,
		}),
	)
})

// GridCardStyle holds the styles of GridCard.
type GridCardStyle struct {
	Box   st.Style
	Title st.Style
	Body  st.Style
}

var gridCardStyle = GridCardStyle{
	Box: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Pct(100)).
		Height(st.Pct(100)).
		Padding(0, 1).
		Border(st.RoundedBorder(), demoutil.Line).
		Foreground(demoutil.White),
	Title: st.S().Bold(true),
	Body:  st.S().Foreground(demoutil.Muted),
}

// GridCardProps configures GridCard.
type GridCardProps struct {
	Key   string
	ID    string
	Title string
	Body  string
	Bg    color.Color
	Style st.Style
}

// GridCard is a bordered, tinted cell with a title and a description.
var GridCard = kx.FC("GridCard", func(p GridCardProps) kx.Node {
	s := gridCardStyle

	return term.Box(term.BoxProps{
		ID:    p.ID,
		Style: s.Box.Background(p.Bg).Merge(p.Style),
	},
		term.Span.Style(s.Title,
			kx.Text(p.Title),
		),
		term.Span.Style(s.Body,
			kx.Text(p.Body),
		),
	)
})

// TableTabStyle holds the styles of TableTab.
type TableTabStyle struct {
	Panel   st.Style
	Toolbar st.Style
	Label   st.Style
	Hint    st.Style
	Stage   st.Style
}

var tableTabStyle = TableTabStyle{
	Panel:   demoutil.PanelStyle,
	Toolbar: flushToolbarStyle,
	Label:   demoutil.LabelStyle,
	Hint:    flushHintStyle,
	Stage:   demoutil.StageStyle,
}

// TableTab demonstrates border collapse, border kinds and cell spanning.
var TableTab = kx.FC("TableTab", func(kx.NoProps) kx.Node {
	s := tableTabStyle
	collapse, setCollapse := kx.UseState(st.BorderCollapse)
	borderKind, setBorderKind := kx.UseState("single")
	clip, setClip := kx.UseState(st.BackgroundClipBorderBox)

	return term.Box(term.BoxProps{ID: "tab-panel-table", Style: s.Panel},
		demoutil.SectionCard(
			"table-card",
			"Table Border Collapse & Cell Spanning",
			"THEAD · TBODY · TFOOT",
			term.Box.Style(s.Toolbar,
				term.Span.Style(s.Label,
					kx.Text("Mode:"),
				),
				kx.Map(collapseChoices, func(c choice[st.BorderCollapseMode], _ int) kx.Node {
					return Chip.Props(ChipProps{
						Key:    c.ID,
						ID:     c.ID,
						Label:  c.Label,
						Active: collapse() == c.Value,
						OnPress: func() {
							setCollapse(c.Value)
						},
					})
				}),
				term.Span.Style(s.Label,
					kx.Text("Border:"),
				),
				kx.Map(borderChoices, func(c choice[string], _ int) kx.Node {
					return Chip.Props(ChipProps{
						Key:    c.ID,
						ID:     c.ID,
						Label:  c.Label,
						Active: borderKind() == c.Value,
						OnPress: func() {
							setBorderKind(c.Value)
						},
					})
				}),
				term.Span.Style(s.Label,
					kx.Text("Clip:"),
				),
				kx.Map(clipChoices, func(c choice[st.BackgroundClip], _ int) kx.Node {
					return Chip.Props(ChipProps{
						Key:    c.ID,
						ID:     c.ID,
						Label:  c.Label,
						Active: clip() == c.Value,
						OnPress: func() {
							setClip(c.Value)
						},
					})
				}),
			),
			term.Box.Style(s.Hint,
				kx.Text("BorderCollapse merges touching row and cell borders into "+
					"shared Unicode junctions."),
			),
			term.Box.Style(s.Stage,
				GroupedTable.Props(GroupedTableProps{
					BorderKind: borderKind(),
					Collapse:   collapse(),
					Clip:       clip(),
				}),
			),
		),
	)
})

// GroupedTableStyle holds the styles of GroupedTable.
type GroupedTableStyle struct {
	Table st.Style
	Head  st.Style
	Cell  st.Style
	Group st.Style
	Foot  st.Style
}

func newGroupedTableStyle(brd st.Border, collapse st.BorderCollapseMode) GroupedTableStyle {
	cell := st.S().
		Padding(0, 1).
		Background(demoutil.CardBg).
		Border(brd.Color(demoutil.Line))

	return GroupedTableStyle{
		Table: st.S().
			Width(st.Pct(100)).
			BorderCollapse(collapse).
			Border(brd.Color(demoutil.Accent)),
		Head: st.S().
			Padding(0, 1).
			Background(tableHead).
			Foreground(demoutil.Cyan).
			Bold(true).
			Border(brd.Color(demoutil.Line)),
		Cell: cell,
		Group: cell.
			Background(tableAlt).
			Foreground(demoutil.Mint).
			Bold(true),
		Foot: st.S().
			Padding(0, 1).
			Background(tableAlt).
			Foreground(demoutil.Muted).
			Border(brd.Color(demoutil.Line)),
	}
}

// GroupedTableProps configures GroupedTable.
type GroupedTableProps struct {
	BorderKind string
	Collapse   st.BorderCollapseMode
	// Clip selects the background area of each header cell.
	Clip st.BackgroundClip
}

// GroupedTable is a table with a header, row-spanning groups and a footer.
var GroupedTable = kx.FC("GroupedTable", func(p GroupedTableProps) kx.Node {
	s := newGroupedTableStyle(borderFor(p.BorderKind), p.Collapse)
	head := s.Head.BackgroundClip(p.Clip)

	return term.Table(term.TableProps{ID: "layout-table", Style: s.Table},
		term.THead(term.THeadProps{},
			term.TR(term.TRProps{},
				kx.Map(tableHeads, func(label string, _ int) kx.Node {
					return term.TH(term.THProps{Key: label, Style: head},
						kx.Text(label),
					)
				}),
			),
		),
		term.TBody(term.TBodyProps{},
			kx.Map(tableRows, func(r tableRowSpec, _ int) kx.Node {
				return term.TR(term.TRProps{Key: r.ID},
					kx.If(r.Group.Text != "", func() kx.Node {
						return term.TD(term.TDProps{
							ID:      r.Group.ID,
							RowSpan: r.GroupRows,
							Style:   s.Group,
						},
							kx.Text(r.Group.Text),
						)
					}),
					kx.Map(r.Cells, func(c tableCell, _ int) kx.Node {
						return term.TD(term.TDProps{Key: c.ID, ID: c.ID, Style: s.Cell},
							kx.Text(c.Text),
						)
					}),
				)
			}),
		),
		term.TFoot(term.TFootProps{},
			term.TR(term.TRProps{},
				term.TD(term.TDProps{ColSpan: 4, Style: s.Foot},
					kx.Text("Grouped table with RowSpan=2 and ColSpan=4 footer."),
				),
			),
		),
	)
})

// ListTabStyle holds the styles of ListTab.
type ListTabStyle struct {
	Panel st.Style
	Stage st.Style
}

var listTabStyle = ListTabStyle{
	Panel: demoutil.PanelStyle,
	Stage: demoutil.StageStyle,
}

// ListTab demonstrates list markers, dynamic items and nested lists.
var ListTab = kx.FC("ListTab", func(kx.NoProps) kx.Node {
	s := listTabStyle
	marker, setMarker := kx.UseState(st.ListStyleDisc)
	count, setCount := kx.UseState(3)

	addItem := func() {
		if count() < len(listEntries) {
			setCount(count() + 1)
		}
	}

	removeItem := func() {
		if count() > 1 {
			setCount(count() - 1)
		}
	}

	return term.Box(term.BoxProps{ID: "tab-panel-list", Style: s.Panel},
		demoutil.SectionCard(
			"layout-list-card",
			"Virtual List Markers & Nested Lists",
			"UL · OL · LI",
			ListToolbar.Props(ListToolbarProps{
				Marker:   marker(),
				OnMarker: setMarker,
				OnAdd:    addItem,
				OnRemove: removeItem,
			}),
			term.Box(term.BoxProps{ID: "list-stage", Style: s.Stage},
				DynamicList.Props(DynamicListProps{Marker: marker(), Count: count()}),
				NestedLists(),
			),
		),
	)
})

// ListToolbarStyle holds the styles of ListToolbar.
type ListToolbarStyle struct {
	Bar   st.Style
	Label st.Style
}

var listToolbarStyle = ListToolbarStyle{
	Bar:   flushToolbarStyle,
	Label: demoutil.LabelStyle,
}

// ListToolbarProps configures ListToolbar.
type ListToolbarProps struct {
	Marker   st.ListStyleType
	OnMarker func(marker st.ListStyleType)
	OnAdd    func()
	OnRemove func()
}

// ListToolbar picks the list marker and adds or removes items.
var ListToolbar = kx.FC("ListToolbar", func(p ListToolbarProps) kx.Node {
	s := listToolbarStyle

	return term.Box.Style(s.Bar,
		term.Span.Style(s.Label,
			kx.Text("Marker:"),
		),
		kx.Map(markerChoices, func(c choice[st.ListStyleType], _ int) kx.Node {
			return Chip.Props(ChipProps{
				Key:    c.ID,
				ID:     c.ID,
				Label:  c.Label,
				Active: p.Marker == c.Value,
				OnPress: func() {
					p.OnMarker(c.Value)
				},
			})
		}),
		term.Span.Style(s.Label,
			kx.Text("Items:"),
		),
		Chip.Props(ChipProps{
			ID:      "list-add",
			Label:   "+ Add",
			OnPress: p.OnAdd,
		}),
		Chip.Props(ChipProps{
			ID:      "list-remove",
			Label:   "- Remove",
			OnPress: p.OnRemove,
		}),
	)
})

// DynamicListStyle holds the styles of DynamicList.
type DynamicListStyle struct {
	Heading st.Style
}

var dynamicListStyle = DynamicListStyle{
	Heading: st.S().Foreground(demoutil.Cyan).Bold(true),
}

// DynamicListProps configures DynamicList.
type DynamicListProps struct {
	Marker st.ListStyleType
	Count  int
}

// DynamicList shows the first Count entries with the chosen marker.
var DynamicList = kx.FC("DynamicList", func(p DynamicListProps) kx.Node {
	s := dynamicListStyle

	return kx.Fragment(
		term.Span.Style(s.Heading,
			kx.Textf("Dynamic List (%d items)", p.Count),
		),
		term.UL(term.ULProps{
			ID:    "list-primary",
			Style: st.S().ListStyleType(p.Marker),
		},
			kx.Map(listEntries[:p.Count], func(entry string, i int) kx.Node {
				return term.LI(term.LIProps{Key: fmt.Sprintf("li-%d", i)},
					kx.Text(entry),
				)
			}),
		),
	)
})

// NestedListsStyle holds the styles of NestedLists.
type NestedListsStyle struct {
	Heading st.Style
}

var nestedListsStyle = NestedListsStyle{
	Heading: st.S().Foreground(demoutil.Cyan).Bold(true).Margin(1, 0, 0, 0),
}

// NestedLists shows an ordered list nested inside an unordered list.
var NestedLists = kx.FC("NestedLists", func(kx.NoProps) kx.Node {
	s := nestedListsStyle

	return kx.Fragment(
		term.Span.Style(s.Heading,
			kx.Text("Nested Lists (OL inside UL)"),
		),
		term.UL(term.ULProps{},
			term.LI(term.LIProps{},
				kx.Text("Parent item with nested ordered steps:"),
				term.OL(term.OLProps{},
					term.LI(term.LIProps{},
						kx.Text("Nested Step A"),
					),
					term.LI(term.LIProps{},
						kx.Text("Nested Step B"),
					),
				),
			),
			term.LI(term.LIProps{},
				kx.Text("Trailing sibling item"),
			),
		),
	)
})

// ScrollbarsTabStyle holds the styles of ScrollbarsTab.
type ScrollbarsTabStyle struct {
	Panel   st.Style
	Toolbar st.Style
	Label   st.Style
	Hint    st.Style
	Box     st.Style
}

var scrollbarsTabStyle = ScrollbarsTabStyle{
	Panel:   demoutil.PanelStyle.Gap(1, 0),
	Toolbar: flushToolbarStyle,
	Label:   demoutil.LabelStyle,
	Hint:    flushHintStyle,
	Box: st.S().
		Padding(0, 1).
		Background(demoutil.StageBg).
		Border(st.RoundedBorder(), demoutil.Line),
}

// ScrollbarsTab demonstrates overflow scrolling with themed scrollbars.
var ScrollbarsTab = kx.FC("ScrollbarsTab", func(kx.NoProps) kx.Node {
	s := scrollbarsTabStyle
	themeID, setThemeID := kx.UseState("default")

	theme := scrollbarThemeFor(themeID())
	box := s.Box.
		ScrollbarColor(theme.Thumb, theme.Track).
		ScrollbarThumbHover(theme.Hover).
		ScrollbarThumbActive(theme.Active)

	return term.Box(term.BoxProps{ID: "tab-panel-scrollbars", Style: s.Panel},
		demoutil.SectionCard(
			"scroll-card",
			"Overflow & Interactive Scrollbars",
			"OVERFLOWAUTO",
			term.Box.Style(s.Toolbar,
				term.Span.Style(s.Label,
					kx.Text("Palette:"),
				),
				kx.Map(scrollbarThemes, func(t scrollbarTheme, _ int) kx.Node {
					return Chip.Props(ChipProps{
						Key:    "sb-" + t.ID,
						ID:     "sb-" + t.ID,
						Label:  t.Label,
						Active: themeID() == t.ID,
						OnPress: func() {
							setThemeID(t.ID)
						},
					})
				}),
			),
			term.Box.Style(s.Hint,
				kx.Text("Scrollbars reserve a 1-cell gutter flush inside the border-box "+
					"and support thumb drag + track paging."),
			),
			VerticalScroll.Props(ScrollBoxProps{Box: box}),
		),
		demoutil.SectionCard(
			"scroll-both-card",
			"Two-Axis Scrolling with Corner Clearance",
			"X + Y SCROLLBARS",
			TwoAxisScroll.Props(ScrollBoxProps{Box: box}),
		),
	)
})

// ScrollBoxProps configures VerticalScroll and TwoAxisScroll.
type ScrollBoxProps struct {
	Box st.Style
}

// VerticalScrollStyle holds the styles of VerticalScroll.
type VerticalScrollStyle struct {
	Viewport st.Style
	Row      st.Style
	Note     st.Style
}

var verticalScrollStyle = VerticalScrollStyle{
	Viewport: st.S().
		Width(st.Pct(100)).
		Height(st.Cells(9)).
		OverflowY(st.OverflowAuto).
		OverflowX(st.OverflowHidden).
		ScrollbarY(true),
	Row: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		JustifyContent(st.JustifyBetween).
		Width(st.Pct(100)).
		Padding(0, 1).
		Background(demoutil.CardBg),
	Note: st.S().Foreground(demoutil.Muted),
}

// VerticalScroll is a vertically scrolling list with a styled scrollbar.
var VerticalScroll = kx.FC("VerticalScroll", func(p ScrollBoxProps) kx.Node {
	s := verticalScrollStyle

	return term.Box(term.BoxProps{
		ID:    "scroll-box",
		Style: p.Box.Merge(s.Viewport),
	},
		kx.Map(indexes(16), func(i int, _ int) kx.Node {
			return term.Box(term.BoxProps{
				Key:   fmt.Sprintf("sb-row-%d", i),
				Style: s.Row,
			},
				kx.Textf("Scrollable entry #%02d", i+1),
				term.Span.Style(s.Note,
					kx.Text("drag thumb or click track"),
				),
			)
		}),
	)
})

// TwoAxisScrollStyle holds the styles of TwoAxisScroll.
type TwoAxisScrollStyle struct {
	Viewport st.Style
	Row      st.Style
}

var twoAxisScrollStyle = TwoAxisScrollStyle{
	Viewport: st.S().
		Width(st.Pct(100)).
		Height(st.Cells(8)).
		OverflowX(st.OverflowScroll).
		OverflowY(st.OverflowScroll).
		ScrollbarX(true).
		ScrollbarY(true),
	Row: st.S().
		Width(st.Cells(240)).
		Padding(0, 1).
		WhiteSpace(st.WhiteSpaceNoWrap).
		Background(demoutil.CardBg),
}

// TwoAxisScroll is a wide canvas that scrolls on both axes.
var TwoAxisScroll = kx.FC("TwoAxisScroll", func(p ScrollBoxProps) kx.Node {
	s := twoAxisScrollStyle

	return term.Box(term.BoxProps{
		ID:    "scroll-both",
		Style: p.Box.Merge(s.Viewport),
	},
		kx.Map(indexes(14), func(i int, _ int) kx.Node {
			return term.Box(term.BoxProps{
				Key:   fmt.Sprintf("wide-row-%d", i),
				ID:    fmt.Sprintf("wide-row-%d", i),
				Style: s.Row,
			},
				kx.Textf("Wide canvas line %02d — drag the horizontal or vertical "+
					"scrollbar thumb, or click any track to page across this "+
					"240-column surface.", i+1),
			)
		}),
	)
})

// ResponsiveTabStyle holds the styles of ResponsiveTab.
type ResponsiveTabStyle struct {
	Panel st.Style
	Hint  st.Style
	Stage st.Style
	Grow  st.Style
}

var responsiveTabStyle = ResponsiveTabStyle{
	Panel: demoutil.PanelStyle,
	Hint:  flushHintStyle,
	Stage: demoutil.StageStyle.
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Gap(1, 1).
		Border(st.RoundedBorder(), demoutil.Accent).
		Media(
			st.Q().MinWidth(80),
			st.S().FlexDirection(st.FlexRow).Border(st.RoundedBorder(), demoutil.Mint),
		),
	Grow: st.S().Flex(1),
}

// ResponsiveTab demonstrates @media breakpoints and viewport hooks.
var ResponsiveTab = kx.FC("ResponsiveTab", func(kx.NoProps) kx.Node {
	s := responsiveTabStyle
	viewport := term.UseViewportSize()
	_, setTitle := term.UseTitle("Kite Layout Showcase")
	windowFocused := term.UseWindowFocus()

	kx.UseEffect(func() {
		setTitle(fmt.Sprintf("Kite Layout: %dx%d",
			int(viewport.Width), int(viewport.Height)))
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

	return term.Box(term.BoxProps{ID: "tab-panel-responsive", Style: s.Panel},
		demoutil.SectionCard(
			"resp-card",
			"Responsive @media Breakpoints & Viewport Hooks",
			"@MEDIA >= 80",
			term.Box.Style(s.Hint,
				kx.Text("Resize the terminal across 80 columns to switch layout "+
					"direction and border accent."),
			),
			term.Box(term.BoxProps{ID: "resp-media-stage", Style: s.Stage},
				Tile.Props(TileProps{
					Label: fmt.Sprintf("Breakpoint: %s", modeLabel),
					Bg:    tileSlate,
					Fg:    modeColor,
					Style: s.Grow,
				}),
				Tile.Props(TileProps{
					Label: fmt.Sprintf("Viewport: %dx%d",
						int(viewport.Width), int(viewport.Height)),
					Bg:    tileOcean,
					Fg:    demoutil.White,
					Style: s.Grow,
				}),
				Tile.Props(TileProps{
					Label: fmt.Sprintf("Window: %s", focusText),
					Bg:    tileTeal,
					Fg:    demoutil.White,
					Style: s.Grow,
				}),
			),
		),
	)
})

// ChipStyle holds the styles of Chip.
type ChipStyle struct {
	Btn    st.Style
	Active st.Style
}

var chipStyle = ChipStyle{
	Btn:    demoutil.BtnStyle,
	Active: demoutil.BtnActiveStyle,
}

// ChipProps configures Chip.
type ChipProps struct {
	Key     string
	ID      string
	Label   string
	Active  bool
	OnPress func()
}

// Chip is a toggle-style button used in showcase toolbars.
var Chip = kx.FC("Chip", func(p ChipProps) kx.Node {
	s := chipStyle

	style := s.Btn
	if p.Active {
		style = s.Active
	}

	return term.Button(term.ButtonProps{
		Key:     p.ID,
		ID:      p.ID,
		Style:   style,
		OnPress: p.OnPress,
	},
		kx.Text(p.Label),
	)
})

// TileStyle holds the styles of Tile.
type TileStyle struct {
	Box st.Style
}

var tileStyle = TileStyle{
	Box: st.S().Padding(0, 1).Bold(true),
}

// TileProps configures Tile.
type TileProps struct {
	Label string
	Bg    color.Color
	Fg    color.Color
	Style st.Style
}

// Tile is a colored label box that callers can restyle.
var Tile = kx.FC("Tile", func(p TileProps) kx.Node {
	s := tileStyle

	return term.Box.Style(
		s.Box.Background(p.Bg).Foreground(p.Fg).Merge(p.Style),
		kx.Text(p.Label),
	)
})

type growTile struct {
	Label string
	Bg    color.Color
	Grow  int
}

var growTiles = []growTile{
	{"grow 1", tileTeal, 1},
	{"grow 2", tileOcean, 2},
	{"grow 1", tileAmber, 1},
}

type orderTile struct {
	Bg color.Color
}

var orderTiles = []orderTile{
	{tileSlate},
	{tileTeal},
	{tileOcean},
}

type choice[T any] struct {
	ID    string
	Label string
	Value T
}

var tabs = []demoutil.TabSpec{
	{ID: "flex", Label: "1: Flex"},
	{ID: "grid", Label: "2: Grid"},
	{ID: "table", Label: "3: Table"},
	{ID: "list", Label: "4: List"},
	{ID: "scrollbars", Label: "5: Scrollbars"},
	{ID: "responsive", Label: "6: Responsive"},
}

var justifyChoices = []choice[st.Justify]{
	{"flex-justify-start", "Start", st.JustifyStart},
	{"flex-justify-center", "Center", st.JustifyCenter},
	{"flex-justify-between", "Between", st.JustifyBetween},
	{"flex-justify-evenly", "Evenly", st.JustifyEvenly},
}

var directionChoices = []choice[st.FlexDirection]{
	{"flex-dir-row", "Row", st.FlexRow},
	{"flex-dir-col", "Col", st.FlexColumn},
	{"flex-dir-rev", "RowRev", st.FlexRowReverse},
}

var gridPresets = []choice[int]{
	{"grid-preset-0", "Spanning", 0},
	{"grid-preset-1", "Coords", 1},
	{"grid-preset-2", "Grail", 2},
}

var gridColumnChoices = []choice[int]{
	{"grid-cols-2", "2", 2},
	{"grid-cols-3", "3", 3},
}

var gridGapChoices = []choice[int]{
	{"grid-gap-0", "0", 0},
	{"grid-gap-1", "1", 1},
	{"grid-gap-2", "2", 2},
}

type coordCard struct {
	ID   string
	Line int
	Bg   color.Color
}

var coordCards = []coordCard{
	{"grid-c11", 1, tileTeal},
	{"grid-c22", 2, tileOcean},
	{"grid-c33", 3, tileAmber},
}

var collapseChoices = []choice[st.BorderCollapseMode]{
	{"table-collapse", "Collapse", st.BorderCollapse},
	{"table-separate", "Separate", st.BorderSeparate},
}

var borderChoices = []choice[string]{
	{"table-border-single", "Single", "single"},
	{"table-border-rounded", "Rounded", "rounded"},
	{"table-border-double", "Double", "double"},
}

var clipChoices = []choice[st.BackgroundClip]{
	{"table-clip-border", "Border", st.BackgroundClipBorderBox},
	{"table-clip-padding", "Padding", st.BackgroundClipPaddingBox},
	{"table-clip-content", "Content", st.BackgroundClipContentBox},
}

var tableHeads = []string{"Group", "Port", "Pipeline", "Status"}

type tableCell struct {
	ID   string
	Text string
}

type tableRowSpec struct {
	ID        string
	Group     tableCell
	GroupRows int
	Cells     []tableCell
}

var tableRows = []tableRowSpec{
	{
		ID:        "release-gfx",
		Group:     tableCell{ID: "cell-release", Text: "Release"},
		GroupRows: 2,
		Cells: []tableCell{
			{"cell-gfx", "gfx"},
			{"cell-gpu", "Metal / Vulkan / D3D11 / WebGL2"},
			{"cell-st1", "Active"},
		},
	},
	{
		ID: "release-term",
		Cells: []tableCell{
			{"cell-term", "term"},
			{"cell-tty", "UV / WASM cell grid"},
			{"cell-st2", "Active"},
		},
	},
	{
		ID:    "core",
		Group: tableCell{Text: "Core"},
		Cells: []tableCell{
			{"cell-layout", "internal/layout"},
			{"cell-ng", "Flex + Grid + Table + Inline"},
			{"cell-st3", "Port-neutral"},
		},
	},
}

var markerChoices = []choice[st.ListStyleType]{
	{"list-disc", "Disc •", st.ListStyleDisc},
	{"list-circle", "Circle ◦", st.ListStyleCircle},
	{"list-square", "Square ▪", st.ListStyleSquare},
	{"list-decimal", "Decimal 1.", st.ListStyleDecimal},
	{"list-none", "None", st.ListStyleNone},
}

var listEntries = []string{
	"Initialize layout context and metrics",
	"Resolve inherited markers across list items " +
		"(with wrapping support across narrow terminals)",
	"Synthesize virtual marker fragments without phantom DOM nodes",
	"Run line breaking and fragment placement",
	"Paint borders and scrollbars",
	"Present final cell grid",
}

type scrollbarTheme struct {
	ID     string
	Label  string
	Thumb  color.Color
	Track  color.Color
	Hover  color.Color
	Active color.Color
}

var scrollbarThemes = []scrollbarTheme{
	{
		ID:     "default",
		Label:  "Accent",
		Thumb:  demoutil.Accent,
		Track:  st.RGB(36, 44, 62),
		Hover:  demoutil.Cyan,
		Active: demoutil.Amber,
	},
	{
		ID:     "amber",
		Label:  "Amber",
		Thumb:  demoutil.Amber,
		Track:  st.RGB(58, 44, 24),
		Hover:  st.RGB(255, 215, 130),
		Active: demoutil.White,
	},
	{
		ID:     "mint",
		Label:  "Mint",
		Thumb:  demoutil.Mint,
		Track:  st.RGB(24, 52, 46),
		Hover:  demoutil.Cyan,
		Active: demoutil.White,
	},
}

func scrollbarThemeFor(id string) scrollbarTheme {
	for _, t := range scrollbarThemes {
		if t.ID == id {
			return t
		}
	}

	return scrollbarThemes[0]
}

func borderFor(kind string) st.Border {
	switch kind {
	case "rounded":
		return st.RoundedBorder()
	case "double":
		return st.DoubleBorder()
	default:
		return st.SingleBorder()
	}
}

func indexes(n int) []int {
	out := make([]int, n)
	for i := range out {
		out[i] = i
	}

	return out
}

var (
	tileTeal   = st.RGB(22, 86, 94)
	tileOcean  = st.RGB(28, 72, 114)
	tileAmber  = st.RGB(134, 86, 20)
	tileSlate  = st.RGB(48, 58, 82)
	tilePurple = st.RGB(72, 50, 112)
	tableHead  = st.RGB(34, 46, 68)
	tableAlt   = st.RGB(24, 30, 44)
)

var stageBoxStyle = st.S().
	Width(st.Pct(100)).
	Padding(0, 1).
	Background(demoutil.StageBg)

var flushToolbarStyle = demoutil.ToolbarStyle.Margin(0, 0, 0, 0)

var flushHintStyle = demoutil.HintStyle.Margin(0, 0, 0, 0)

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
