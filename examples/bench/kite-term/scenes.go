package main

import (
	"math"
	"strconv"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/examples/bench/frames"
	"github.com/masterkeysrd/kite/term/element"
	"github.com/masterkeysrd/kite/term/style"
)

const (
	scrollRowsPerSecond = 60
	meterColumns        = 25
	meterTrackWidth     = 4
	meterFillWidth      = 2
	meterTrackHeight    = 7
	meterMinHeight      = 1
	meterCycle          = 2400 * time.Millisecond
	meterStride         = 17
	readingBase         = 1200
	readingSpread       = 800
	watchEvery          = 11
	panelWidth          = 40
)

var (
	colorBackground = style.Hex("#0d1721")
	colorForeground = style.Hex("#e1eef5")
	colorCard       = style.Hex("#182a38")
	colorStripe     = style.Hex("#12212e")
	colorNominal    = style.Hex("#6ce5b8")
	colorWatch      = style.Hex("#ffce80")
)

type sceneStyles struct {
	Viewport style.Style
	Card     style.Style
	Heading  style.Style
	Status   style.Style
}

var sceneStyle = sceneStyles{
	Viewport: style.S().
		Display(style.DisplayBlock).
		Width(style.Pct(100)).
		Height(style.Pct(100)).
		OverflowX(style.OverflowHidden).
		OverflowY(style.OverflowHidden).
		Background(colorBackground).
		Foreground(colorForeground),
	Card: style.S().
		Background(colorCard).
		Padding(1, 2),
	Heading: style.S().
		Display(style.DisplayBlock).
		Bold(true).
		MarginBottom(1),
	Status: style.S().
		Display(style.DisplayBlock).
		Foreground(colorNominal),
}

type listStyles struct {
	Row     style.Style
	Stripe  style.Style
	Label   style.Style
	Nominal style.Style
	Watch   style.Style
}

var listStyle = listStyles{
	Row: style.S().
		Display(style.DisplayFlex).
		Height(style.Cells(1)).
		Padding(0, 2),
	Stripe: style.S().
		Display(style.DisplayFlex).
		Height(style.Cells(1)).
		Padding(0, 2).
		Background(colorStripe),
	Label: style.S().
		Display(style.DisplayBlock).
		Flex(1).
		Bold(true),
	Nominal: style.S().
		Display(style.DisplayBlock).
		Width(style.Cells(24)).
		TextAlign(style.TextAlignRight).
		Foreground(colorNominal),
	Watch: style.S().
		Display(style.DisplayBlock).
		Width(style.Cells(24)).
		TextAlign(style.TextAlignRight).
		Foreground(colorWatch),
}

type meterStyles struct {
	Rows  style.Style
	Row   style.Style
	Track style.Style
	Fill  style.Style
}

var meterStyle = meterStyles{
	Rows: style.S().
		Display(style.DisplayBlock),
	Row: style.S().
		Display(style.DisplayFlex).
		Height(style.Cells(meterTrackHeight)),
	Track: style.S().
		Display(style.DisplayFlex).
		AlignItems(style.AlignEnd).
		JustifyContent(style.JustifyCenter).
		Width(style.Cells(meterTrackWidth)).
		Height(style.Cells(meterTrackHeight)).
		Background(colorBackground),
	Fill: style.S().
		Width(style.Cells(meterFillWidth)).
		Background(colorNominal),
}

func newScene(scenario string) (dom.Element, func(time.Duration)) {
	switch scenario {
	case "startup":
		return startupScene(), nil
	case "idle", "resize":
		return listScene(frames.Rows), nil
	case "scroll":
		list := listScene(frames.Rows)
		return list, scrollTick(list)
	case "animate":
		return animationScene()
	default:
		panic("unknown benchmark scenario: " + scenario)
	}
}

func startupScene() *element.BoxElement {
	s := sceneStyle
	panel := element.Box(
		element.Box(element.Text("Kite telemetry")).Style(s.Heading),
		element.Box(element.Text("MONITOR ONLINE")).Style(s.Status),
	).Style(s.Card.Width(style.Cells(panelWidth)))
	return element.Box(panel).Style(s.Viewport.Padding(1, 2))
}

func listScene(count int) *element.BoxElement {
	s := listStyle
	entries := make([]any, count)
	for i := range entries {
		rowStyle := s.Row
		if i%2 != 0 {
			rowStyle = s.Stripe
		}
		readingStyle, status := s.Nominal, "NOMINAL"
		if i%watchEvery == watchEvery-1 {
			readingStyle, status = s.Watch, "WATCH"
		}
		reading := strconv.Itoa(readingBase+i%readingSpread) + " mV  /  " + status
		entries[i] = element.Box(
			element.Box(element.Text(frames.Label(i))).Style(s.Label),
			element.Box(element.Text(reading)).Style(readingStyle),
		).Style(rowStyle)
	}
	return element.Box(entries...).Style(sceneStyle.Viewport.OverflowY(style.OverflowAuto))
}

func scrollTick(list *element.BoxElement) func(time.Duration) {
	return func(elapsed time.Duration) {
		view := list.OwnerDocument().DefaultView()
		if view == nil {
			return
		}
		_, end := view.GetMaxScroll(list)
		if end > 0 {
			offset := math.Mod(elapsed.Seconds()*scrollRowsPerSecond, float64(end)+1)
			list.ScrollTo(0, float32(offset))
		}
	}
}

func animationScene() (dom.Element, func(time.Duration)) {
	s := meterStyle
	var meters [frames.Meters]*element.BoxElement
	var rows [frames.Meters / meterColumns]any
	for r := range rows {
		cells := make([]any, meterColumns)
		for c := range cells {
			i := r*meterColumns + c
			meters[i] = element.Box()
			cells[c] = element.Box(meters[i]).Style(s.Track)
		}
		rows[r] = element.Box(cells...).Style(s.Row)
	}
	panel := element.Box(
		element.Box(element.Text("Signal levels")).Style(sceneStyle.Heading),
		element.Box(rows[:]...).Style(s.Rows),
	).Style(sceneStyle.Card)
	tick := func(elapsed time.Duration) {
		phase := float64(elapsed%meterCycle) / float64(meterCycle)
		for i, meter := range meters {
			offset := float64(i*meterStride%len(meters)) / float64(len(meters))
			level := (1 + math.Sin(2*math.Pi*(phase+offset))) / 2
			cells := meterMinHeight + int(math.Round((meterTrackHeight-meterMinHeight)*level))
			meter.SetStyle(s.Fill.Height(style.Cells(cells)))
		}
	}
	tick(0)
	return element.Box(panel).Style(sceneStyle.Viewport.Padding(1, 2)), tick
}
