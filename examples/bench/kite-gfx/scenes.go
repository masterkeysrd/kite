package main

import (
	"math"
	"strconv"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/examples/bench/frames"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
)

const sceneRowHeight = 48

var (
	sceneViewport = style.S().Display(style.DisplayBlock).Width(style.Pct(100)).Height(style.Pct(100)).
			OverflowX(style.OverflowHidden).OverflowY(style.OverflowHidden).
			Background(style.Hex("#0d1721")).Color(style.Hex("#e1eef5"))
	sceneCard = style.S().Background(style.Hex("#182a38")).
			Border(style.Border{Radius: style.RadiiAll(10)}).Padding(16)
	sceneHeading = style.S().Display(style.DisplayBlock).FontSize(22).FontWeight(style.FontWeightBold).
			MarginBottom(8)
)

// sceneRows is the number of rows in the list scenes. The benchmark mounts
// frames.Rows; tests lower it so they stay fast under the race detector.
var sceneRows = frames.Rows

func newScene(scenario string) (dom.Element, func(time.Duration)) {
	switch scenario {
	case "startup":
		panel := element.View(
			element.Text("Kite telemetry").Style(sceneHeading),
			element.Text("MONITOR ONLINE").Style(style.S().Display(style.DisplayBlock).FontSize(13).Color(style.Hex("#6ce5b8"))),
		).Style(sceneCard.Width(style.Px(240)))
		return element.View(panel).Style(sceneViewport.Padding(24)), nil
	case "idle", "resize", "scroll":
		list := listScene(sceneRows)
		if scenario != "scroll" {
			return list, nil
		}
		return list, func(elapsed time.Duration) {
			view := list.OwnerDocument().DefaultView()
			if view == nil {
				return
			}
			_, end := view.GetMaxScroll(list)
			if end > 0 {
				list.ScrollTo(0, float32(math.Mod(elapsed.Seconds()*float64(frames.ScrollSpeed), float64(end)+1)))
			}
		}
	case "animate":
		return animationScene()
	default:
		panic("unknown benchmark scenario: " + scenario)
	}
}

func listScene(count int) *element.ViewElement {
	row := style.S().Display(style.DisplayFlex).AlignItems(style.AlignCenter).
		Height(style.Px(sceneRowHeight)).Padding(0, 20)
	stripe := row.Background(style.Hex("#12212e"))
	label := style.S().Display(style.DisplayBlock).Flex(1).
		FontSize(15).FontWeight(style.FontWeightBold)
	reading := style.S().Display(style.DisplayBlock).Width(style.Px(168)).
		TextAlign(style.TextAlignRight).FontSize(13).Color(style.Hex("#6ce5b8"))
	watch := reading.Color(style.Hex("#ffce80"))
	entries := make([]any, count)
	for i := range entries {
		rowStyle := row
		if i%2 != 0 {
			rowStyle = stripe
		}
		readingStyle, status := reading, "NOMINAL"
		if i%11 == 10 {
			readingStyle, status = watch, "WATCH"
		}
		entries[i] = element.View(
			element.Text(frames.Label(i)).Style(label),
			element.Text(strconv.Itoa(1200+i%800)+" mV  /  "+status).Style(readingStyle),
		).Style(rowStyle)
	}
	return element.View(entries...).Style(sceneViewport.OverflowY(style.OverflowAuto))
}

func animationScene() (dom.Element, func(time.Duration)) {
	const (
		columns = 25
		rows    = 4
		cycle   = 2400 * time.Millisecond
	)
	var columnTracks [columns]style.GridTrackSize
	var rowTracks [rows]style.GridTrackSize
	for i := range columnTracks {
		columnTracks[i] = style.Px(22)
	}
	for i := range rowTracks {
		rowTracks[i] = style.Px(78)
	}
	track := style.S().Display(style.DisplayFlex).AlignItems(style.AlignEnd).JustifyContent(style.JustifyCenter).
		Background(style.Hex("#0d1721")).Border(style.Border{Radius: style.RadiiAll(4)})
	fill := style.S().Width(style.Px(10)).Background(style.Hex("#6ce5b8")).
		Border(style.Border{Radius: style.RadiiAll(3)})
	var meters [frames.Meters]*element.ViewElement
	var cells [frames.Meters]any
	for i := range meters {
		meters[i] = element.View()
		cells[i] = element.View(meters[i]).Style(track)
	}
	grid := element.View(cells[:]...).Style(style.S().Display(style.DisplayGrid).
		GridTemplateColumns(columnTracks[:]...).GridTemplateRows(rowTracks[:]...).GridGap(10, 6))
	panel := element.View(element.Text("Signal levels").Style(sceneHeading), grid).Style(sceneCard.Width(style.Px(726)))
	tick := func(elapsed time.Duration) {
		phase := float64(elapsed%cycle) / float64(cycle)
		for i, meter := range meters {
			offset := float64(i*17%len(meters)) / float64(len(meters))
			level := (1 + math.Sin(2*math.Pi*(phase+offset))) / 2
			meter.SetStyle(fill.Height(style.Px(float32(10 + 56*level))))
		}
	}
	tick(0)
	return element.View(panel).Style(sceneViewport.Padding(24)), tick
}
