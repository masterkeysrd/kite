package main

import (
	"fmt"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

const (
	// moverWidth and moverHeight size the animated box.
	moverWidth  = 80
	moverHeight = 36

	// moverStageHeight leaves room around the animated box.
	moverStageHeight = 56

	// moverTravel is how far the animated box slides, in px.
	moverTravel = 160

	// moverMidTravel is the slide distance at the middle keyframe.
	moverMidTravel = 90

	// moverDuration is how long one pass of the animation lasts.
	moverDuration = 2 * time.Second

	// moverMidOffset places the middle keyframe on the timeline.
	moverMidOffset = 0.5

	// moverDimOpacity and moverBrightOpacity are the keyframe opacities.
	moverDimOpacity    = 0.4
	moverBrightOpacity = 1.0
	moverEndOpacity    = 0.7

	// volumeMax and volumeStart bound the ARIA slider value.
	volumeMax   = 10
	volumeStart = 3

	animPlayStateIdle = "idle"
	animNoBanner      = "No animation yet — press Play."
	animEventFinish   = "finish event: animation reached its end"
	animEventCancel   = "cancel event: author style restored"
	ariaDisclosureID  = "aria-disclosure"
	ariaPanelID       = "aria-panel"
)

// AnimA11yStyle holds the styles of the Animations & A11y cards.
type AnimA11yStyle struct {
	Stage, Mover, Slider, Panel, Control style.Style
}

var animA11yStyle = newAnimA11yStyle()

func newAnimA11yStyle() AnimA11yStyle {
	return AnimA11yStyle{
		Stage: wellSurface.
			Height(style.Px(moverStageHeight)).
			Padding(10),
		Mover: style.S().
			Width(style.Px(moverWidth)).
			Height(style.Px(moverHeight)).
			Padding(8).
			FontSize(12).
			Background(demoutil.AccentSoft).
			Border(style.BorderRounded(2, demoutil.Accent, 8)).
			Media(darkQ, style.S().Background(demoutil.SkySoft)),
		Slider: wellSurface.
			Padding(8, 10).
			FontSize(12),
		Panel: wellSurface.
			Padding(8, 10).
			FontSize(12),
		Control: buttonStyle.Quiet,
	}
}

// AnimA11yTabProps configures AnimA11yTab.
type AnimA11yTabProps struct {
	Store *capabilitiesStore
}

// AnimA11yTab is the Animations & A11y workbench: the Web Animations API
// and the WAI-ARIA / screen reader surface.
var AnimA11yTab = kitex.FC("AnimA11yTab", func(p AnimA11yTabProps) kitex.Node {
	return kitex.Fragment(
		WebAnimationsCard.Props(WebAnimationsCardProps(p)),
		AriaCard.Props(AriaCardProps(p)),
	)
})

// animationReading is what the Web Animations card shows.
type animationReading struct {
	State  string
	Banner string
}

func (r animationReading) stateText() string {
	return "PlayState: " + r.State
}

// playStateOf names the play state of anim, or idle before one exists.
func playStateOf(anim *animation.Animation) string {
	if anim == nil {
		return animPlayStateIdle
	}

	return anim.PlayState().String()
}

// moverKeyframes slides and fades the box across three keyframes.
func moverKeyframes() []animation.Keyframe[style.Style] {
	return []animation.Keyframe[style.Style]{
		animation.At(0, style.S().
			Transform(style.TranslateX(style.Px(0))).
			Opacity(moverDimOpacity)),
		animation.At(moverMidOffset, style.S().
			Transform(style.TranslateX(style.Px(moverMidTravel))).
			Opacity(moverBrightOpacity)),
		animation.At(1, style.S().
			Transform(style.TranslateX(style.Px(moverTravel))).
			Opacity(moverEndOpacity)),
	}
}

// moverOptions eases the animation and keeps its final frame.
func moverOptions() animation.KeyframeOptions {
	return animation.KeyframeOptions{
		ID: "workbench-mover",
		EffectTiming: animation.EffectTiming{
			Duration: moverDuration,
			Easing:   animation.EaseInOut,
			Fill:     animation.FillForwards,
		},
	}
}

// WebAnimationsCardProps configures WebAnimationsCard.
type WebAnimationsCardProps struct {
	Store *capabilitiesStore
}

// WebAnimationsCard drives one Element.Animate animation with the playback
// controls and reports its play state and finish / cancel events.
var WebAnimationsCard = kitex.FC("WebAnimationsCard", func(p WebAnimationsCardProps) kitex.Node {
	s := animA11yStyle

	moverRef := kitex.UseRef[*element.BoxElement](nil)
	animRef := kitex.UseRef[*animation.Animation](nil)
	reading, setReading := kitex.UseState(animationReading{
		State:  animPlayStateIdle,
		Banner: animNoBanner,
	})

	report := func(banner string) {
		next := reading()
		next.State = playStateOf(animRef.Current)

		if banner != "" {
			next.Banner = banner
		}

		setReading(next)
	}

	onFinish := func(dom.Event) {
		report(animEventFinish)
		logAnimA11y(p.Store, "animation finished")
	}

	onCancel := func(dom.Event) {
		report(animEventCancel)
		logAnimA11y(p.Store, "animation canceled")
	}

	play := func() {
		mover := moverRef.Current
		if mover == nil {
			return
		}

		current := animRef.Current
		if current != nil && current.PlayState() != animation.PlayStateIdle {
			current.Play()
			report("play: running")

			return
		}

		started := mover.Animate(moverKeyframes(), moverOptions())
		started.AddEventListener(event.EventFinish, onFinish)
		started.AddEventListener(event.EventCancel, onCancel)
		animRef.Current = started
		report("play: started a new animation")
	}

	pause := func() {
		if current := animRef.Current; current != nil {
			current.Pause()
			report("pause")
		}
	}

	reverse := func() {
		if current := animRef.Current; current != nil {
			current.Reverse()
			report("reverse")
		}
	}

	finish := func() {
		if current := animRef.Current; current != nil {
			current.Finish()
			report("")
		}
	}

	cancel := func() {
		if current := animRef.Current; current != nil {
			current.Cancel()
			report("")
		}
	}

	commit := func() {
		if current := animRef.Current; current != nil {
			current.CommitStyles()
			report("committed styles into the author style")
		}
	}

	return Card.Props(CardProps{
		ID:    "card-anim-waapi",
		Title: "Web Animations",
		Tag:   Pill.Props(PillProps{Text: "WAAPI", Muted: true}),
	},
		ui.Box.Style(s.Stage,
			ui.Box(ui.BoxProps{ID: "anim-mover", Style: s.Mover, Ref: moverRef},
				kitex.Text("Animate"),
			),
		),
		ButtonRow.Props(kitex.NoProps{},
			Action.Props(ActionProps{
				ID:      "anim-play",
				Label:   "Play",
				Kind:    actionPrimary,
				OnPress: play,
			}),
			Action.Props(ActionProps{ID: "anim-pause", Label: "Pause", OnPress: pause}),
			Action.Props(ActionProps{ID: "anim-reverse", Label: "Reverse", OnPress: reverse}),
			Action.Props(ActionProps{ID: "anim-finish", Label: "Finish", OnPress: finish}),
			Action.Props(ActionProps{ID: "anim-cancel", Label: "Cancel", OnPress: cancel}),
			Action.Props(ActionProps{ID: "anim-commit", Label: "Commit", OnPress: commit}),
		),
		Readout.Props(ReadoutProps{ID: "anim-state", Text: reading().stateText()}),
		Banner.Props(BannerProps{ID: "anim-banner", Text: reading().Banner}),
	)
})

// ariaReading is what the WAI-ARIA card shows.
type ariaReading struct {
	Expanded  bool
	Pressed   bool
	Volume    int
	Announced int
	Last      string
	Summary   string
}

func (r ariaReading) lastText() string {
	if r.Last == "" {
		return "Last announcement: none yet"
	}

	return "Last announcement: " + r.Last
}

func ariaExpanded(open bool) dom.ExpandedState {
	if open {
		return dom.ExpandedTrue
	}

	return dom.ExpandedFalse
}

func ariaPressed(on bool) dom.PressedState {
	if on {
		return dom.PressedTrue
	}

	return dom.PressedFalse
}

// ariaSummary reads the live ARIA state back through dom.AriaOf. It is empty
// until all three elements are mounted.
func ariaSummary(
	disclosure, toggle *element.ButtonElement,
	slider *element.BoxElement,
) string {
	if disclosure == nil || toggle == nil || slider == nil {
		return ""
	}

	open := dom.AriaOf(disclosure)
	pressed := dom.AriaOf(toggle)
	level := dom.AriaOf(slider)

	return fmt.Sprintf(
		"AriaOf: expanded=%t pressed=%t value=%g/%g role=%s",
		open.Expanded == dom.ExpandedTrue,
		pressed.Pressed == dom.PressedTrue,
		level.ValueNow,
		level.ValueMax,
		level.Role,
	)
}

// AriaCardProps configures AriaCard.
type AriaCardProps struct {
	Store *capabilitiesStore
}

// AriaCard exposes a disclosure, a toggle button and a value control through
// ARIA props, announces messages to screen readers, and reads the state back
// with dom.AriaOf.
var AriaCard = kitex.FC("AriaCard", func(p AriaCardProps) kitex.Node {
	s := animA11yStyle

	disclosureRef := kitex.UseRef[*element.ButtonElement](nil)
	toggleRef := kitex.UseRef[*element.ButtonElement](nil)
	sliderRef := kitex.UseRef[*element.BoxElement](nil)
	reading, setReading := kitex.UseState(ariaReading{Volume: volumeStart})

	kitex.UseLayoutEffectEveryRender(func() {
		summary := ariaSummary(disclosureRef.Current, toggleRef.Current, sliderRef.Current)

		current := reading()
		if summary == "" || summary == current.Summary {
			return
		}

		current.Summary = summary
		setReading(current)
	})

	state := reading()

	disclosureAria := dom.AriaProps{
		Expanded: ariaExpanded(state.Expanded),
		Controls: ariaPanelID,
	}
	toggleAria := dom.AriaProps{Pressed: ariaPressed(state.Pressed)}
	sliderAria := dom.AriaProps{
		Value: dom.AriaRange{
			Set: true,
			Now: float64(state.Volume),
			Min: 0,
			Max: volumeMax,
		},
		ValueText: fmt.Sprintf("%d of %d", state.Volume, volumeMax),
	}

	toggleDisclosure := func() {
		next := reading()
		next.Expanded = !next.Expanded
		setReading(next)
		logAnimA11y(p.Store, fmt.Sprintf("aria-expanded -> %t", next.Expanded))
	}

	togglePressed := func() {
		next := reading()
		next.Pressed = !next.Pressed
		setReading(next)
		logAnimA11y(p.Store, fmt.Sprintf("aria-pressed -> %t", next.Pressed))
	}

	louder := func() {
		next := reading()
		next.Volume = min(next.Volume+1, volumeMax)
		setReading(next)
	}

	quieter := func() {
		next := reading()
		next.Volume = max(next.Volume-1, 0)
		setReading(next)
	}

	announce := func() {
		toggle := toggleRef.Current
		if toggle == nil {
			return
		}

		next := reading()
		next.Announced++
		next.Last = fmt.Sprintf("#%d, volume is %d", next.Announced, next.Volume)

		toggle.OwnerDocument().AriaNotify(next.Last, dom.AriaNotifyOptions{})
		setReading(next)
		logAnimA11y(p.Store, "announced "+next.Last)
	}

	return Card.Props(CardProps{
		ID:    "card-anim-aria",
		Title: "WAI-ARIA & Screen Reader",
		Tag:   Pill.Props(PillProps{Text: "A11y", Muted: true}),
	},
		ButtonRow.Props(kitex.NoProps{},
			ui.Button(ui.ButtonProps{
				ID:      ariaDisclosureID,
				Style:   s.Control,
				Aria:    disclosureAria,
				OnPress: toggleDisclosure,
				Ref:     disclosureRef,
			},
				kitex.Text("Details"),
			),
			ui.Button(ui.ButtonProps{
				ID:      "aria-toggle",
				Style:   s.Control,
				Aria:    toggleAria,
				OnPress: togglePressed,
				Ref:     toggleRef,
			},
				kitex.Text("Mute"),
			),
		),
		kitex.If(state.Expanded, func() kitex.Node {
			return ui.Box(ui.BoxProps{ID: ariaPanelID, Style: s.Panel},
				kitex.Text("Disclosure content is visible to assistive technology."),
			)
		}),
		ui.Box(ui.BoxProps{
			ID:              "aria-slider",
			Role:            string(dom.RoleSlider),
			AccessibleLabel: "Volume",
			Aria:            sliderAria,
			Style:           s.Slider,
			Ref:             sliderRef,
		},
			kitex.Text(fmt.Sprintf("Volume %d / %d", state.Volume, volumeMax)),
		),
		ButtonRow.Props(kitex.NoProps{},
			Action.Props(ActionProps{ID: "aria-quieter", Label: "Quieter", OnPress: quieter}),
			Action.Props(ActionProps{ID: "aria-louder", Label: "Louder", OnPress: louder}),
			Action.Props(ActionProps{
				ID:      "aria-announce",
				Label:   "Announce",
				Kind:    actionPrimary,
				OnPress: announce,
			}),
		),
		Readout.Props(ReadoutProps{ID: "aria-state", Text: state.Summary}),
		Readout.Props(ReadoutProps{ID: "aria-announcement", Text: state.lastText()}),
	)
})

func logAnimA11y(store *capabilitiesStore, line string) {
	if store != nil {
		store.log("Animations & A11y: " + line)
	}
}
