//go:build js && wasm

package main

import (
	"fmt"
	"time"

	"github.com/masterkeysrd/kite"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/style"
)

type serviceEntry struct {
	name   string
	health string
	baseMS int
}

var (
	tableStyle = style.S().
			Width(style.Percent(100)).
			Margin(1, 0, 0, 0)

	tableHeaderCellStyle = style.S().
				Border(style.SingleBorder().Color(colorBorder)).
				Background(colorSurfaceBg).
				Foreground(colorMuted).
				Bold(true).
				Padding(0, 1)

	tableCellStyle = style.S().
			Border(style.SingleBorder().Color(colorBorder)).
			Background(colorCardBg).
			Foreground(colorText).
			Padding(0, 1)
)

func buildServiceRow(svc serviceEntry, latency *element.TextElement) *element.TableRowElement {
	statusLabel := "● " + svc.health
	statusColor := colorSuccess
	if svc.health != "Healthy" {
		statusLabel = "▲ " + svc.health
		statusColor = colorWarn
	}

	statusStyle := tableCellStyle.Foreground(statusColor).Bold(true)

	return element.TR(
		element.TD(svc.name).Style(tableCellStyle),
		element.TD(statusLabel).Style(statusStyle),
		element.TD(latency).Style(tableCellStyle),
	)
}

func buildTableView(app *kite.Engine) *element.BoxElement {
	services := []serviceEntry{
		{name: "Gateway", health: "Healthy", baseMS: 12},
		{name: "Worker", health: "Degraded", baseMS: 88},
		{name: "Cache", health: "Healthy", baseMS: 4},
	}

	header := element.THead(
		element.TR(
			element.TD("SERVICE").Style(tableHeaderCellStyle),
			element.TD("STATUS").Style(tableHeaderCellStyle),
			element.TD("LATENCY").Style(tableHeaderCellStyle),
		),
	)

	body := element.TBody()
	rows := make([]*element.TableRowElement, len(services))
	latencies := make([]*element.TextElement, len(services))

	for i, svc := range services {
		latency := element.Text(fmt.Sprintf("%d ms", svc.baseMS))
		row := buildServiceRow(svc, latency)
		body.AppendChild(row)
		rows[i] = row
		latencies[i] = latency
	}

	filterLabels := []string{"All", "Healthy", "Degraded"}
	buttons := make([]*element.ButtonElement, len(filterLabels))
	activeFilter := "All"

	applyFilter := func(selected string) {
		activeFilter = selected

		for i, label := range filterLabels {
			if label == activeFilter {
				buttons[i].SetStyle(activeButtonStyle)
			} else {
				buttons[i].SetStyle(buttonStyle)
			}
		}

		for child := body.FirstChild(); child != nil; child = body.FirstChild() {
			body.RemoveChild(child)
		}

		for i, row := range rows {
			if activeFilter == "All" || services[i].health == activeFilter {
				body.AppendChild(row)
			}
		}

		app.RequestFrame()
	}

	toolbarItems := make([]any, 0, len(filterLabels))
	for i, label := range filterLabels {
		target := label
		btn := element.Button(target).OnPress(func() {
			applyFilter(target)
		})
		buttons[i] = btn
		toolbarItems = append(toolbarItems, btn)
	}
	applyFilter("All")

	sample := 0
	timer := app.SetInterval(func() {
		sample++
		for i, latency := range latencies {
			ms := services[i].baseMS + (sample+i)%5
			latency.SetData(fmt.Sprintf("%d ms", ms))
		}
		app.RequestFrame()
	}, 2*time.Second)
	app.OnStop(timer.Stop)

	return element.Box(
		element.Box("SERVICE HEALTH  ·  LIVE").Style(sectionLabelStyle),
		element.Box(toolbarItems...).Style(buttonRowStyle),
		element.Table(header, body).Style(tableStyle),
	).Style(demoContainerStyle)
}
