package lessons

import (
	"fmt"
	"strconv"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
)

var (
	serviceTableAccent = style.Hex("#7fe0d0")
	serviceTableMuted  = style.Hex("#adc3ca")
	serviceTableFocus  = style.S().Border(style.BorderRounded(1, style.Hex("#ffd28c"), 6))
	serviceTableButton = style.S().Padding(style.EdgesXY(10, 5)).
				Border(style.BorderRounded(1, style.Hex("#49636c"), 6)).Focus(&serviceTableFocus)
	serviceTablePage = style.S().Display(style.DisplayFlex).FlexDirection(style.FlexColumn).
				Gap(style.Gap{Row: 8}).Padding(style.EdgesXY(24, 20)).
				Width(style.Percent(100)).Height(style.Percent(100)).
				Background(style.Hex("#14242b")).Color(style.Hex("#edf9f8")).FontSize(14)
	serviceTableStripe = style.S().Display(style.DisplayFlex).AlignItems(style.AlignCenter).
				Padding(style.EdgesXY(10, 5)).Background(style.Hex("#20363f"))
)

func serviceTableRow(name, health, latency any, ink style.Style, header bool) *element.ViewElement {
	role := "cell"
	if header {
		role = "columnheader"
	}
	return element.View(
		element.View(name).WithRole(role).Style(style.S().Width(style.Percent(42))),
		element.View(health).WithRole(role).Style(ink.Width(style.Percent(32))),
		element.View(latency).WithRole(role).Style(style.S().Width(style.Percent(26)).TextAlign(style.TextAlignRight)),
	).WithRole("row").Style(serviceTableStripe)
}

func serviceTable() dom.Element {
	services := []struct{ id, name, health string }{
		{"gateway", "Gateway", "Healthy"},
		{"worker", "Worker", "Degraded"},
		{"cache", "Cache", "Healthy"},
	}
	samples := [][3]int{{12, 88, 4}, {16, 96, 7}, {11, 82, 5}}
	sample := 0
	activeFilter := "All"

	header := serviceTableRow("Service", "Status", "Latency", style.S(), true)
	header.SetStyle(serviceTableStripe.Background(style.Hex("#294650")).FontWeight(style.FontWeightBold))
	body := element.View().WithRole("rowgroup")
	rows := make([]*element.ViewElement, len(services))
	latencies := make([]dom.TextNode, len(services))
	for i, svc := range services {
		color := serviceTableAccent
		if svc.health == "Degraded" {
			color = style.Hex("#ffca8c")
		}
		latency := element.View(fmt.Sprintf("%d ms", samples[0][i])).WithID("service-latency-" + svc.id)
		latencies[i] = latency.FirstChild().(dom.TextNode)
		rows[i] = serviceTableRow(svc.name, svc.health, latency, style.S().Color(color), false).
			WithID("service-row-" + svc.id)
		body.AddChild(rows[i])
	}

	summary := element.View("").WithID("service-summary").WithRole("status").Style(style.S().Color(serviceTableMuted))
	summaryText := summary.FirstChild().(dom.TextNode)

	//snippet:start gfx-rendering
	updateRows := func() {
		shown, total := 0, 0
		for i, svc := range services {
			visible := activeFilter == "All" || activeFilter == svc.health
			rows[i].SetHidden(!visible)
			if visible {
				shown++
				total += samples[sample][i]
			}
		}
		summaryText.SetData(fmt.Sprintf("Sample %d  ·  Showing %d of %d  ·  Avg %d ms",
			sample+1, shown, len(services), total/max(1, shown)))
	}

	refreshSample := func() {
		sample = (sample + 1) % len(samples)
		for i, latency := range latencies {
			latency.SetData(fmt.Sprintf("%d ms", samples[sample][i]))
		}
		updateRows()
	}
	//snippet:end

	toolbarStyle := style.S().
		Display(style.DisplayFlex).
		FlexWrap(style.FlexWrapOn).
		Gap(style.Gap{Column: 7, Row: 6})
	toolbar := element.View().Style(toolbarStyle)
	filters := []struct{ id, label string }{{"all", "All"}, {"healthy", "Healthy"}, {"degraded", "Degraded"}}
	buttons := make([]*element.ButtonElement, len(filters))
	applyFilter := func(label string) {
		activeFilter = label
		for i, filter := range filters {
			selected := filter.label == label
			buttonStyle := serviceTableButton
			if selected {
				buttonStyle = buttonStyle.Background(serviceTableAccent).Color(style.Hex("#14242b"))
			}
			buttons[i].SetStyle(buttonStyle)
			buttons[i].SetAttribute("aria-pressed", strconv.FormatBool(selected))
		}
		updateRows()
	}
	for i, filter := range filters {
		buttons[i] = element.Button(filter.label).WithID("service-filter-" + filter.id).
			OnClick(func(*event.MouseEvent) { applyFilter(filter.label) })
		toolbar.AddChild(buttons[i])
	}

	refresh := element.Button("Refresh sample").WithID("service-refresh").Style(serviceTableButton).
		OnClick(func(*event.MouseEvent) { refreshSample() })
	toolbar.AddChild(refresh)
	applyFilter("All")

	return element.View(
		element.View("OPS DESK  /  LOCAL SAMPLES").Style(style.S().Color(serviceTableAccent).FontSize(12).FontWeight(style.FontWeightBold)),
		element.View("Service health").Style(style.S().FontSize(25).FontWeight(style.FontWeightBold)),
		toolbar,
		element.View(element.View(header).WithRole("rowgroup"), body).WithRole("table").WithAccessibleLabel("Service health"),
		summary,
	).Style(serviceTablePage)
}
