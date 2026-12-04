package main

import (
	"fmt"
	"image"
	"image/color"

	"github.com/masterkeysrd/kite/desktop"
	"github.com/masterkeysrd/kite/desktop/style"
	"github.com/masterkeysrd/kite/examples/desktop/internal/preview"
	"github.com/masterkeysrd/kite/kitex"
)

type Styles struct {
	Page         style.Style
	Header       style.Style
	Badge        style.Style
	Eyebrow      style.Style
	Title        style.Style
	Card         style.Style
	MetricGrid   style.Style
	MetricLabel  style.Style
	MetricValue  style.Style
	StationTitle style.Style
	StationList  style.Style
	StationRow   style.Style
}

var styles = Styles{
	Page: style.S().
		Width(style.Percent(100)).
		Height(style.Percent(100)).
		Padding(style.EdgesAll(28)).
		Background(style.Hex("#edf3f5")),

	Header: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		Gap(style.Gap{Column: 12}),

	Badge: style.S().
		Width(style.Px(42)).
		Height(style.Px(42)).
		Border(style.BorderRounded(1, style.Hex("#c9d9df"), 10)),

	Eyebrow: style.S().
		FontSize(12).
		FontWeight(style.FontWeightBold),

	Title: style.S().
		FontSize(26).
		FontWeight(style.FontWeightBold),

	Card: style.S().
		Padding(style.EdgesAll(20)).
		Background(style.Hex("#ffffff")).
		Border(style.BorderRounded(1, style.Hex("#c9d9df"), 14)).
		BoxShadow(style.BoxShadow{
			OffsetY: 5,
			Blur:    14,
			Color:   style.RGBA(23, 52, 64, 36),
		}),

	MetricGrid: style.S().
		Display(style.DisplayGrid).
		GridTemplateColumns([]style.GridTrackSize{
			style.Fr(1), style.Fr(1), style.Fr(1),
		}).
		GridGap(style.Gap{Column: 12}).
		Margin(style.EdgesTRBL(16, 0, 16, 0)),

	MetricLabel: style.S().
		FontSize(13).
		FontWeight(style.FontWeightMedium),

	MetricValue: style.S().
		FontFamily("monospace").
		FontSize(24),

	StationTitle: style.S().
		FontSize(18).
		FontWeight(style.FontWeightBold),

	StationList: style.S().
		Height(style.Px(112)).
		ScrollbarY(true),

	StationRow: style.S().
		Padding(style.EdgesXY(5, 6)),
}

var App = kitex.FC("Observatory", func(kitex.NoProps) kitex.Node {
	return desktop.View(desktop.ViewProps{Style: styles.Page},
		DashboardHeader(),
		MetricsGrid(),
		StationList(),
	)
})

var DashboardHeader = kitex.FC("DashboardHeader", func(kitex.NoProps) kitex.Node {
	return desktop.View(desktop.ViewProps{Style: styles.Header},
		desktop.Image(desktop.ImageProps{
			Source:          badge,
			AccessibleLabel: "Station badge",
			Style:           styles.Badge,
		}),
		desktop.View(desktop.ViewProps{},
			desktop.View(desktop.ViewProps{Style: styles.Eyebrow},
				kitex.Text("TELEMETRY   /   LIVE NETWORK"),
			),
			desktop.View(desktop.ViewProps{Style: styles.Title},
				kitex.Text("Station overview"),
			),
		),
	)
})

var MetricsGrid = kitex.FC("MetricsGrid", func(kitex.NoProps) kitex.Node {
	return desktop.View(desktop.ViewProps{Style: styles.MetricGrid},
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

type MetricCardProps struct {
	Label string
	Value string
}

var MetricCard = kitex.FC("MetricCard", func(p MetricCardProps) kitex.Node {
	return Card(
		desktop.View(desktop.ViewProps{Style: styles.MetricLabel},
			kitex.Text(p.Label),
		),
		desktop.Text(desktop.TextProps{Style: styles.MetricValue},
			kitex.Text(p.Value),
		),
	)
})

var StationList = kitex.FC("StationList", func(kitex.NoProps) kitex.Node {
	names := []string{
		"Juniper Ridge",
		"Cedar Basin",
		"North Crossing",
		"Glacier Lake",
		"Fern Hollow",
		"East Fork",
		"Slate Valley",
		"Silver Creek",
	}
	entries := make([]kitex.Node, 0, len(names))
	for i, name := range names {
		line := fmt.Sprintf("%02d   /   %s", i+1, name)
		entries = append(entries, desktop.View(desktop.ViewProps{
			Key:   name,
			Style: styles.StationRow,
		}, kitex.Text(line)))
	}

	return Card(
		desktop.View(desktop.ViewProps{Style: styles.StationTitle},
			kitex.Text("Reporting stations"),
		),
		desktop.ScrollView(desktop.ScrollViewProps{
			ID:    "stations",
			Style: styles.StationList,
		}, entries...),
	)
})

var Card = kitex.FCC("Card", func(_ kitex.NoProps, children ...kitex.Node) kitex.Node {
	return desktop.View(desktop.ViewProps{Style: styles.Card}, children...)
})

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
				R: blend(20, 241),
				G: blend(100+float32(y)/scale, 174),
				B: blend(125, 88),
				A: 255,
			})
		}
	}
	return badge
}

func main() {
	preview.Run("Station overview", 640, 420, App())
}
