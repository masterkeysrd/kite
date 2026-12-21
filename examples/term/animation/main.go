package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/term/demoutil"
	"github.com/masterkeysrd/kite/term"
	"github.com/masterkeysrd/kite/term/backend/uv"
	el "github.com/masterkeysrd/kite/term/element"
	st "github.com/masterkeysrd/kite/term/style"
)

var animTabs = []demoutil.TabSpec{
	{ID: "box-tweens", Label: "1: Box Tweens"},
	{ID: "grid-tracks", Label: "2: Grid Tracks"},
}

// App constructs the portable Animation showcase UI tree.
func App() dom.Element {
	boxPanel, boxCleanup := buildBoxTweensPanel()
	gridPanel, gridCleanup := buildGridTracksPanel()
	activeIdx := 0

	var selectTab func(int)
	root, body, setTabBtn := demoutil.DOMShowcase(
		"anim",
		"KITE INTERACTIVE ANIMATION SHOWCASE",
		"Box Tweens · Easing Curves · CSS Grid Track Interpolation",
		"KITE / ANIMATION",
		animTabs,
		func(idx int) {
			selectTab(idx)
		},
		true,
	)
	body.AddChild(boxPanel)

	selectTab = func(idx int) {
		if idx == activeIdx {
			return
		}
		if activeIdx == 0 {
			boxCleanup()
			body.RemoveChild(boxPanel)
			body.AddChild(gridPanel)
		} else {
			gridCleanup()
			body.RemoveChild(gridPanel)
			body.AddChild(boxPanel)
		}
		activeIdx = idx
		setTabBtn(idx)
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
			case ke.MatchString("1"):
				selectTab(0)
			case ke.MatchString("2"):
				selectTab(1)
			}
		})
	})

	root.OnDisconnect(func() {
		boxCleanup()
		gridCleanup()
		if keySub != nil {
			keySub.Cancel()
			keySub = nil
		}
	})

	return root
}

// BoxTweensStyle holds the styles of the box tweens panel.
type BoxTweensStyle struct {
	Layout    st.Style
	Sidebar   st.Style
	Label     st.Style
	Trigger   st.Style
	Busy      st.Style
	Spacer    st.Style
	Status    st.Style
	Separator st.Style
	Container st.Style
	Stage     st.Style
	Target    st.Style
}

var boxTweensStyle = BoxTweensStyle{
	Layout: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		JustifyContent(st.JustifyBetween).
		Flex(1).
		MinHeight(st.Cells(0)).
		Width(st.Pct(100)).
		Padding(1, 2),

	Sidebar: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Cells(50)).
		Height(st.Pct(100)).
		Padding(1, 2).
		Border(st.RoundedBorder().Color(demoutil.Line)).
		Background(demoutil.CardBg),

	Label: st.S().
		Foreground(demoutil.Amber).
		Bold(true),

	Trigger: st.S().
		Margin(1, 0, 1, 0).
		Padding(0, 3).
		Border(st.DoubleBorder().Color(demoutil.Amber)).
		Background(st.RGB(230, 80, 30)).
		Foreground(demoutil.White).
		Bold(true).
		TextAlign(st.TextAlignCenter).
		Focus(st.S().
			Background(st.RGB(255, 99, 71)).
			Border(st.DoubleBorder().Color(demoutil.White))),

	Busy: st.S().
		Margin(1, 0, 1, 0).
		Padding(0, 3).
		Border(st.DoubleBorder().Color(demoutil.Line)).
		Background(demoutil.ControlBg).
		Foreground(demoutil.Muted).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	Spacer: st.S().Flex(1),

	Status: st.S().
		Foreground(demoutil.Amber).
		Bold(true),

	Separator: st.S().Width(st.Cells(2)),

	Container: st.S().
		Display(st.DisplayFlex).
		Flex(1).
		Height(st.Pct(100)),

	Stage: st.S().
		Display(st.DisplayFlex).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Pct(100)).
		Height(st.Pct(100)).
		Border(st.RoundedBorder().Color(demoutil.Line)).
		Background(demoutil.StageBg),

	Target: st.S().
		Padding(0, 2).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Cells(20)).
		Height(st.Cells(3)).
		Border(st.DoubleBorder().Color(demoutil.White)).
		Background(st.RGB(138, 43, 226)).
		Foreground(demoutil.White).
		Bold(true),
}

func buildBoxTweensPanel() (*el.BoxElement, func()) {
	s := boxTweensStyle
	var (
		target *el.BoxElement
		runBtn *el.ButtonElement
		status *el.BoxElement
	)

	easing := newChoiceGroup(
		"EaseInOutCubic",
		"Linear", "EaseInQuad", "EaseOutQuad", "EaseInOutCubic",
	)
	duration := newChoiceGroup("1s", "500ms", "1s", "2s", "3s")
	property := newChoiceGroup("All", "Width", "Height", "Color", "All")
	forward := true

	panel := el.Box(s.Layout,
		el.Box(s.Sidebar,
			el.Box(s.Label, "Easing Function:"),
			easing.row,
			el.Box(s.Label, "Duration:"),
			duration.row,
			el.Box(s.Label, "Animate Property:"),
			property.row,
			el.Button(s.Trigger, triggerLabel(forward)).
				WithID("anim-run-btn").
				Ref(&runBtn),
			el.Box(s.Spacer),
			el.Box(s.Status, "Status: Idle (At Start)").Ref(&status),
		),
		el.Box(s.Separator),
		el.Box(s.Container,
			el.Box(s.Stage,
				el.Box(s.Target, "Kite Engine").Ref(&target),
			),
		),
	)

	var activePlayback *animation.Animation
	setRunning := func(running bool) {
		easing.locked, duration.locked, property.locked = running, running, running
		if running {
			runBtn.SetText("Animating...").Style(s.Busy)
			status.SetTextf(
				"Status: Animating (%s, %s, %s)",
				property.value, easing.value, duration.value,
			)
		} else {
			runBtn.SetText(triggerLabel(forward)).Style(s.Trigger)
			status.SetText("Status: Idle (At " + targetStateName(forward) + ")")
		}
	}

	finish := func() {
		activePlayback = nil
		forward = !forward
		setRunning(false)
	}

	runBtn.OnPress(func() {
		if activePlayback != nil {
			return
		}
		setRunning(true)
		from, to := animationStyles(property.value, forward)
		activePlayback = target.Animate(animation.FromTo(from, to), animation.KeyframeOptions{
			EffectTiming: animation.EffectTiming{
				Duration: durations[duration.value],
				Easing:   easings[easing.value],
				Fill:     animation.FillForwards,
			},
		})
		activePlayback.AddEventListener(event.EventFinish, func(dom.Event) {
			activePlayback.CommitStyles()
			activePlayback.Cancel()
			finish()
		})
	})

	cleanup := func() {
		if activePlayback != nil {
			activePlayback.Cancel()
			activePlayback = nil
			setRunning(false)
		}
	}
	return panel, cleanup
}

// GridTracksStyle holds the styles of the grid tracks panel.
type GridTracksStyle struct {
	Panel     st.Style
	Container st.Style
	Button    st.Style
}

var gridTracksStyle = GridTracksStyle{
	Panel: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Flex(1).
		Width(st.Pct(100)).
		Padding(1, 2),

	Container: st.S().
		Display(st.DisplayGrid).
		Gap(1).
		GridTemplateColumns(st.Repeat(3, st.Fr(1))...).
		GridTemplateRows(st.Repeat(2, st.Fr(1))...).
		Height(st.Cells(10)).
		Padding(1).
		Border(st.RoundedBorder().Color(demoutil.Line)).
		Background(demoutil.StageBg),

	Button: st.S().
		Margin(1, 0, 0, 0).
		Padding(0, 2).
		Border(st.SingleBorder().Color(demoutil.Amber)).
		Background(st.RGB(230, 80, 30)).
		Foreground(demoutil.White).
		Bold(true).
		Focus(st.S().
			Border(st.SingleBorder().Color(demoutil.White)).
			Background(st.RGB(255, 99, 71)),
		),
}

func buildGridTracksPanel() (*el.BoxElement, func()) {
	s := gridTracksStyle
	var (
		gridContainer *el.BoxElement
		triggerBtn    *el.ButtonElement
	)

	const buttonLabel = "Animate Grid Tracks"
	panel := el.Box(s.Panel,
		el.Box(demoutil.SectionTitleStyle, "Grid Animation Interpolator Showcase"),
		el.Box(s.Container,
			el.Box(gridItemStyle(st.RGB(150, 50, 50)), "Item 1"),
			el.Box(gridItemStyle(st.RGB(50, 150, 50)), "Item 2"),
			el.Box(gridItemStyle(st.RGB(50, 50, 150)), "Item 3"),
			el.Box(gridItemStyle(st.RGB(150, 150, 50)), "Item 4"),
			el.Box(gridItemStyle(st.RGB(150, 50, 150)), "Item 5"),
			el.Box(gridItemStyle(st.RGB(50, 150, 150)), "Item 6"),
		).Ref(&gridContainer),
		el.Box(
			el.Button(s.Button, buttonLabel).WithID("anim-grid-btn").Ref(&triggerBtn),
		),
	)

	startCols := s.Container.GridTemplateColumnsOpt().Value()
	endCols := []st.GridTrackSize{st.Fr(3), st.Fr(1), st.Cells(10)}

	var playback *animation.Animation
	running := false
	forward := true

	finish := func() {
		running = false
		forward = !forward
		triggerBtn.SetText(buttonLabel)
	}

	triggerBtn.OnPress(func() {
		if running {
			return
		}
		running = true
		triggerBtn.SetText("Animating...")

		start, end := startCols, endCols
		if !forward {
			start, end = end, start
		}

		from := st.S().GridTemplateColumns(start...)
		to := st.S().GridTemplateColumns(end...)
		playback = gridContainer.Animate(animation.FromTo(from, to), animation.KeyframeOptions{
			EffectTiming: animation.EffectTiming{
				Duration: time.Second,
				Easing:   animation.EaseInOutCubic,
				Fill:     animation.FillForwards,
			},
		})
		playback.AddEventListener(event.EventFinish, func(dom.Event) {
			playback.CommitStyles()
			playback.Cancel()
			finish()
		})
	})

	cleanup := func() {
		if playback != nil {
			playback.Cancel()
		}
		triggerBtn.SetText(buttonLabel)
	}
	return panel, cleanup
}

// ChoiceGroupStyle holds the styles of a choice group.
type ChoiceGroupStyle struct {
	Row    st.Style
	Option st.Style
	Active st.Style
}

var choiceGroupStyle = ChoiceGroupStyle{
	Row: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		FlexWrap(st.FlexWrapOn).
		Gap(1, 1).
		Margin(0, 0, 1, 0),

	Option: demoutil.BtnStyle,
	Active: demoutil.BtnActiveStyle,
}

type choiceGroup struct {
	row    *el.BoxElement
	value  string
	locked bool
}

func newChoiceGroup(initial string, names ...string) *choiceGroup {
	s := choiceGroupStyle
	group := &choiceGroup{row: el.Box(s.Row), value: initial}
	var active *el.ButtonElement
	for _, name := range names {
		optionStyle := s.Option
		if name == initial {
			optionStyle = s.Active
		}
		btn := el.Button(optionStyle, name)
		if name == initial {
			active = btn
		}
		btn.OnPress(func() {
			if group.locked || btn == active {
				return
			}
			if active != nil {
				active.Style(s.Option)
			}
			active = btn.Style(s.Active)
			group.value = name
		})
		group.row.AddChild(btn)
	}
	return group
}

var (
	easings = map[string]animation.EasingFunction{
		"Linear":         animation.Linear,
		"EaseInQuad":     animation.EaseInQuad,
		"EaseOutQuad":    animation.EaseOutQuad,
		"EaseInOutCubic": animation.EaseInOutCubic,
	}
	durations = map[string]time.Duration{
		"500ms": 500 * time.Millisecond,
		"1s":    time.Second,
		"2s":    2 * time.Second,
		"3s":    3 * time.Second,
	}
)

func animationStyles(property string, forward bool) (st.Style, st.Style) {
	from, to := st.S(), st.S()
	if property == "Width" || property == "All" {
		from, to = from.Width(st.Cells(20)), to.Width(st.Cells(60))
	}
	if property == "Height" || property == "All" {
		from, to = from.Height(st.Cells(3)), to.Height(st.Cells(10))
	}
	if property == "Color" || property == "All" {
		from, to = from.Background(st.RGB(138, 43, 226)), to.Background(st.RGB(0, 206, 209))
	}
	if !forward {
		return to, from
	}
	return from, to
}

func triggerLabel(forward bool) string {
	if forward {
		return "Run Animation (Forward)"
	}
	return "Run Animation (Reverse)"
}

func targetStateName(forward bool) string {
	if forward {
		return "Start"
	}
	return "End"
}

func gridItemStyle(bg color.Color) st.Style {
	return st.S().
		Display(st.DisplayFlex).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Pct(100)).
		Height(st.Pct(100)).
		Border(st.SingleBorder().Color(demoutil.Line)).
		Background(bg).
		Bold(true)
}

func main() {
	defer demoutil.SetupLogging()()

	b, err := uv.New()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return
	}

	eng := term.New(b)

	eng.Mount(demoutil.WithExitBar(App(),
		demoutil.H("1–2", "switch tab"),
		demoutil.H("Tab / Shift+Tab", "focus"),
		demoutil.H("Space / Enter", "select or run"),
		demoutil.H("Ctrl+Shift+C", "pick"),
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
