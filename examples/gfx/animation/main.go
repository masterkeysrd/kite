package main

import (
	"fmt"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/examples/gfx/demoutil"
	"github.com/masterkeysrd/kite/examples/gfx/internal/preview"
	"github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/style"
	"github.com/masterkeysrd/kite/gfx/ui"
	"github.com/masterkeysrd/kite/kitex"
)

const (
	moverDuration = 2 * time.Second
	moverSize     = 48
	moverGrown    = 72
	moverTravel   = 280

	raceDuration = 900 * time.Millisecond
	laneCount    = 5
	stepCount    = 5
	trackWidth   = 320
	dotSize      = 20
	raceTravel   = trackWidth - dotSize

	layerTravel     = 160
	slideDuration   = 600 * time.Millisecond
	pulseDuration   = 350 * time.Millisecond
	pulseIterations = 2
	pulseDimmed     = 0.25
	tintDuration    = 800 * time.Millisecond

	springOvershoot = 1.56
)

const (
	finishedIdle      = "Finished(): not started"
	finishedPending   = "Finished(): pending"
	finishedFulfilled = "Finished(): fulfilled"
	finishedRejected  = "Finished(): rejected (AbortError)"
	eventNone         = "Event: none yet"
	eventFinish       = "Event: finish"
	eventCancel       = "Event: cancel"
	raceReady         = "Press Race All to start every lane at once."
)

var monoStyle = style.S().FontFamily("monospace").FontSize(12)

// AnimationStyle holds the styles of App.
type AnimationStyle struct {
	Page, Eyebrow, Title, Summary style.Style
}

var animationStyle = AnimationStyle{
	Page: demoutil.PageStyle.
		Display(style.DisplayFlex).
		FlexDirection(style.FlexColumn).
		RowGap(16).
		OverflowY(style.OverflowAuto),
	Eyebrow: demoutil.EyebrowStyle,
	Title:   demoutil.TitleStyle,
	Summary: demoutil.SubtitleStyle,
}

// App showcases the Web Animations API on the GPU renderer.
var App = kitex.FC("AnimationApp", func(kitex.NoProps) kitex.Node {
	s := animationStyle

	return ui.Box.Style(s.Page,
		ui.Box(ui.BoxProps{},
			ui.Box.Style(s.Eyebrow,
				kitex.Text("WEB ANIMATIONS   /   GPU"),
			),
			ui.Box.Style(s.Title,
				kitex.Text("Animation"),
			),
			ui.Box.Style(s.Summary,
				kitex.Text("Keyframes, easing curves and composable layers via Element.Animate."),
			),
		),
		PlaybackCard(),
		EasingCard(),
		LayersCard(),
	)
})

// ActionStyle holds the styles of Action.
type ActionStyle struct {
	Primary, Quiet style.Style
}

var actionStyle = ActionStyle{
	Primary: demoutil.PrimaryButtonStyle,
	Quiet:   demoutil.QuietButtonStyle,
}

// ActionProps configures an Action.
type ActionProps struct {
	ID      string
	Label   string
	Primary bool
	OnPress func()
}

// Action is a push button in the primary or quiet look.
var Action = kitex.FC("Action", func(p ActionProps) kitex.Node {
	s := actionStyle

	look := s.Quiet
	if p.Primary {
		look = s.Primary
	}

	return ui.Button(ui.ButtonProps{ID: p.ID, Style: look, OnPress: p.OnPress},
		kitex.Text(p.Label),
	)
})

// ReadoutProps configures a Readout.
type ReadoutProps struct {
	ID   string
	Text string
}

// Readout is one line of live monospace status text.
var Readout = kitex.FC("Readout", func(p ReadoutProps) kitex.Node {
	return ui.Box(ui.BoxProps{ID: p.ID, Style: demoutil.MutedStyle.Merge(monoStyle)},
		kitex.Text(p.Text),
	)
})

// PlaybackStyle holds the styles of PlaybackCard.
type PlaybackStyle struct {
	Stage, Mover, Readouts style.Style
}

var playbackStyle = PlaybackStyle{
	Stage: demoutil.StageStyle.
		Display(style.DisplayFlex).
		AlignItems(style.AlignCenter).
		Height(style.Px(moverGrown + 24)),
	Mover: style.S().
		Width(style.Px(moverSize)).
		Height(style.Px(moverSize)).
		Background(demoutil.Accent).
		Border(style.BorderRounded(0, style.Transparent, 8)),
	Readouts: demoutil.ColumnStyle.RowGap(2),
}

// playbackReading is what the playback card reports.
type playbackReading struct {
	State    string
	Event    string
	Finished string
}

var idleReading = playbackReading{
	State:    "PlayState: idle",
	Event:    eventNone,
	Finished: finishedIdle,
}

// PlaybackCard drives one multi-stop animation with the playback controls.
var PlaybackCard = kitex.FC("PlaybackCard", func(kitex.NoProps) kitex.Node {
	s := playbackStyle

	moverRef := kitex.UseRef[*element.BoxElement](nil)
	animRef := kitex.UseRef[*animation.Animation](nil)
	reading, setReading := kitex.UseState(idleReading)
	rate, setRate := kitex.UseState(1.0)
	authored, setAuthored := kitex.UseState(s.Mover)

	update := func(eventText, finishedText string) {
		next := reading()
		next.State = "PlayState: " + playStateOf(animRef.Current)

		if eventText != "" {
			next.Event = eventText
		}
		if finishedText != "" {
			next.Finished = finishedText
		}

		setReading(next)
	}

	onFinish := func(dom.Event) {
		update(eventFinish, "")
	}

	onCancel := func(dom.Event) {
		update(eventCancel, "")
	}

	onFulfilled := func(*animation.Animation) {
		update("", finishedFulfilled)
	}

	onRejected := func(error) {
		update("", finishedRejected)
	}

	play := func() {
		mover := moverRef.Current
		if mover == nil {
			return
		}

		current := animRef.Current
		if current == nil {
			current = mover.Animate(moverKeyframes(), moverOptions())
			current.SetPlaybackRate(rate())
			current.AddEventListener(event.EventFinish, onFinish)
			current.AddEventListener(event.EventCancel, onCancel)
			animRef.Current = current
		} else {
			current.Play()
		}

		current.Finished().Then(onFulfilled, onRejected)
		update("", finishedPending)
	}

	pause := func() {
		if current := animRef.Current; current != nil {
			current.Pause()
			update("", "")
		}
	}

	reverse := func() {
		if current := animRef.Current; current != nil {
			current.Reverse()
			current.Finished().Then(onFulfilled, onRejected)
			update("", finishedPending)
		}
	}

	finish := func() {
		if current := animRef.Current; current != nil {
			current.Finish()
			update("", "")
		}
	}

	cancel := func() {
		if current := animRef.Current; current != nil {
			current.Cancel()
			update("", "")
		}
	}

	commit := func() {
		if current := animRef.Current; current != nil {
			current.CommitStyles()
			setAuthored(moverRef.Current.RawStyle())
			update("", "")
		}
	}

	setSpeed := func(value float64) {
		setRate(value)

		if current := animRef.Current; current != nil {
			current.SetPlaybackRate(value)
		}
	}

	half := func() {
		setSpeed(0.5)
	}

	normal := func() {
		setSpeed(1)
	}

	double := func() {
		setSpeed(2)
	}

	return demoutil.SectionCard.Props(demoutil.SectionCardProps{
		ID:    "card-playback",
		Title: "Keyframe playback",
		Tag:   "el.Animate",
		Note:  "Five stops with FillForwards",
	},
		ui.Box.Style(s.Stage,
			ui.Box(ui.BoxProps{ID: "mover", Style: authored(), Ref: moverRef}),
		),
		PlaybackButtons.Props(PlaybackButtonsProps{
			OnPlay:    play,
			OnPause:   pause,
			OnReverse: reverse,
			OnFinish:  finish,
			OnCancel:  cancel,
			OnCommit:  commit,
		}),
		ui.Box.Style(demoutil.ControlsStyle,
			demoutil.Chip.Props(demoutil.ChipProps{
				ID:      "pb-rate-half",
				Label:   "0.5×",
				Active:  rate() == 0.5,
				OnPress: half,
			}),
			demoutil.Chip.Props(demoutil.ChipProps{
				ID:      "pb-rate-normal",
				Label:   "1×",
				Active:  rate() == 1,
				OnPress: normal,
			}),
			demoutil.Chip.Props(demoutil.ChipProps{
				ID:      "pb-rate-double",
				Label:   "2×",
				Active:  rate() == 2,
				OnPress: double,
			}),
		),
		ui.Box.Style(s.Readouts,
			Readout.Props(ReadoutProps{ID: "pb-state", Text: reading().State}),
			Readout.Props(ReadoutProps{ID: "pb-event", Text: reading().Event}),
			Readout.Props(ReadoutProps{ID: "pb-finished", Text: reading().Finished}),
		),
	)
})

// PlaybackButtonsProps configures PlaybackButtons.
type PlaybackButtonsProps struct {
	OnPlay    func()
	OnPause   func()
	OnReverse func()
	OnFinish  func()
	OnCancel  func()
	OnCommit  func()
}

// PlaybackButtons is the row of Play, Pause, Reverse, Finish, Cancel and Commit.
var PlaybackButtons = kitex.FC("PlaybackButtons", func(p PlaybackButtonsProps) kitex.Node {
	return ui.Box.Style(demoutil.ControlsStyle,
		Action.Props(ActionProps{ID: "pb-play", Label: "Play", Primary: true, OnPress: p.OnPlay}),
		Action.Props(ActionProps{ID: "pb-pause", Label: "Pause", OnPress: p.OnPause}),
		Action.Props(ActionProps{ID: "pb-reverse", Label: "Reverse", OnPress: p.OnReverse}),
		Action.Props(ActionProps{ID: "pb-finish", Label: "Finish", OnPress: p.OnFinish}),
		Action.Props(ActionProps{ID: "pb-cancel", Label: "Cancel", OnPress: p.OnCancel}),
		Action.Props(ActionProps{ID: "pb-commit", Label: "Commit", OnPress: p.OnCommit}),
	)
})

// lane is one labeled easing of the race.
type lane struct {
	ID     string
	Label  string
	Easing animation.EasingFunction
}

var lanes = [laneCount]lane{
	{ID: "linear", Label: "Linear", Easing: animation.Linear},
	{ID: "ease", Label: "Ease", Easing: animation.Ease},
	{ID: "ease-in-out", Label: "EaseInOut", Easing: animation.EaseInOut},
	{
		ID:     "spring",
		Label:  "Spring",
		Easing: animation.CubicBezier(0.34, springOvershoot, 0.64, 1),
	},
	{ID: "steps", Label: "Steps(5)", Easing: animation.Steps(stepCount, animation.StepJumpEnd)},
}

// raceReading is what the easing card reports.
type raceReading struct {
	Finished int
	First    string
}

func (r raceReading) text() string {
	if r.Finished == 0 {
		return raceReady
	}

	return fmt.Sprintf("Finished %d/%d, first across the line: %s", r.Finished, laneCount, r.First)
}

// EasingStyle holds the styles of EasingCard.
type EasingStyle struct {
	Lanes style.Style
}

var easingStyle = EasingStyle{
	Lanes: demoutil.ColumnStyle,
}

// EasingCard races five easing curves over the same distance and duration.
var EasingCard = kitex.FC("EasingCard", func(kitex.NoProps) kitex.Node {
	s := easingStyle

	var dots [laneCount]kitex.Ref[*element.BoxElement]
	for i := range dots {
		dots[i] = kitex.UseRef[*element.BoxElement](nil)
	}

	result, setResult := kitex.UseState(raceReading{})

	arrive := func(label string) {
		next := result()
		if next.Finished == 0 {
			next.First = label
		}

		next.Finished++
		setResult(next)
	}

	clearLanes := func() {
		for _, dot := range dots {
			cancelAll(dot.Current)
		}
	}

	reset := func() {
		clearLanes()
		setResult(raceReading{})
	}

	race := func() {
		clearLanes()
		setResult(raceReading{})

		for i, entry := range lanes {
			dot := dots[i].Current
			if dot == nil {
				continue
			}

			anim := dot.Animate(raceKeyframes(), raceOptions(entry.Easing))
			anim.Finished().Then(func(*animation.Animation) {
				arrive(entry.Label)
			}, nil)
		}
	}

	return demoutil.SectionCard.Props(demoutil.SectionCardProps{
		ID:    "card-easing",
		Title: "Easing gallery",
		Tag:   "CubicBezier / Steps",
		Note:  "900 ms over the same distance",
	},
		ui.Box.Style(s.Lanes,
			kitex.Map(lanes[:], func(entry lane, index int) kitex.Node {
				return Track.Props(TrackProps{Key: entry.ID, Lane: entry, Dot: dots[index]})
			}),
		),
		ui.Box.Style(demoutil.ControlsStyle,
			Action.Props(ActionProps{
				ID:      "race-all",
				Label:   "Race All",
				Primary: true,
				OnPress: race,
			}),
			Action.Props(ActionProps{ID: "race-reset", Label: "Reset", OnPress: reset}),
		),
		Readout.Props(ReadoutProps{ID: "race-status", Text: result().text()}),
	)
})

// TrackStyle holds the styles of Track.
type TrackStyle struct {
	Row, Label, Track, Dot style.Style
}

var trackStyle = TrackStyle{
	Row: demoutil.RowStyle,
	Label: demoutil.MutedStyle.
		Width(style.Px(80)).
		FontSize(12),
	Track: style.S().
		Width(style.Px(trackWidth)).
		Padding(4).
		Background(demoutil.ControlBg).
		Border(style.BorderRounded(0, style.Transparent, 12)).
		Media(demoutil.DarkQuery, style.S().Background(demoutil.DarkControlBg)),
	Dot: style.S().
		Width(style.Px(dotSize)).
		Height(style.Px(dotSize)).
		Background(demoutil.Accent).
		Border(style.BorderRounded(0, style.Transparent, dotSize/2)).
		Media(demoutil.DarkQuery, style.S().Background(demoutil.Sky)),
}

// TrackProps configures a Track.
type TrackProps struct {
	Key  string
	Lane lane
	Dot  kitex.Ref[*element.BoxElement]
}

// Track is one horizontal race lane with the dot that runs along it.
var Track = kitex.FC("Track", func(p TrackProps) kitex.Node {
	s := trackStyle

	return ui.Box.Style(s.Row,
		ui.Box.Style(s.Label,
			kitex.Text(p.Lane.Label),
		),
		ui.Box.Style(s.Track,
			ui.Box(ui.BoxProps{ID: "dot-" + p.Lane.ID, Style: s.Dot, Ref: p.Dot}),
		),
	)
})

// LayersStyle holds the styles of LayersCard.
type LayersStyle struct {
	Stage, Tile style.Style
}

var tileAuthorStyle = style.S().
	Width(style.Px(120)).
	Height(style.Px(56)).
	Opacity(1).
	Background(demoutil.Accent).
	Color(demoutil.White).
	Padding(18, 0, 0, 14).
	Border(style.BorderRounded(0, style.Transparent, 10))

var layersStyle = LayersStyle{
	Stage: demoutil.StageStyle.Height(style.Px(80)),
	Tile:  tileAuthorStyle,
}

// LayersCard composes independent animations on one tile.
var LayersCard = kitex.FC("LayersCard", func(kitex.NoProps) kitex.Node {
	s := layersStyle

	tileRef := kitex.UseRef[*element.BoxElement](nil)
	active, setActive := kitex.UseState(0)

	count := func() {
		if tile := tileRef.Current; tile != nil {
			setActive(len(tile.GetAnimations()))
		}
	}

	onFinish := func(dom.Event) {
		count()
	}

	start := func(keyframes []animation.Keyframe[style.Style], timing animation.EffectTiming) {
		tile := tileRef.Current
		if tile == nil {
			return
		}

		anim := tile.Animate(keyframes, animation.KeyframeOptions{EffectTiming: timing})
		anim.AddEventListener(event.EventFinish, onFinish)
		count()
	}

	slide := func() {
		start(slideKeyframes(), slideTiming())
	}

	pulse := func() {
		start(pulseKeyframes(), pulseTiming())
	}

	tint := func() {
		start(tintKeyframes(), tintTiming())
	}

	cancelEvery := func() {
		cancelAll(tileRef.Current)
		count()
	}

	return demoutil.SectionCard.Props(demoutil.SectionCardProps{
		ID:    "card-layers",
		Title: "Concurrent layers",
		Tag:   "GetAnimations",
		Note:  "Layers never touch the author style",
	},
		ui.Box.Style(s.Stage,
			ui.Box(ui.BoxProps{ID: "layer-tile", Style: s.Tile, Ref: tileRef},
				kitex.Text("Target"),
			),
		),
		ui.Box.Style(demoutil.ControlsStyle,
			Action.Props(ActionProps{ID: "layer-slide", Label: "Slide", OnPress: slide}),
			Action.Props(ActionProps{ID: "layer-pulse", Label: "Pulse", OnPress: pulse}),
			Action.Props(ActionProps{ID: "layer-tint", Label: "Tint", OnPress: tint}),
			Action.Props(ActionProps{
				ID:      "layer-cancel",
				Label:   "Cancel All",
				OnPress: cancelEvery,
			}),
		),
		Readout.Props(ReadoutProps{
			ID:   "layer-count",
			Text: fmt.Sprintf("Active animations: %d", active()),
		}),
	)
})

// playStateOf names the play state of anim, or idle before one exists.
func playStateOf(anim *animation.Animation) string {
	if anim == nil {
		return animation.PlayStateIdle.String()
	}

	return anim.PlayState().String()
}

// cancelAll cancels every animation on el so its author style shows again.
func cancelAll(el *element.BoxElement) {
	if el == nil {
		return
	}

	for _, anim := range el.GetAnimations() {
		anim.Cancel()
	}
}

// moverKeyframes grows, recolors, rounds and slides the box over five stops.
func moverKeyframes() []animation.Keyframe[style.Style] {
	rounded := func(radius float32) style.Border {
		return style.BorderRounded(0, style.Transparent, radius)
	}

	return []animation.Keyframe[style.Style]{
		animation.At(0, style.S().
			Background(demoutil.Accent).
			Border(rounded(8)).
			Width(style.Px(moverSize)).
			Height(style.Px(moverSize)).
			Transform(style.TranslateX(style.Px(0)))),
		animation.At(0.25, style.S().
			Background(demoutil.Indigo).
			Border(rounded(24)).
			Width(style.Px(moverGrown)).
			Height(style.Px(moverGrown)).
			Transform(style.TranslateX(style.Px(moverTravel/4)))),
		animation.At(0.5, style.S().
			Background(demoutil.Coral).
			Border(rounded(moverGrown/2)).
			Width(style.Px(moverSize)).
			Height(style.Px(moverSize)).
			Transform(style.TranslateX(style.Px(moverTravel/2)))),
		animation.At(0.75, style.S().
			Background(demoutil.Warning).
			Border(rounded(24)).
			Width(style.Px(moverGrown)).
			Height(style.Px(moverGrown)).
			Transform(style.TranslateX(style.Px(moverTravel*3/4)))),
		animation.At(1, style.S().
			Background(demoutil.Success).
			Border(rounded(8)).
			Width(style.Px(moverSize)).
			Height(style.Px(moverSize)).
			Transform(style.TranslateX(style.Px(moverTravel)))),
	}
}

// moverOptions eases the playback and keeps its final frame.
func moverOptions() animation.KeyframeOptions {
	return animation.KeyframeOptions{
		ID: "mover",
		EffectTiming: animation.EffectTiming{
			Duration: moverDuration,
			Easing:   animation.EaseInOut,
			Fill:     animation.FillForwards,
		},
	}
}

// raceKeyframes moves a dot from the start of its track to the end.
func raceKeyframes() []animation.Keyframe[style.Style] {
	return animation.FromTo(
		style.S().Transform(style.TranslateX(style.Px(0))),
		style.S().Transform(style.TranslateX(style.Px(raceTravel))),
	)
}

// raceOptions runs one lane with its own easing and holds the finish line.
func raceOptions(easing animation.EasingFunction) animation.KeyframeOptions {
	return animation.KeyframeOptions{
		EffectTiming: animation.EffectTiming{
			Duration: raceDuration,
			Easing:   easing,
			Fill:     animation.FillForwards,
		},
	}
}

func slideKeyframes() []animation.Keyframe[style.Style] {
	return animation.FromTo(
		style.S().Transform(style.TranslateX(style.Px(0))),
		style.S().Transform(style.TranslateX(style.Px(layerTravel))),
	)
}

func slideTiming() animation.EffectTiming {
	return animation.EffectTiming{
		Duration: slideDuration,
		Easing:   animation.EaseInOut,
		Fill:     animation.FillForwards,
	}
}

func pulseKeyframes() []animation.Keyframe[style.Style] {
	return animation.FromTo(
		style.S().Opacity(1),
		style.S().Opacity(pulseDimmed),
	)
}

func pulseTiming() animation.EffectTiming {
	return animation.EffectTiming{
		Duration:   pulseDuration,
		Iterations: pulseIterations,
		Direction:  animation.DirectionAlternate,
		Easing:     animation.EaseInOut,
		Fill:       animation.FillForwards,
	}
}

func tintKeyframes() []animation.Keyframe[style.Style] {
	return animation.FromTo(
		style.S().Background(demoutil.Accent),
		style.S().Background(demoutil.Coral),
	)
}

func tintTiming() animation.EffectTiming {
	return animation.EffectTiming{
		Duration: tintDuration,
		Easing:   animation.Linear,
		Fill:     animation.FillForwards,
	}
}

func main() {
	preview.Run("Animation", 760, 900, App())
}
