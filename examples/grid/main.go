package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	el "github.com/masterkeysrd/kite/ports/tui/element"
	st "github.com/masterkeysrd/kite/ports/tui/style"
)

type Styles struct {
	GridContainer         st.Style
	Title                 st.Style
	Hint                  st.Style
	Toolbar               st.Style
	NavButton             st.Style
	BasicGrid             st.Style
	SpanningItem          st.Style
	SpanningGrid          st.Style
	AutoPlacementGrid     st.Style
	MixedTracksGrid       st.Style
	ExplicitCell1         st.Style
	ExplicitCell2         st.Style
	ExplicitCell3         st.Style
	ExplicitGrid          st.Style
	HolyGrailHeaderFooter st.Style
	HolyGrailSidebar      st.Style
	HolyGrailContent      st.Style
	HolyGrailGrid         st.Style
	Root                  st.Style
	ViewHost              st.Style
}

var styles = Styles{
	GridContainer: st.S().
		Width(st.Percent(100)).
		Height(st.Percent(100)),

	Title: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(255, 255, 0)),

	Hint: st.S().
		Foreground(st.RGB(148, 163, 184)).
		Margin(0, 0, 1, 0),

	Toolbar: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		FlexWrap(st.FlexWrapOn).
		Gap(1, 1).
		Margin(0, 0, 1, 0),

	NavButton: st.S().
		Border(st.EmptyBorder()).
		Padding(0, 1).
		Background(st.RGB(50, 60, 85)).
		Foreground(color.White).
		Focus(st.S().
			Background(st.RGB(80, 95, 130)).
			Bold(true)),

	BasicGrid: st.S().
		Display(st.DisplayGrid).
		GridTemplateColumns(st.Repeat(2, st.Fr(1))...).
		GridTemplateRows(st.Repeat(2, st.Fr(1))...).
		Height(st.Auto).
		Border(st.SingleBorder()),

	SpanningItem: st.S().
		GridColumn(st.Span(2)).
		Border(st.SingleBorder()).
		Background(st.RGB(150, 0, 150)),

	SpanningGrid: st.S().
		Display(st.DisplayGrid).
		Gap(1).
		GridTemplateColumns(st.Repeat(2, st.Fr(1))...).
		GridTemplateRows(st.Repeat(2, st.Fr(1))...).
		Height(st.Auto).
		Border(st.SingleBorder()),

	AutoPlacementGrid: st.S().
		Display(st.DisplayGrid).
		GridTemplateColumns(st.Repeat(3, st.Fr(1))...).
		GridColumnGap(4).
		GridRowGap(1).
		Height(st.Auto).
		Padding(1).
		Border(st.SingleBorder()),

	MixedTracksGrid: st.S().
		Display(st.DisplayGrid).
		GridTemplateColumns(st.Cells(10), st.Auto, st.Fr(1)).
		Height(st.Auto).
		Border(st.SingleBorder()),

	ExplicitCell1: st.S().
		GridColumn(st.GridLine(1)).
		GridRow(st.GridLine(1)).
		Border(st.SingleBorder()).
		Background(st.RGB(100, 0, 0)),

	ExplicitCell2: st.S().
		GridColumn(st.GridLine(2)).
		GridRow(st.GridLine(2)).
		Border(st.SingleBorder()).
		Background(st.RGB(0, 100, 0)),

	ExplicitCell3: st.S().
		GridColumn(st.GridLine(3)).
		GridRow(st.GridLine(3)).
		Border(st.SingleBorder()).
		Background(st.RGB(0, 0, 100)),

	ExplicitGrid: st.S().
		Display(st.DisplayGrid).
		GridTemplateColumns(st.Repeat(3, st.Fr(1))...).
		GridTemplateRows(st.Repeat(3, st.Cells(3))...).
		Height(st.Auto).
		Border(st.SingleBorder()),

	HolyGrailHeaderFooter: st.S().
		GridColumn(st.Span(3)).
		Border(st.SingleBorder()).
		Background(st.RGB(150, 150, 150)).
		Foreground(st.RGB(0, 0, 0)),

	HolyGrailSidebar: st.S().
		Border(st.SingleBorder()).
		Background(st.RGB(100, 100, 100)),

	HolyGrailContent: st.S().
		Border(st.SingleBorder()).
		Background(st.RGB(50, 50, 50)),

	HolyGrailGrid: st.S().
		Display(st.DisplayGrid).
		GridTemplateColumns(
			st.Cells(12),
			st.Fr(1),
			st.Cells(10),
		).
		GridTemplateRows(
			st.Cells(3),
			st.Fr(1),
			st.Cells(3),
		).
		Width(st.Percent(100)).
		Height(st.Cells(15)).
		Border(st.SingleBorder()),

	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(1, 2).
		Background(st.RGB(15, 15, 15)),

	ViewHost: st.S().
		Width(st.Percent(100)).
		Flex(1),
}

func presetButtonStyle(active bool) st.Style {
	if active {
		return st.S().
			Border(st.EmptyBorder()).
			Padding(0, 1).
			Background(st.RGB(0, 200, 150)).
			Foreground(color.Black).
			Bold(true)
	}
	return st.S().
		Border(st.EmptyBorder()).
		Padding(0, 1).
		Background(st.RGB(35, 45, 65)).
		Foreground(color.White).
		Focus(st.S().
			Background(st.RGB(55, 70, 100)).
			Bold(true))
}

func itemStyle(bg color.Color) st.Style {
	return st.S().
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Border(st.SingleBorder()).
		Background(bg)
}

func viewBasicGrid() dom.Element {
	return el.Box(styles.GridContainer,
		el.Box(styles.Title, "1. Basic 2x2 Grid (1fr tracks)"),
		el.Box(styles.BasicGrid,
			el.Box(itemStyle(st.RGB(150, 0, 0)), "1"),
			el.Box(itemStyle(st.RGB(0, 150, 0)), "2"),
			el.Box(itemStyle(st.RGB(0, 0, 150)), "3"),
			el.Box(itemStyle(st.RGB(150, 150, 0)), "4"),
		),
	)
}

func viewSpanningGrid() dom.Element {
	return el.Box(styles.GridContainer,
		el.Box(styles.Title, "2. Spanning Grid"),
		el.Box(styles.SpanningGrid,
			el.Box(styles.SpanningItem, "Spans 2 Cols"),
			el.Box(itemStyle(st.RGB(0, 150, 150)), "3"),
			el.Box(itemStyle(st.RGB(150, 150, 150)), "4"),
		),
	)
}

func viewAutoPlacement() dom.Element {
	return el.Box(styles.GridContainer,
		el.Box(styles.Title, "3. Auto Placement (with Gaps)"),
		el.Box(styles.AutoPlacementGrid,
			el.Box(itemStyle(st.RGB(100, 50, 0)), "A"),
			el.Box(itemStyle(st.RGB(0, 100, 50)), "B"),
			el.Box(itemStyle(st.RGB(50, 0, 100)), "C"),
			el.Box(itemStyle(st.RGB(100, 100, 100)), "D"),
			el.Box(itemStyle(st.RGB(50, 50, 50)), "E"),
			el.Box(itemStyle(st.RGB(0, 0, 0)), "F"),
		),
	)
}

func viewMixedTracks() dom.Element {
	return el.Box(styles.GridContainer,
		el.Box(styles.Title, "4. Mixed Tracks (Fixed, Auto, Fr)"),
		el.Box(styles.MixedTracksGrid,
			el.Box(itemStyle(st.RGB(150, 0, 0)), "Fixed 10"),
			el.Box(itemStyle(st.RGB(0, 150, 0)), "Auto (Shrink)"),
			el.Box(itemStyle(st.RGB(0, 0, 150)), "1fr (Rest)"),
		),
	)
}

func viewExplicitCoordinates() dom.Element {
	return el.Box(styles.GridContainer,
		el.Box(styles.Title, "5. Explicit Coordinates"),
		el.Box(styles.ExplicitGrid,
			el.Box(styles.ExplicitCell1, "1,1"),
			el.Box(styles.ExplicitCell2, "2,2"),
			el.Box(styles.ExplicitCell3, "3,3"),
		),
	)
}

func viewHolyGrail() dom.Element {
	return el.Box(styles.GridContainer,
		el.Box(styles.Title, "6. Holy Grail Layout"),
		el.Box(styles.HolyGrailGrid,
			el.Box(styles.HolyGrailHeaderFooter, "HEADER"),
			el.Box(styles.HolyGrailSidebar, "SIDEBAR"),
			el.Box(styles.HolyGrailContent, "CONTENT"),
			el.Box(styles.HolyGrailSidebar, "RIGHT"),
			el.Box(styles.HolyGrailHeaderFooter, "FOOTER"),
		),
	)
}

// App constructs the portable CSS Grid layout showcase UI tree.
func App() dom.Element {
	var (
		hint     *el.BoxElement
		viewHost *el.BoxElement
		prevBtn  *el.ButtonElement
		nextBtn  *el.ButtonElement
	)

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

	const hintFormat = "View %d/%d · Click a preset or press [1–6], [Space / n] next, [p] prev"
	activeView := presets[0].build()
	presetBtns := make([]*el.ButtonElement, len(presets))
	presetChildren := make([]dom.Node, len(presets))
	for i, preset := range presets {
		presetChildren[i] = el.Button(presetButtonStyle(i == 0), preset.label).Ref(&presetBtns[i])
	}

	root := el.Box(styles.Root,
		el.Box(styles.Hint, fmt.Sprintf(hintFormat, 1, len(presets))).Ref(&hint),
		el.Box(styles.Toolbar,
			el.Button(styles.NavButton, "< Prev").Ref(&prevBtn),
			presetChildren,
			el.Button(styles.NavButton, "Next >").Ref(&nextBtn),
		),
		el.Box(styles.ViewHost, activeView).Ref(&viewHost),
	)

	currentView := 0
	selectView := func(idx int) {
		if idx < 0 {
			idx = len(presets) - 1
		}
		idx = idx % len(presets)
		if idx == currentView {
			return
		}
		presetBtns[currentView].Style(presetButtonStyle(false))
		currentView = idx
		viewHost.RemoveChild(activeView)
		activeView = presets[currentView].build()
		viewHost.AppendChild(activeView)
		presetBtns[currentView].Style(presetButtonStyle(true))
		hint.SetTextf(hintFormat, currentView+1, len(presets))
	}

	prevBtn.OnPress(func() { selectView(currentView - 1) })
	nextBtn.OnPress(func() { selectView(currentView + 1) })
	for i, btn := range presetBtns {
		btn.OnPress(func() { selectView(i) })
	}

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

	eng := tui.New(b)
	eng.Mount(demoutil.WithExitBar(App(),
		demoutil.H("1–6", "select view"),
		demoutil.H("Space / n / p", "next / prev"),
		demoutil.H("q / Ctrl+C", "quit"),
	))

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
