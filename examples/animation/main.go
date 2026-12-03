package main

import (
	"context"
	"errors"
	"fmt"
	"image/color"
	"os"
	"slices"
	"time"

	"github.com/masterkeysrd/kite/animation"
	"github.com/masterkeysrd/kite/backend/uv"
	"github.com/masterkeysrd/kite/devtools"
	"github.com/masterkeysrd/kite/dom"
	"github.com/masterkeysrd/kite/element"
	"github.com/masterkeysrd/kite/engine"
	"github.com/masterkeysrd/kite/examples/demoutil"
	"github.com/masterkeysrd/kite/style"
)

var (
	stageStyle = style.S().
			Display(style.DisplayFlex).
			JustifyContent(style.JustifyCenter).
			AlignItems(style.AlignCenter).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Border(style.SingleBorder().Color(style.RGB(60, 60, 70))).
			Background(style.RGB(20, 20, 25))

	titleStyle = style.S().
			Foreground(style.RGB(0, 255, 200)).
			Bold(true).
			TextAlign(style.TextAlignCenter)

	hintStyle = style.S().
			Margin(0, 0, 1, 0).
			Foreground(style.RGB(148, 163, 184)).
			TextAlign(style.TextAlignCenter)

	sectionLabelStyle = style.S().
				Margin(0, 0, 0, 1).
				Bold(true)

	buttonRowStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			FlexWrap(style.FlexWrapOn).
			Gap(1, 1).
			Margin(0, 0, 1, 0)

	spacerStyle = style.S().Flex(1)

	statusTextStyle = style.S().
			Foreground(style.RGB(255, 200, 0)).
			Bold(true)

	sidebarStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Width(style.Cells(50)).
			Height(style.Percent(100)).
			Padding(1, 2).
			Border(style.SingleBorder().Color(style.RGB(80, 80, 90))).
			Background(style.RGB(25, 25, 35))

	separatorStyle = style.S().Width(style.Cells(2))

	stageContainerStyle = style.S().
				Display(style.DisplayFlex).
				Flex(1).
				Height(style.Percent(100))

	mainLayoutStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexRow).
			JustifyContent(style.JustifyBetween).
			Flex(1).
			Width(style.Percent(100))

	rootStyle = style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Padding(1, 2).
			Background(style.RGB(15, 15, 20))
)

// GroupAnimator runs multiple animations in parallel.
type GroupAnimator struct {
	Animators  []animation.Animator
	OnComplete func()
}

var _ animation.Animator = (*GroupAnimator)(nil)

func (g *GroupAnimator) Tick(dt time.Duration) bool {
	allFinished := true
	for i, v := range slices.Backward(g.Animators) {
		if v.Tick(dt) {
			g.Animators = append(g.Animators[:i], g.Animators[i+1:]...)
		} else {
			allFinished = false
		}
	}
	if allFinished {
		if g.OnComplete != nil {
			g.OnComplete()
		}
		return true
	}
	return false
}

// App constructs the portable interactive animation showcase UI tree.
func App() dom.Element {
	selectedEasing := animation.EaseInOutCubic
	selectedEasingName := "EaseInOutCubic"
	selectedDuration := 1 * time.Second
	selectedDurationName := "1s"
	selectedPropertyName := "All"

	targetWidth := 20
	targetHeight := 3
	var targetColor color.Color = style.RGB(138, 43, 226)

	isAnimating := false
	forward := true

	easingBtns := make(map[string]*element.ButtonElement)
	durationBtns := make(map[string]*element.ButtonElement)
	propertyBtns := make(map[string]*element.ButtonElement)

	var triggerBtn *element.ButtonElement
	var activePlayback *animation.Playback

	statusText := element.Text("Status: Idle (At Start)")
	targetBox := element.Box("  Kite Engine  ")

	updateTargetStyle := func() {
		targetBox.Style(
			style.S().
				JustifyContent(style.JustifyCenter).
				AlignItems(style.AlignCenter).
				Width(style.Cells(targetWidth)).
				Height(style.Cells(targetHeight)).
				Border(style.DoubleBorder().Color(style.RGB(220, 220, 220))).
				Background(targetColor).
				Foreground(color.White).
				Bold(true),
		)
		if doc := targetBox.OwnerDocument(); doc != nil {
			if host := doc.Terminal(); host != nil {
				host.Window().RequestFrame()
			}
		}
	}

	refreshControls := func() {
		for name, btn := range easingBtns {
			applyButtonStyle(btn, name == selectedEasingName)
		}
		for name, btn := range durationBtns {
			applyButtonStyle(btn, name == selectedDurationName)
		}
		for name, btn := range propertyBtns {
			applyButtonStyle(btn, name == selectedPropertyName)
		}
		applyTriggerButtonStyle(triggerBtn, isAnimating)
	}

	easings := []struct {
		name string
		fn   animation.EasingFunction
	}{
		{"Linear", animation.Linear},
		{"EaseInQuad", animation.EaseInQuad},
		{"EaseOutQuad", animation.EaseOutQuad},
		{"EaseInOutCubic", animation.EaseInOutCubic},
	}
	for _, es := range easings {
		name := es.name
		fn := es.fn
		btn := element.Button(" " + name + " ")
		btn.OnPress(func() {
			if isAnimating {
				return
			}
			selectedEasing = fn
			selectedEasingName = name
			refreshControls()
		})
		easingBtns[name] = btn
	}

	durations := []struct {
		name string
		val  time.Duration
	}{
		{"500ms", 500 * time.Millisecond},
		{"1s", 1 * time.Second},
		{"2s", 2 * time.Second},
		{"3s", 3 * time.Second},
	}
	for _, d := range durations {
		name := d.name
		val := d.val
		btn := element.Button(" " + name + " ")
		btn.OnPress(func() {
			if isAnimating {
				return
			}
			selectedDuration = val
			selectedDurationName = name
			refreshControls()
		})
		durationBtns[name] = btn
	}

	properties := []string{"Width", "Height", "Color", "All"}
	for _, p := range properties {
		name := p
		btn := element.Button(" " + name + " ")
		btn.OnPress(func() {
			if isAnimating {
				return
			}
			selectedPropertyName = name
			refreshControls()
		})
		propertyBtns[name] = btn
	}

	triggerBtn = element.Button(triggerLabel(forward))
	triggerBtn.OnPress(func() {
		if isAnimating {
			return
		}
		doc := targetBox.OwnerDocument()
		if doc == nil || doc.Terminal() == nil {
			return
		}

		isAnimating = true
		triggerBtn.SetData(" Animating... ")
		refreshControls()

		var anims []animation.Animator

		if selectedPropertyName == "Width" || selectedPropertyName == "All" {
			start, end := 20, 60
			if !forward {
				start, end = 60, 20
			}
			wTween := animation.Int(start, end, selectedDuration, func(w int) {
				targetWidth = w
				updateTargetStyle()
			}).Ease(selectedEasing)
			anims = append(anims, wTween)
		}

		if selectedPropertyName == "Height" || selectedPropertyName == "All" {
			start, end := 3, 10
			if !forward {
				start, end = 10, 3
			}
			hTween := animation.Int(start, end, selectedDuration, func(h int) {
				targetHeight = h
				updateTargetStyle()
			}).Ease(selectedEasing)
			anims = append(anims, hTween)
		}

		if selectedPropertyName == "Color" || selectedPropertyName == "All" {
			c1 := style.RGB(138, 43, 226)
			c2 := style.RGB(0, 206, 209)
			start, end := c1, c2
			if !forward {
				start, end = c2, c1
			}
			cTween := animation.Color(
				start,
				end,
				selectedDuration,
				func(c color.Color) {
					targetColor = c
					updateTargetStyle()
				},
			).Ease(selectedEasing)
			anims = append(anims, cTween)
		}

		statusText.SetData(fmt.Sprintf(
			"Status: Animating (%s, %s, %s)",
			selectedPropertyName,
			selectedEasingName,
			selectedDurationName,
		))

		group := &GroupAnimator{
			Animators: anims,
			OnComplete: func() {
				activePlayback = nil
				isAnimating = false
				forward = !forward
				if !targetBox.IsConnected() {
					return
				}
				triggerBtn.SetData(triggerLabel(forward))
				statusText.SetData(fmt.Sprintf(
					"Status: Idle (At %s)",
					targetStateName(forward),
				))
				refreshControls()
			},
		}

		activePlayback = animation.Play(doc.Terminal().Window(), group)
	})

	updateTargetStyle()
	refreshControls()

	stage := element.Box(targetBox).Style(stageStyle)

	root := element.Box(
		element.Box(" ⚡ KITE INTERACTIVE ANIMATION SHOWCASE ⚡ ").Style(titleStyle),
		element.Box(
			"Choose easing, duration & property, then click ▶ Run Animation (or Tab + Space/Enter)",
		).Style(hintStyle),

		element.Box(
			element.Box(
				element.Box("Easing Function:").Style(sectionLabelStyle),
				element.Box(
					easingBtns["Linear"],
					easingBtns["EaseInQuad"],
					easingBtns["EaseOutQuad"],
					easingBtns["EaseInOutCubic"],
				).Style(buttonRowStyle),

				element.Box("Duration:").Style(sectionLabelStyle),
				element.Box(
					durationBtns["500ms"],
					durationBtns["1s"],
					durationBtns["2s"],
					durationBtns["3s"],
				).Style(buttonRowStyle),

				element.Box("Animate Property:").Style(sectionLabelStyle),
				element.Box(
					propertyBtns["Width"],
					propertyBtns["Height"],
					propertyBtns["Color"],
					propertyBtns["All"],
				).Style(buttonRowStyle),

				triggerBtn,

				element.Box("").Style(spacerStyle),

				element.Box(statusText).Style(statusTextStyle),
			).Style(sidebarStyle),

			element.Box("").Style(separatorStyle),

			element.Box(stage).Style(stageContainerStyle),
		).Style(mainLayoutStyle),
	).Style(rootStyle)

	root.OnDisconnect(func() {
		if activePlayback != nil {
			activePlayback.Cancel()
			activePlayback = nil
		}
		isAnimating = false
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
				demoutil.H("Tab / Shift+Tab", "focus"),
				demoutil.H("Space / Enter", "select or run"),
				demoutil.H("q / Ctrl+C", "quit"),
			),
		).Style(style.S().Padding(0, 2)),
	).Style(
		style.S().
			Display(style.DisplayFlex).
			FlexDirection(style.FlexColumn).
			Width(style.Percent(100)).
			Height(style.Percent(100)).
			Background(style.RGB(15, 15, 20)),
	)

	eng.Mount(root)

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

func applyButtonStyle(btn *element.ButtonElement, selected bool) {
	bg := style.RGB(35, 35, 45)
	fg := style.RGB(200, 200, 200)
	borderCol := style.RGB(70, 70, 80)

	if selected {
		bg = style.RGB(0, 200, 150)
		fg = color.Black
		borderCol = style.RGB(0, 255, 200)
	}

	buttonStyle := style.S().
		Padding(0, 1).
		Border(style.SingleBorder().Color(borderCol)).
		Background(bg).
		Foreground(fg)

	if !selected {
		buttonStyle = buttonStyle.Focus(
			style.S().
				Background(style.RGB(50, 50, 65)).
				Foreground(color.White).
				Border(style.SingleBorder().Color(style.RGB(255, 165, 0))),
		)
	}

	btn.Style(buttonStyle)
}

func applyTriggerButtonStyle(btn *element.ButtonElement, animating bool) {
	bg := style.RGB(255, 69, 0)
	fg := color.Color(color.White)
	borderCol := style.RGB(255, 120, 0)

	if animating {
		bg = style.RGB(60, 60, 70)
		fg = style.RGB(150, 150, 150)
		borderCol = style.RGB(90, 90, 100)
	}

	buttonStyle := style.S().
		Margin(1, 0, 1, 0).
		Padding(0, 3).
		Border(style.DoubleBorder().Color(borderCol)).
		Background(bg).
		Foreground(fg).
		Bold(true).
		TextAlign(style.TextAlignCenter)

	if !animating {
		buttonStyle = buttonStyle.Focus(
			style.S().
				Background(style.RGB(255, 99, 71)).
				Border(style.DoubleBorder().Color(style.RGB(255, 215, 0))),
		)
	}

	btn.Style(buttonStyle)
}

func triggerLabel(forward bool) string {
	if forward {
		return " ▶ Run Animation (Forward) "
	}
	return " ◀ Run Animation (Reverse) "
}

func targetStateName(forward bool) string {
	if forward {
		return "Start"
	}
	return "End"
}
