package main

import (
	"fmt"
	"image"
	"image/color"

	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/kitex"
)

// DashboardStyle holds the styles of App.
type DashboardStyle struct {
	Page style.Style
}

var dashboardStyle = DashboardStyle{
	Page: demoutil.PageStyle,
}

// App is a telemetry dashboard with a header, metrics and a station list.
var App = kitex.FC("Observatory", func(kitex.NoProps) kitex.Node {
	s := dashboardStyle

	return gfx.View.Style(s.Page,
		DashboardHeader(),
		MetricsGrid(),
		StationList(),
	)
})

// DashboardHeaderStyle holds the styles of DashboardHeader.
type DashboardHeaderStyle struct {
	Header, Badge, Eyebrow, Title style.Style
}

var dashboardHeaderStyle = DashboardHeaderStyle{
	Header: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		ColumnGap(12),

	Badge: style.S().
		Width(style.Px(42)).
		Height(style.Px(42)).
		Border(style.BorderRounded(1, demoutil.Line, 10)).
		Media(demoutil.DarkQuery, style.S().
			Border(style.BorderRounded(1, demoutil.DarkLine, 10))),

	Eyebrow: demoutil.EyebrowStyle,

	Title: style.S().
		FontSize(26).
		FontWeight(style.FontWeightBold),
}

// DashboardHeader shows the station badge and the page title.
var DashboardHeader = kitex.FC("DashboardHeader", func(kitex.NoProps) kitex.Node {
	s := dashboardHeaderStyle

	return gfx.View.Style(s.Header,
		gfx.Image(gfx.ImageProps{
			Source:          badge,
			AccessibleLabel: "Station badge",
			Style:           s.Badge,
		}),
		gfx.View(gfx.ViewProps{},
			gfx.View.Style(s.Eyebrow,
				kitex.Text("TELEMETRY   /   LIVE NETWORK"),
			),
			gfx.View.Style(s.Title,
				kitex.Text("Station overview"),
			),
		),
	)
})

// MetricsGridStyle holds the styles of MetricsGrid.
type MetricsGridStyle struct {
	Grid style.Style
}

var metricsGridStyle = MetricsGridStyle{
	Grid: style.S().
		Display(style.DisplayGrid).
		GridTemplateColumns(style.Fr(1), style.Fr(1), style.Fr(1)).
		GridColumnGap(12).
		Margin(16, 0),
}

// MetricsGrid lays the headline metrics out in three columns.
var MetricsGrid = kitex.FC("MetricsGrid", func(kitex.NoProps) kitex.Node {
	s := metricsGridStyle

	return gfx.View.Style(s.Grid,
		MetricCard.Props(MetricCardProps{
			Label: "Stations online", Value: "08 / 08",
		}),
		MetricCard.Props(MetricCardProps{
			Label: "Mean latency", Value: "24 ms",
		}),
		MetricCard.Props(MetricCardProps{
			Label: "Signal quality", Value: "99.8%",
		}),
	)
})

// MetricCardStyle holds the styles of MetricCard.
type MetricCardStyle struct {
	Label, Value style.Style
}

var metricCardStyle = MetricCardStyle{
	Label: style.S().
		FontSize(13).
		FontWeight(style.FontWeightMedium),

	Value: style.S().
		FontFamily("monospace").
		FontSize(24),
}

// MetricCardProps configures a MetricCard.
type MetricCardProps struct {
	Label string
	Value string
}

// MetricCard shows one labelled metric inside a card.
var MetricCard = kitex.FC("MetricCard", func(p MetricCardProps) kitex.Node {
	s := metricCardStyle

	return Card(
		gfx.View.Style(s.Label,
			kitex.Text(p.Label),
		),
		gfx.Text.Style(s.Value,
			kitex.Text(p.Value),
		),
	)
})

// StationListStyle holds the styles of StationList.
type StationListStyle struct {
	Title, List, Row style.Style
}

var stationListStyle = StationListStyle{
	Title: style.S().
		FontSize(18).
		FontWeight(style.FontWeightBold),

	List: style.S().
		Height(style.Px(112)).
		OverflowY(style.OverflowAuto).
		OverflowX(style.OverflowHidden).
		ScrollbarY(true),

	Row: style.S().Padding(6, 5),
}

// StationList lists the reporting stations in a scrolling card.
var StationList = kitex.FC("StationList", func(kitex.NoProps) kitex.Node {
	s := stationListStyle

	return Card(
		gfx.View.Style(s.Title,
			kitex.Text("Reporting stations"),
		),
		gfx.View(gfx.ViewProps{ID: "stations", Style: s.List},
			kitex.Map(stationNames, func(name string, i int) kitex.Node {
				return gfx.View(gfx.ViewProps{Key: name, Style: s.Row},
					kitex.Text(fmt.Sprintf("%02d   /   %s", i+1, name)),
				)
			}),
		),
	)
})

// CardStyle holds the styles of Card.
type CardStyle struct {
	Card style.Style
}

var cardStyle = CardStyle{
	Card: demoutil.PanelCardStyle.Padding(20),
}

// Card wraps its children in a padded panel.
var Card = kitex.FCC("Card", func(_ kitex.NoProps, children ...kitex.Node) kitex.Node {
	s := cardStyle

	return gfx.View.Style(s.Card,
		children...,
	)
})

var stationNames = []string{
	"Juniper Ridge",
	"Cedar Basin",
	"North Crossing",
	"Glacier Lake",
	"Fern Hollow",
	"East Fork",
	"Slate Valley",
	"Silver Creek",
}

var badge = makeBadge()

func makeBadge() image.Image {
	const scale = 4
	const size = 42 * scale
	badge := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			distance := max(y+x+1-size, x-y-8*scale)
			coverage := min(1, max(0, float32(distance)+0.5))

			blend := func(base, accent float32) uint8 {
				return uint8(base + (accent-base)*coverage + 0.5)
			}

			badge.SetNRGBA(x, y, color.NRGBA{
				R: blend(2, 99),
				G: blend(132+float32(y)/(scale*2), 102),
				B: blend(199, 241),
				A: 255,
			})
		}
	}
	return badge
}

func main() {
	preview.Run("Station overview", 640, 420, App())
}
