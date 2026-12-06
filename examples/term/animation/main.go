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

type Styles struct {
	TargetBox      st.Style
	Stage          st.Style
	SectionLabel   st.Style
	ButtonRow      st.Style
	Option         st.Style
	OptionActive   st.Style
	Trigger        st.Style
	TriggerBusy    st.Style
	Spacer         st.Style
	StatusText     st.Style
	Sidebar        st.Style
	Separator      st.Style
	StageContainer st.Style
	MainLayout     st.Style
	GridPanel      st.Style
	GridContainer  st.Style
	GridButton     st.Style
}

var styles = Styles{
	TargetBox: st.S().
		Padding(0, 2).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Cells(20)).
		Height(st.Cells(3)).
		Border(st.DoubleBorder().Color(demoutil.White)).
		Background(st.RGB(138, 43, 226)).
		Foreground(demoutil.White).
		Bold(true),

	Stage: st.S().
		Display(st.DisplayFlex).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Border(st.RoundedBorder().Color(demoutil.Line)).
		Background(demoutil.StageBg),

	SectionLabel: st.S().
		Foreground(demoutil.Amber).
		Bold(true),

	ButtonRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		FlexWrap(st.FlexWrapOn).
		Gap(1, 1).
		Margin(0, 0, 1, 0),

	Option: demoutil.BtnStyle,

	OptionActive: demoutil.BtnActiveStyle,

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

	TriggerBusy: st.S().
		Margin(1, 0, 1, 0).
		Padding(0, 3).
		Border(st.DoubleBorder().Color(demoutil.Line)).
		Background(demoutil.ControlBg).
		Foreground(demoutil.Muted).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	Spacer: st.S().Flex(1),

	StatusText: st.S().
		Foreground(demoutil.Amber).
		Bold(true),

	Sidebar: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Cells(50)).
		Height(st.Percent(100)).
		Padding(1, 2).
		Border(st.RoundedBorder().Color(demoutil.Line)).
		Background(demoutil.CardBg),

	Separator: st.S().Width(st.Cells(2)),

	StageContainer: st.S().
		Display(st.DisplayFlex).
		Flex(1).
		Height(st.Percent(100)),

	MainLayout: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		JustifyContent(st.JustifyBetween).
		Flex(1).
		MinHeight(st.Cells(0)).
		Width(st.Percent(100)).
		Padding(1, 2),

	GridPanel: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Flex(1).
		Width(st.Percent(100)).
		Padding(1, 2),

	GridContainer: st.S().
		Display(st.DisplayGrid).
		Gap(1).
		GridTemplateColumns(st.Repeat(3, st.Fr(1))...).
		GridTemplateRows(st.Repeat(2, st.Fr(1))...).
		Height(st.Cells(10)).
		Padding(1).
		Border(st.RoundedBorder().Color(demoutil.Line)).
		Background(demoutil.StageBg),

	GridButton: st.S().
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

func gridItemStyle(bg color.Color) st.Style {
	return st.S().
		Display(st.DisplayFlex).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Border(st.SingleBorder().Color(demoutil.Line)).
		Background(bg).
		Bold(true)
}

func buildBoxTweensPanel() (*el.BoxElement, func()) {
	var (
		target *el.BoxElement
		runBtn *el.ButtonElement
		status *el.BoxElement
	)

	easing := newChoiceGroup("EaseInOutCubic", "Linear", "EaseInQuad", "EaseOutQuad", "EaseInOutCubic")
	duration := newChoiceGroup("1s", "500ms", "1s", "2s", "3s")
	property := newChoiceGroup("All", "Width", "Height", "Color", "All")
	forward := true

	panel := el.Box(styles.MainLayout,
		el.Box(styles.Sidebar,
			el.Box(styles.SectionLabel, "Easing Function:"),
			easing.row,
			el.Box(styles.SectionLabel, "Duration:"),
			duration.row,
			el.Box(styles.SectionLabel, "Animate Property:"),
			property.row,
			el.Button(styles.Trigger, triggerLabel(forward)).WithID("anim-run-btn").Ref(&runBtn),
			el.Box(styles.Spacer),
			el.Box(styles.StatusText, "Status: Idle (At Start)").Ref(&status),
		),
		el.Box(styles.Separator),
		el.Box(styles.StageContainer,
			el.Box(styles.Stage,
				el.Box(styles.TargetBox, "Kite Engine").Ref(&target),
			),
		),
	)

	var activePlayback *animation.Playback
	setRunning := func(running bool) {
		easing.locked, duration.locked, property.locked = running, running, running
		if running {
			runBtn.SetText("Animating...").Style(styles.TriggerBusy)
			status.SetTextf("Status: Animating (%s, %s, %s)", property.value, easing.value, duration.value)
		} else {
			runBtn.SetText(triggerLabel(forward)).Style(styles.Trigger)
			status.SetText("Status: Idle (At " + targetStateName(forward) + ")")
		}
	}

	runBtn.OnPress(func() {
		if activePlayback != nil {
			return
		}
		setRunning(true)
		from, to := animationStyles(property.value, forward)
		activePlayback = target.Animate(from, to, animation.Options{
			Duration: durations[duration.value],
			Easing:   easings[easing.value],
			OnComplete: func() {
				activePlayback = nil
				forward = !forward
				setRunning(false)
			},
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

func buildGridTracksPanel() (*el.BoxElement, func()) {
	var (
		gridContainer *el.BoxElement
		triggerBtn    *el.ButtonElement
	)

	const buttonLabel = "Animate Grid Tracks"
	panel := el.Box(styles.GridPanel,
		el.Box(demoutil.SectionTitleStyle, "Grid Animation Interpolator Showcase"),
		el.Box(styles.GridContainer,
			el.Box(gridItemStyle(st.RGB(150, 50, 50)), "Item 1"),
			el.Box(gridItemStyle(st.RGB(50, 150, 50)), "Item 2"),
			el.Box(gridItemStyle(st.RGB(50, 50, 150)), "Item 3"),
			el.Box(gridItemStyle(st.RGB(150, 150, 50)), "Item 4"),
			el.Box(gridItemStyle(st.RGB(150, 50, 150)), "Item 5"),
			el.Box(gridItemStyle(st.RGB(50, 150, 150)), "Item 6"),
		).Ref(&gridContainer),
		el.Box(
			el.Button(styles.GridButton, buttonLabel).WithID("anim-grid-btn").Ref(&triggerBtn),
		),
	)

	startCols := styles.GridContainer.GridTemplateColumnsOpt().Value()
	endCols := []st.GridTrackSize{st.Fr(3), st.Fr(1), st.Cells(10)}

	var playback *animation.Playback
	forward := true

	triggerBtn.OnPress(func() {
		if !playback.IsDone() {
			return
		}
		triggerBtn.SetText("Animating...")

		start, end := startCols, endCols
		if !forward {
			start, end = end, start
		}

		from := st.S().GridTemplateColumns(start...)
		to := st.S().GridTemplateColumns(end...)
		playback = gridContainer.Animate(from, to, animation.Options{
			Duration: time.Second,
			Easing:   animation.EaseInOutCubic,
			OnComplete: func() {
				forward = !forward
				triggerBtn.SetText(buttonLabel)
			},
		})
	})

	cleanup := func() {
		playback.Cancel()
		triggerBtn.SetText(buttonLabel)
	}
	return panel, cleanup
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
		func(idx int) { selectTab(idx) },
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

type choiceGroup struct {
	row    *el.BoxElement
	value  string
	locked bool
}

func newChoiceGroup(initial string, names ...string) *choiceGroup {
	group := &choiceGroup{row: el.Box(styles.ButtonRow), value: initial}
	var active *el.ButtonElement
	for _, name := range names {
		optionStyle := styles.Option
		if name == initial {
			optionStyle = styles.OptionActive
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
				active.Style(styles.Option)
			}
			active = btn.Style(styles.OptionActive)
			group.value = name
		})
		group.row.AddChild(btn)
	}
	return group
}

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
