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
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/ports/tui"
	"github.com/masterkeysrd/kite/ports/tui/backend/uv"
	el "github.com/masterkeysrd/kite/ports/tui/element"
	st "github.com/masterkeysrd/kite/ports/tui/style"
)

type Styles struct {
	TargetBox      st.Style
	Stage          st.Style
	Title          st.Style
	Hint           st.Style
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
	Root           st.Style
}

var styles = Styles{
	TargetBox: st.S().
		Padding(0, 2).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Cells(20)).
		Height(st.Cells(3)).
		Border(st.DoubleBorder().Color(st.RGB(220, 220, 220))).
		Background(st.RGB(138, 43, 226)).
		Foreground(color.White).
		Bold(true),

	Stage: st.S().
		Display(st.DisplayFlex).
		JustifyContent(st.JustifyCenter).
		AlignItems(st.AlignCenter).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Border(st.SingleBorder().Color(st.RGB(60, 60, 70))).
		Background(st.RGB(20, 20, 25)),

	Title: st.S().
		Foreground(st.RGB(0, 255, 200)).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	Hint: st.S().
		Margin(0, 0, 1, 0).
		Foreground(st.RGB(148, 163, 184)).
		TextAlign(st.TextAlignCenter),

	SectionLabel: st.S().
		Margin(0, 0, 0, 1).
		Bold(true),

	ButtonRow: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		FlexWrap(st.FlexWrapOn).
		Gap(1, 1).
		Margin(0, 0, 1, 0),

	Option: st.S().
		Padding(0, 1).
		Border(st.SingleBorder().Color(st.RGB(70, 70, 80))).
		Background(st.RGB(35, 35, 45)).
		Foreground(st.RGB(200, 200, 200)).
		Focus(st.S().
			Background(st.RGB(50, 50, 65)).
			Foreground(color.White).
			Border(st.SingleBorder().Color(st.RGB(255, 165, 0)))),

	OptionActive: st.S().
		Padding(0, 1).
		Border(st.SingleBorder().Color(st.RGB(0, 255, 200))).
		Background(st.RGB(0, 200, 150)).
		Foreground(color.Black),

	Trigger: st.S().
		Margin(1, 0, 1, 0).
		Padding(0, 3).
		Border(st.DoubleBorder().Color(st.RGB(255, 120, 0))).
		Background(st.RGB(255, 69, 0)).
		Foreground(color.White).
		Bold(true).
		TextAlign(st.TextAlignCenter).
		Focus(st.S().
			Background(st.RGB(255, 99, 71)).
			Border(st.DoubleBorder().Color(st.RGB(255, 215, 0)))),

	TriggerBusy: st.S().
		Margin(1, 0, 1, 0).
		Padding(0, 3).
		Border(st.DoubleBorder().Color(st.RGB(90, 90, 100))).
		Background(st.RGB(60, 60, 70)).
		Foreground(st.RGB(150, 150, 150)).
		Bold(true).
		TextAlign(st.TextAlignCenter),

	Spacer: st.S().
		Flex(1),

	StatusText: st.S().
		Foreground(st.RGB(255, 200, 0)).
		Bold(true),

	Sidebar: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Cells(50)).
		Height(st.Percent(100)).
		Padding(1, 2).
		Border(st.SingleBorder().Color(st.RGB(80, 80, 90))).
		Background(st.RGB(25, 25, 35)),

	Separator: st.S().
		Width(st.Cells(2)),

	StageContainer: st.S().
		Display(st.DisplayFlex).
		Flex(1).
		Height(st.Percent(100)),

	MainLayout: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexRow).
		JustifyContent(st.JustifyBetween).
		Flex(1).
		Width(st.Percent(100)),

	Root: st.S().
		Display(st.DisplayFlex).
		FlexDirection(st.FlexColumn).
		Width(st.Percent(100)).
		Height(st.Percent(100)).
		Padding(1, 2).
		Background(st.RGB(15, 15, 20)),
}

func App() dom.Element {
	var (
		target *el.BoxElement
		runBtn *el.ButtonElement
		status *el.BoxElement
	)

	easing := newChoiceGroup("EaseInOutCubic", "Linear", "EaseInQuad", "EaseOutQuad", "EaseInOutCubic")
	duration := newChoiceGroup("1s", "500ms", "1s", "2s", "3s")
	property := newChoiceGroup("All", "Width", "Height", "Color", "All")
	forward := true

	root := el.Box(styles.Root,
		el.Box(styles.Title, "⚡ KITE INTERACTIVE ANIMATION SHOWCASE ⚡"),
		el.Box(styles.Hint,
			"Choose easing, duration & property, then click ▶ Run Animation (or Tab + Space/Enter)",
		),
		el.Box(styles.MainLayout,
			el.Box(styles.Sidebar,
				el.Box(styles.SectionLabel, "Easing Function:"),
				easing.row,
				el.Box(styles.SectionLabel, "Duration:"),
				duration.row,
				el.Box(styles.SectionLabel, "Animate Property:"),
				property.row,
				el.Button(styles.Trigger, triggerLabel(forward)).Ref(&runBtn),
				el.Box(styles.Spacer),
				el.Box(styles.StatusText, "Status: Idle (At Start)").Ref(&status),
			),
			el.Box(styles.Separator),
			el.Box(styles.StageContainer,
				el.Box(styles.Stage,
					el.Box(styles.TargetBox, "Kite Engine").Ref(&target),
				),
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

	root.OnDisconnect(func() {
		if activePlayback != nil {
			activePlayback.Cancel()
			activePlayback = nil
			setRunning(false)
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
		return "▶ Run Animation (Forward)"
	}
	return "◀ Run Animation (Reverse)"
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

	eng := tui.New(b)

	eng.Mount(demoutil.WithExitBar(App(),
		demoutil.H("Tab / Shift+Tab", "focus"),
		demoutil.H("Space / Enter", "select or run"),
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
