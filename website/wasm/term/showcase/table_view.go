package showcase

import (
	"fmt"
	"sync"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/website/wasm/term/demo"
)

func init() {
	demo.Register(demo.Spec{
		Name:    "table",
		Element: ServiceTable,
	})
}

type serviceEntry struct {
	name   string
	health string
	baseMS int
}

var tableStyles = func() struct {
	table       style.Style
	header      style.Style
	headerRight style.Style
	cell        style.Style
	latency     style.Style
	summary     style.Style
} {
	border := style.SingleBorder().Color(demo.Default.Colors.Border)
	header := style.S().
		Border(border).
		Foreground(demo.Default.Colors.Accent).
		Bold(true).
		Padding(0, 1)
	cell := style.S().
		Border(border).
		Foreground(demo.Default.Colors.Text).
		Padding(0, 1)

	return struct {
		table       style.Style
		header      style.Style
		headerRight style.Style
		cell        style.Style
		latency     style.Style
		summary     style.Style
	}{
		table: style.S().
			Width(style.Percent(100)).
			BorderCollapse(style.BorderCollapse).
			Margin(1, 0, 0, 0),
		header:      header,
		headerRight: header.TextAlign(style.TextAlignRight),
		cell:        cell,
		latency:     cell.TextAlign(style.TextAlignRight),
		summary: demo.Default.MutedText.
			Margin(1, 0, 0, 0),
	}
}()

func ServiceRow(
	svc serviceEntry,
	latency *element.TextElement,
) *element.TableRowElement {
	statusLabel := "● " + svc.health
	statusColor := demo.Default.Colors.Success
	if svc.health != "Healthy" {
		statusLabel = "▲ " + svc.health
		statusColor = demo.Default.Colors.Warn
	}

	statusStyle := tableStyles.cell.Foreground(statusColor).Bold(true)

	return element.TR(
		element.TD(svc.name).Style(tableStyles.cell),
		element.TD(statusLabel).Style(statusStyle),
		element.TD(latency).Style(tableStyles.latency),
	)
}

func ServiceTable() dom.Element {
	services := []serviceEntry{
		{name: "Gateway", health: "Healthy", baseMS: 12},
		{name: "Worker", health: "Degraded", baseMS: 88},
		{name: "Cache", health: "Healthy", baseMS: 4},
	}

	header := element.THead(
		element.TR(
			element.TD("SERVICE").Style(tableStyles.header.Width(style.Cells(13))),
			element.TD("STATUS").Style(tableStyles.header.Width(style.Cells(15))),
			element.TD("LATENCY").Style(tableStyles.headerRight),
		),
	)

	body := element.TBody()
	rows := make([]*element.TableRowElement, len(services))
	latencies := make([]*element.TextElement, len(services))
	currentMS := make([]int, len(services))

	for i, svc := range services {
		currentMS[i] = svc.baseMS
		latency := element.Text(fmt.Sprintf("%d ms", svc.baseMS))
		row := ServiceRow(svc, latency)
		body.AppendChild(row)
		rows[i] = row
		latencies[i] = latency
	}

	summary := element.Text("")
	filterLabels := []string{"All", "Healthy", "Degraded"}
	buttons := make([]*element.ButtonElement, len(filterLabels))
	activeFilter := "All"

	updateSummary := func() {
		shown := 0
		healthy := 0
		totalMS := 0
		for i, svc := range services {
			if activeFilter != "All" && svc.health != activeFilter {
				continue
			}
			shown++
			if svc.health == "Healthy" {
				healthy++
			}
			totalMS += currentMS[i]
		}
		avgMS := 0
		if shown > 0 {
			avgMS = totalMS / shown
		}
		noun := "services"
		if shown == 1 {
			noun = "service"
		}
		summary.SetData(fmt.Sprintf(
			"%d %s · %d healthy · avg %d ms",
			shown, noun, healthy, avgMS,
		))
	}

	root := element.Box().Style(demo.Default.Container)

	applyFilter := func(selected string) {
		activeFilter = selected

		for i, label := range filterLabels {
			if label == activeFilter {
				buttons[i].SetStyle(demo.Default.ActiveButton)
			} else {
				buttons[i].SetStyle(demo.Default.Button)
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

		updateSummary()
		if doc := root.OwnerDocument(); doc != nil {
			if term := term.TerminalFrom(doc); term != nil {
				if win := term.Window(); win != nil {
					win.RequestFrame()
				}
			}
		}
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

	root.AppendChild(element.Box("SERVICE HEALTH  ·  LIVE").Style(demo.Default.SectionLabel))
	root.AppendChild(element.Box(toolbarItems...).Style(demo.Default.ButtonRow))
	root.AppendChild(element.Table(header, body).Style(tableStyles.table))
	root.AppendChild(element.Box(summary).Style(tableStyles.summary))

	var (
		mu     sync.Mutex
		ticker *time.Ticker
		stopCh chan struct{}
		sample int
	)

	stopTicker := func() {
		mu.Lock()
		if ticker != nil {
			ticker.Stop()
			ticker = nil
		}
		if stopCh != nil {
			close(stopCh)
			stopCh = nil
		}
		mu.Unlock()
	}

	var closeOnce sync.Once
	root.OnConnect(func() {
		stopTicker()

		doc := root.OwnerDocument()
		if doc == nil {
			return
		}
		term := term.TerminalFrom(doc)
		if term == nil {
			return
		}
		sched := term.Scheduler()
		win := term.Window()

		mu.Lock()
		t := time.NewTicker(2 * time.Second)
		ch := make(chan struct{})
		ticker = t
		stopCh = ch
		mu.Unlock()

		closeOnce.Do(func() {
			term.OnClose(stopTicker)
		})

		go func() {
			for {
				select {
				case <-ch:
					return
				case <-t.C:
					tick := func() {
						if !root.IsConnected() {
							return
						}
						sample++
						for i, latency := range latencies {
							ms := services[i].baseMS + (sample+i)%5
							currentMS[i] = ms
							latency.SetData(fmt.Sprintf("%d ms", ms))
						}
						updateSummary()
						if win != nil {
							win.RequestFrame()
						}
					}
					if sched != nil {
						sched.QueueMacrotask(tick)
					} else {
						tick()
					}
				}
			}
		}()
	})
	root.OnDisconnect(stopTicker)

	return root
}
