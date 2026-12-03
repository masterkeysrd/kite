package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"

	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/event"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/style"
)

var (
	gridContainerStyle = style.S().
				Width(style.Percent(100)).
				Height(style.Percent(100))

	titleStyle = style.S().
			Margin(0, 0, 1, 0).
			Foreground(style.RGB(255, 255, 0))

	hintTextStyle = style.S().
			Foreground(style.RGB(148, 163, 184)).
			Margin(0, 0, 1, 0)

	toolbarStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			FlexWrap(style.FlexWrapOn).
			Gap(1, 1).
			Margin(0, 0, 1, 0)

	navBtnStyle = style.S().
			Border(style.EmptyBorder()).
			Padding(0, 1).
			Background(style.RGB(50, 60, 85)).
			Foreground(color.White).
			Focus(style.S().
				Background(style.RGB(80, 95, 130)).
				Bold(true))

	basicGridStyle = style.S().
			Display(style.DisplayGrid).
			GridTemplateColumns(style.Repeat(2, style.Fr(1))...).
			GridTemplateRows(style.Repeat(2, style.Fr(1))...).
			Height(style.Auto).
			Border(style.SingleBorder())

	spanningItemStyle = style.S().
				GridColumn(style.Span(2)).
				Border(style.SingleBorder()).
				Background(style.RGB(150, 0, 150))

	spanningGridStyle = style.S().
				Display(style.DisplayGrid).
				Gap(1).
				GridTemplateColumns(style.Repeat(2, style.Fr(1))...).
				GridTemplateRows(style.Repeat(2, style.Fr(1))...).
				Height(style.Auto).
				Border(style.SingleBorder())

	autoPlacementGridStyle = style.S().
				Display(style.DisplayGrid).
				GridTemplateColumns(style.Repeat(3, style.Fr(1))...).
				GridColumnGap(4).
				GridRowGap(1).
				Height(style.Auto).
				Padding(1).
				Border(style.SingleBorder())

	mixedTracksGridStyle = style.S().
				Display(style.DisplayGrid).
				GridTemplateColumns(style.Cells(10), style.Auto, style.Fr(1)).
				Height(style.Auto).
				Border(style.SingleBorder())

	explicitCell1Style = style.S().
				GridColumn(style.GridLine(1)).
				GridRow(style.GridLine(1)).
				Border(style.SingleBorder()).
				Background(style.RGB(100, 0, 0))

	explicitCell2Style = style.S().
				GridColumn(style.GridLine(2)).
				GridRow(style.GridLine(2)).
				Border(style.SingleBorder()).
				Background(style.RGB(0, 100, 0))

	explicitCell3Style = style.S().
				GridColumn(style.GridLine(3)).
				GridRow(style.GridLine(3)).
				Border(style.SingleBorder()).
				Background(style.RGB(0, 0, 100))

	explicitGridStyle = style.S().
				Display(style.DisplayGrid).
				GridTemplateColumns(style.Repeat(3, style.Fr(1))...).
				GridTemplateRows(style.Repeat(3, style.Cells(3))...).
				Height(style.Auto).
				Border(style.SingleBorder())

	holyGrailHeaderFooterStyle = style.S().
					GridColumn(style.Span(3)).
					Border(style.SingleBorder()).
					Background(style.RGB(150, 150, 150)).
					Foreground(style.RGB(0, 0, 0))

	holyGrailSidebarStyle = style.S().
				Border(style.SingleBorder()).
				Background(style.RGB(100, 100, 100))

	holyGrailContentStyle = style.S().
				Border(style.SingleBorder()).
				Background(style.RGB(50, 50, 50))

	holyGrailGridStyle = style.S().
				Display(style.DisplayGrid).
				GridTemplateColumns(
			style.Cells(12),
			style.Fr(1),
			style.Cells(10),
		).
		GridTemplateRows(
			style.Cells(3),
			style.Fr(1),
			style.Cells(3),
		).
		Width(style.Percent(100)).
		Height(style.Cells(15)).
		Border(style.SingleBorder())

	wrapperStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Padding(1, 2).
			Background(style.RGB(15, 15, 15))

	viewHostStyle = style.S().
			Width(style.Percent(100)).
			Flex(1)
)

func presetButtonStyle(active bool) style.Style {
	if active {
		return style.S().
			Border(style.EmptyBorder()).
			Padding(0, 1).
			Background(style.RGB(0, 200, 150)).
			Foreground(color.Black).
			Bold(true)
	}
	return style.S().
		Border(style.EmptyBorder()).
		Padding(0, 1).
		Background(style.RGB(35, 45, 65)).
		Foreground(color.White).
		Focus(style.S().
			Background(style.RGB(55, 70, 100)).
			Bold(true))
}

// App constructs the portable CSS Grid layout showcase UI tree.
func App() dom.Element {
	presets := []struct {
		label string
		build func() dom.Element
	}{
		{"[1] Basic", viewBasicGrid},
		{"[2] Span", viewSpanningGrid},
		{"[3] Auto", viewAutoPlacement},
		{"[4] Mixed", viewMixedTracks},
		{"[5] Coords", viewExplicitCoordinates},
		{"[6] Grail", viewHolyGrail},
	}

	currentView := 0
	activeView := presets[currentView].build()
	viewHost := element.Box(activeView).Style(viewHostStyle)
	hintText := element.Text("")

	presetBtns := make([]*element.ButtonElement, len(presets))

	refreshToolbar := func() {
		hintText.SetData(fmt.Sprintf(
			"View %d/%d · Click a preset or press [1–6], [Space / n] next, [p] prev",
			currentView+1,
			len(presets),
		))
		for i, btn := range presetBtns {
			btn.Style(presetButtonStyle(i == currentView))
		}
	}

	selectView := func(idx int) {
		if idx < 0 {
			idx = len(presets) - 1
		}
		idx = idx % len(presets)
		if idx == currentView {
			return
		}
		currentView = idx
		viewHost.RemoveChild(activeView)
		activeView = presets[currentView].build()
		viewHost.AppendChild(activeView)
		refreshToolbar()
	}

	prevBtn := element.Button("< Prev").Style(navBtnStyle)
	prevBtn.OnPress(func() {
		selectView(currentView - 1)
	})

	nextBtn := element.Button("Next >").Style(navBtnStyle)
	nextBtn.OnPress(func() {
		selectView(currentView + 1)
	})

	toolbarChildren := make([]any, 0, len(presets)+2)
	toolbarChildren = append(toolbarChildren, prevBtn)
	for i, preset := range presets {
		idx := i
		btn := element.Button(preset.label)
		btn.OnPress(func() {
			selectView(idx)
		})
		presetBtns[i] = btn
		toolbarChildren = append(toolbarChildren, btn)
	}
	toolbarChildren = append(toolbarChildren, nextBtn)

	refreshToolbar()

	root := element.Box(
		element.Box(hintText).Style(hintTextStyle),
		element.Box(toolbarChildren...).Style(toolbarStyle),
		viewHost,
	).Style(wrapperStyle)

	var keySub event.Subscription

	root.OnConnect(func() {
		doc := root.OwnerDocument()
		if doc == nil {
			return
		}

		keySub = doc.AddEventListener(event.EventKeyDown, func(e event.Event) {
			ke, ok := e.(*event.KeyEvent)
			if !ok {
				return
			}

			switch {
			case ke.MatchString("n") || ke.MatchString(" "):
				selectView(currentView + 1)
			case ke.MatchString("p"):
				selectView(currentView - 1)
			case ke.MatchString("1"):
				selectView(0)
			case ke.MatchString("2"):
				selectView(1)
			case ke.MatchString("3"):
				selectView(2)
			case ke.MatchString("4"):
				selectView(3)
			case ke.MatchString("5"):
				selectView(4)
			case ke.MatchString("6"):
				selectView(5)
			}
		})
	})

	root.OnDisconnect(func() {
		if keySub != nil {
			keySub.Cancel()
			keySub = nil
		}
	})

	return root
}

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := engine.New(b, engine.Options{})

	root := element.Box(
		element.Box(App()).Style(style.S().Flex(1).Width(style.Percent(100))),
		element.Box(
			demoutil.ExitBar(
				demoutil.H("1–6", "select view"),
				demoutil.H("Space / n / p", "next / prev"),
				demoutil.H("q / Ctrl+C", "quit"),
			),
		).Style(style.S().Padding(0, 2)),
	).Style(
		style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Background(style.RGB(15, 15, 15)),
	)

	eng.Mount(root)

	fmt.Println("Starting Grid Example...")
	ctx, cancel := demoutil.ExitContext(context.Background(), eng, "q", "ctrl+c")
	defer cancel()

	if _, err := devtools.Install(eng, devtools.Options{}); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	if err := eng.Run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, err)
	}
}

func itemStyle(bg color.Color) style.Style {
	return style.S().
		Width(style.Percent(100)).
		Height(style.Percent(100)).
		Border(style.SingleBorder()).
		Background(bg)
}

func viewBasicGrid() dom.Element {
	return element.Box(
		element.Box("1. Basic 2x2 Grid (1fr tracks)").Style(titleStyle),
		element.Box(
			element.Box("1").Style(itemStyle(style.RGB(150, 0, 0))),
			element.Box("2").Style(itemStyle(style.RGB(0, 150, 0))),
			element.Box("3").Style(itemStyle(style.RGB(0, 0, 150))),
			element.Box("4").Style(itemStyle(style.RGB(150, 150, 0))),
		).Style(basicGridStyle),
	).Style(gridContainerStyle)
}

func viewSpanningGrid() dom.Element {
	return element.Box(
		element.Box("2. Spanning Grid").Style(titleStyle),
		element.Box(
			element.Box("Spans 2 Cols").Style(spanningItemStyle),
			element.Box("3").Style(itemStyle(style.RGB(0, 150, 150))),
			element.Box("4").Style(itemStyle(style.RGB(150, 150, 150))),
		).Style(spanningGridStyle),
	).Style(gridContainerStyle)
}

func viewAutoPlacement() dom.Element {
	return element.Box(
		element.Box("3. Auto Placement (with Gaps)").Style(titleStyle),
		element.Box(
			element.Box("A").Style(itemStyle(style.RGB(100, 50, 0))),
			element.Box("B").Style(itemStyle(style.RGB(0, 100, 50))),
			element.Box("C").Style(itemStyle(style.RGB(50, 0, 100))),
			element.Box("D").Style(itemStyle(style.RGB(100, 100, 100))),
			element.Box("E").Style(itemStyle(style.RGB(50, 50, 50))),
			element.Box("F").Style(itemStyle(style.RGB(0, 0, 0))),
		).Style(autoPlacementGridStyle),
	).Style(gridContainerStyle)
}

func viewMixedTracks() dom.Element {
	return element.Box(
		element.Box("4. Mixed Tracks (Fixed, Auto, Fr)").Style(titleStyle),
		element.Box(
			element.Box("Fixed 10").Style(itemStyle(style.RGB(150, 0, 0))),
			element.Box("Auto (Shrink)").Style(itemStyle(style.RGB(0, 150, 0))),
			element.Box("1fr (Rest)").Style(itemStyle(style.RGB(0, 0, 150))),
		).Style(mixedTracksGridStyle),
	).Style(gridContainerStyle)
}

func viewExplicitCoordinates() dom.Element {
	return element.Box(
		element.Box("5. Explicit Coordinates").Style(titleStyle),
		element.Box(
			element.Box("1,1").Style(explicitCell1Style),
			element.Box("2,2").Style(explicitCell2Style),
			element.Box("3,3").Style(explicitCell3Style),
		).Style(explicitGridStyle),
	).Style(gridContainerStyle)
}

func viewHolyGrail() dom.Element {
	return element.Box(
		element.Box("6. Holy Grail Layout").Style(titleStyle),
		element.Box(
			element.Box("HEADER").Style(holyGrailHeaderFooterStyle),
			element.Box("SIDEBAR").Style(holyGrailSidebarStyle),
			element.Box("CONTENT").Style(holyGrailContentStyle),
			element.Box("RIGHT").Style(holyGrailSidebarStyle),
			element.Box("FOOTER").Style(holyGrailHeaderFooterStyle),
		).Style(holyGrailGridStyle),
	).Style(gridContainerStyle)
}
