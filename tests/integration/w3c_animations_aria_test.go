package integration_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/a11y"
	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/dom/domtest"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/promise"
	g "github.com/masterkeysrd/kite/gfx/element"
	"github.com/masterkeysrd/kite/gfx/gfxtest"
	gstyle "github.com/masterkeysrd/kite/gfx/style"
	s "github.com/masterkeysrd/kite/term/element"
	tstyle "github.com/masterkeysrd/kite/term/style"
	"github.com/masterkeysrd/kite/term/termtest"
)

const (
	// w3caSecond is the duration every animation scenario runs for.
	w3caSecond = time.Second

	// w3caAuthorWidth is the width the author style declares, in px on GFX
	// and cells in the terminal.
	w3caAuthorWidth = 10

	// w3caEndWidth is the width the animations end at.
	w3caEndWidth = 100

	// w3caAuthorOpacity is the GFX author opacity the tint animation hides.
	w3caAuthorOpacity = 0.9

	// w3caWidthTolerance absorbs easing rounding in width comparisons.
	w3caWidthTolerance = 0.5

	// w3caTermCols and w3caTermRows size the terminal harness.
	w3caTermCols = 60
	w3caTermRows = 10
)

// w3caTarget is one animated box behind port-neutral operations.
type w3caTarget struct {
	el           dom.Element
	animateWidth func(
		stops []float32,
		opts animation.KeyframeOptions,
	) *animation.Animation
	animateTint func(opts animation.KeyframeOptions) *animation.Animation
	width       func() float32
	tinted      func() bool
	animations  func() []*animation.Animation
}

// w3caPort is one port's stepped harness for the animation scenarios.
type w3caPort struct {
	name  string
	doc   dom.Document
	step  func(d time.Duration)
	flush func()
	box   func() w3caTarget
}

// forEachAnimPort runs fn as a subtest on a fresh harness of every port.
func forEachAnimPort(t *testing.T, fn func(t *testing.T, p w3caPort)) {
	t.Helper()

	for _, build := range []func(t *testing.T) w3caPort{newW3caTerm, newW3caGfx} {
		p := build(t)
		t.Run(p.name, func(t *testing.T) { fn(t, p) })
	}
}

func newW3caGfx(t *testing.T) w3caPort {
	env := gfxtest.New(t, gfxtest.Config{
		Headless: gfxtest.WindowConfig{Start: time.Unix(1, 0)},
	})
	t.Cleanup(env.Close)

	author := gstyle.S().
		Width(gstyle.Px(w3caAuthorWidth)).
		Opacity(w3caAuthorOpacity)

	return w3caPort{
		name: "gfx",
		doc:  env.Window.Body().OwnerDocument(),
		step: func(d time.Duration) {
			env.Window.Driver.Advance(d)
			env.Flush()
		},
		flush: env.Flush,
		box: func() w3caTarget {
			el := g.Box(author)
			env.Window.Body().AppendChild(el)
			env.Flush()

			return w3caTarget{
				el: el,
				animateWidth: func(
					stops []float32,
					opts animation.KeyframeOptions,
				) *animation.Animation {
					frames := make([]animation.Keyframe[gstyle.Style], 0, len(stops))
					for _, stop := range stops {
						frames = append(frames, animation.Key(gstyle.S().Width(gstyle.Px(stop))))
					}

					return el.Animate(frames, opts)
				},
				animateTint: func(opts animation.KeyframeOptions) *animation.Animation {
					frames := animation.FromTo(
						gstyle.S().Opacity(0.2),
						gstyle.S().Opacity(1),
					)

					return el.Animate(frames, opts)
				},
				width: func() float32 {
					return el.RawStyle().WidthOpt().Value().PxValue()
				},
				tinted: func() bool {
					return el.RawStyle().OpacityOpt().Value() != w3caAuthorOpacity
				},
				animations: el.GetAnimations,
			}
		},
	}
}

func newW3caTerm(t *testing.T) w3caPort {
	clock := termtest.NewClock(time.Unix(1, 0))
	env := termtest.New(t, termtest.Config{
		Width:  w3caTermCols,
		Height: w3caTermRows,
		Clock:  clock,
	})
	t.Cleanup(env.Close)

	author := tstyle.S().Width(tstyle.Cells(w3caAuthorWidth)).Bold(true)

	return w3caPort{
		name: "term",
		doc:  env.Document(),
		step: func(d time.Duration) {
			clock.Advance(d)
			env.Flush()
		},
		flush: env.Flush,
		box: func() w3caTarget {
			el := s.Box(author)
			env.Mount(el)
			env.Flush()

			return w3caTarget{
				el: el,
				animateWidth: func(
					stops []float32,
					opts animation.KeyframeOptions,
				) *animation.Animation {
					frames := make([]animation.Keyframe[tstyle.Style], 0, len(stops))
					for _, stop := range stops {
						frames = append(
							frames,
							animation.Key(tstyle.S().Width(tstyle.Cells(int(stop)))),
						)
					}

					return el.Animate(frames, opts)
				},
				animateTint: func(opts animation.KeyframeOptions) *animation.Animation {
					frames := animation.FromTo(
						tstyle.S().Background(tstyle.RGB(255, 0, 0)),
						tstyle.S().Background(tstyle.RGB(0, 0, 255)),
					)

					return el.Animate(frames, opts)
				},
				width: func() float32 {
					return float32(el.RawStyle().WidthOpt().Value().CellsValue())
				},
				tinted: func() bool {
					return el.RawStyle().BackgroundOpt().IsSet()
				},
				animations: el.GetAnimations,
			}
		},
	}
}

// w3caOptions wraps timing in keyframe options.
func w3caOptions(timing animation.EffectTiming) animation.KeyframeOptions {
	return animation.KeyframeOptions{EffectTiming: timing}
}

// w3caLinear is a one second linear timing with the given fill.
func w3caLinear(fill animation.FillMode) animation.EffectTiming {
	return animation.EffectTiming{
		Duration: w3caSecond,
		Easing:   animation.Linear,
		Fill:     fill,
	}
}

// w3caRise is the keyframe stops of a width that grows to its end value.
var w3caRise = []float32{0, w3caEndWidth}

// requireWidth fails the test unless the animated width is within tolerance.
func (tg w3caTarget) requireWidth(t *testing.T, want float32) {
	t.Helper()

	if got := tg.width(); math.Abs(float64(got-want)) > w3caWidthTolerance {
		t.Fatalf("width = %v, want %v", got, want)
	}
}

// w3caSettled reports whether p settled, and with which error.
func w3caSettled(p *promise.Promise[*animation.Animation]) (bool, error) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := p.Await(ctx)
	if errors.Is(err, context.Canceled) {
		return false, nil
	}

	return true, err
}

func TestW3CAnimationKeyframesAndEasings(t *testing.T) {
	type sample struct {
		step time.Duration
		want float32
	}

	tests := []struct {
		name    string
		stops   []float32
		timing  animation.EffectTiming
		samples []sample
	}{
		{
			name:   "multi-stop linear",
			stops:  []float32{0, 80, 40},
			timing: w3caLinear(animation.FillForwards),
			samples: []sample{
				{step: 250 * time.Millisecond, want: 40},
				{step: 250 * time.Millisecond, want: 80},
				{step: 250 * time.Millisecond, want: 60},
			},
		},
		{
			name:  "cubic-bezier ease-in-out",
			stops: w3caRise,
			timing: animation.EffectTiming{
				Duration: w3caSecond,
				Easing:   animation.CubicBezier(0.42, 0, 0.58, 1),
				Fill:     animation.FillForwards,
			},
			samples: []sample{
				{step: 500 * time.Millisecond, want: 50},
				{step: 500 * time.Millisecond, want: w3caEndWidth},
			},
		},
		{
			name:  "steps jump-end",
			stops: w3caRise,
			timing: animation.EffectTiming{
				Duration: w3caSecond,
				Easing:   animation.Steps(4, animation.StepJumpEnd),
				Fill:     animation.FillForwards,
			},
			samples: []sample{
				{step: 300 * time.Millisecond, want: 25},
				{step: 300 * time.Millisecond, want: 50},
				{step: 400 * time.Millisecond, want: w3caEndWidth},
			},
		},
		{
			name:  "steps jump-start",
			stops: w3caRise,
			timing: animation.EffectTiming{
				Duration: w3caSecond,
				Easing:   animation.Steps(4, animation.StepJumpStart),
				Fill:     animation.FillForwards,
			},
			samples: []sample{
				{step: 300 * time.Millisecond, want: 50},
			},
		},
		{
			name:  "alternate iterations",
			stops: w3caRise,
			timing: animation.EffectTiming{
				Duration:   w3caSecond,
				Easing:     animation.Linear,
				Iterations: 2,
				Direction:  animation.DirectionAlternate,
				Fill:       animation.FillForwards,
			},
			samples: []sample{
				{step: 500 * time.Millisecond, want: 50},
				{step: 750 * time.Millisecond, want: 75},
				{step: 250 * time.Millisecond, want: 50},
				{step: w3caSecond, want: 0},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			forEachAnimPort(t, func(t *testing.T, p w3caPort) {
				target := p.box()
				target.animateWidth(tc.stops, w3caOptions(tc.timing))
				p.flush()

				for _, sm := range tc.samples {
					p.step(sm.step)
					target.requireWidth(t, sm.want)
				}
			})
		})
	}
}

func TestW3CAnimationFillModes(t *testing.T) {
	tests := []struct {
		name     string
		fill     animation.FillMode
		want     float32
		wantLive int
	}{
		{name: "none restores author style", fill: animation.FillNone, want: w3caAuthorWidth},
		{
			name:     "forwards keeps the final frame",
			fill:     animation.FillForwards,
			want:     w3caEndWidth,
			wantLive: 1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			forEachAnimPort(t, func(t *testing.T, p w3caPort) {
				target := p.box()
				anim := target.animateWidth(w3caRise, w3caOptions(w3caLinear(tc.fill)))
				p.flush()

				p.step(w3caSecond / 2)
				target.requireWidth(t, w3caEndWidth/2)

				p.step(w3caSecond)
				target.requireWidth(t, tc.want)

				if got := len(target.animations()); got != tc.wantLive {
					t.Fatalf("GetAnimations() = %d, want %d", got, tc.wantLive)
				}

				if got := anim.PlayState(); got != animation.PlayStateFinished {
					t.Fatalf("PlayState() = %v, want finished", got)
				}
			})
		})
	}
}

func TestW3CAnimationPlaybackControls(t *testing.T) {
	forEachAnimPort(t, func(t *testing.T, p w3caPort) {
		start := func() (w3caTarget, *animation.Animation) {
			target := p.box()
			anim := target.animateWidth(
				w3caRise,
				w3caOptions(w3caLinear(animation.FillForwards)),
			)
			p.flush()

			return target, anim
		}

		t.Run("pause then play", func(t *testing.T) {
			target, anim := start()

			p.step(w3caSecond / 4)
			anim.Pause()
			p.step(w3caSecond)
			target.requireWidth(t, w3caEndWidth/4)

			if got := anim.PlayState(); got != animation.PlayStatePaused {
				t.Fatalf("PlayState() = %v, want paused", got)
			}

			anim.Play()
			p.flush()
			p.step(w3caSecond / 4)
			target.requireWidth(t, w3caEndWidth/2)

			if got := anim.PlayState(); got != animation.PlayStateRunning {
				t.Fatalf("PlayState() = %v, want running", got)
			}
		})

		t.Run("reverse", func(t *testing.T) {
			target, anim := start()

			p.step(w3caSecond / 2)
			anim.Reverse()
			p.step(w3caSecond / 4)
			target.requireWidth(t, w3caEndWidth/4)
		})

		t.Run("finish", func(t *testing.T) {
			target, anim := start()

			anim.Finish()
			p.flush()
			target.requireWidth(t, w3caEndWidth)

			if got := anim.PlayState(); got != animation.PlayStateFinished {
				t.Fatalf("PlayState() = %v, want finished", got)
			}
		})

		t.Run("cancel restores the author style", func(t *testing.T) {
			target, anim := start()

			p.step(w3caSecond / 2)
			target.requireWidth(t, w3caEndWidth/2)

			anim.Cancel()
			p.flush()
			target.requireWidth(t, w3caAuthorWidth)

			if got := len(target.animations()); got != 0 {
				t.Fatalf("GetAnimations() = %d after cancel, want 0", got)
			}

			if got := anim.PlayState(); got != animation.PlayStateIdle {
				t.Fatalf("PlayState() = %v, want idle", got)
			}
		})

		t.Run("commit styles persists the frame", func(t *testing.T) {
			target, anim := start()

			p.step(w3caSecond / 2)
			anim.CommitStyles()
			anim.Cancel()
			p.flush()
			target.requireWidth(t, w3caEndWidth/2)
		})
	})
}

func TestW3CAnimationGetAnimationsAgreesAcrossScopes(t *testing.T) {
	forEachAnimPort(t, func(t *testing.T, p w3caPort) {
		target := p.box()
		first := target.animateWidth(w3caRise, w3caOptions(w3caLinear(animation.FillForwards)))
		second := target.animateTint(w3caOptions(w3caLinear(animation.FillForwards)))
		p.flush()

		own := target.animations()
		all := animation.GetAnimations(p.doc)

		if len(own) != 2 || len(all) != 2 {
			t.Fatalf("GetAnimations() = %d element, %d document; want 2 and 2", len(own), len(all))
		}

		if own[0] != first || own[1] != second || all[0] != first || all[1] != second {
			t.Fatal("GetAnimations() does not list animations in creation order")
		}

		first.Cancel()

		if got := len(animation.GetAnimations(p.doc)); got != 1 {
			t.Fatalf("document GetAnimations() = %d after cancel, want 1", got)
		}
	})
}

func TestW3CAnimationComposesConcurrentProperties(t *testing.T) {
	forEachAnimPort(t, func(t *testing.T, p w3caPort) {
		target := p.box()
		opts := w3caOptions(w3caLinear(animation.FillForwards))

		widthAnim := target.animateWidth(w3caRise, opts)
		tintAnim := target.animateTint(opts)
		p.flush()
		p.step(w3caSecond / 2)

		target.requireWidth(t, w3caEndWidth/2)

		if !target.tinted() {
			t.Fatal("tint animation lost while width animates")
		}

		widthAnim.Cancel()
		target.requireWidth(t, w3caAuthorWidth)

		if !target.tinted() {
			t.Fatal("canceling the width animation cleared the tint animation")
		}

		tintAnim.Cancel()

		if target.tinted() {
			t.Fatal("tint still applied after cancel")
		}
	})
}

func TestW3CAnimationFinishEventFulfillsPromises(t *testing.T) {
	forEachAnimPort(t, func(t *testing.T, p w3caPort) {
		target := p.box()
		anim := target.animateWidth(w3caRise, w3caOptions(w3caLinear(animation.FillForwards)))
		p.flush()

		var finishes []*event.AnimationPlaybackEvent

		anim.AddEventListener(event.EventFinish, func(ev dom.Event) {
			if playback, ok := ev.(*event.AnimationPlaybackEvent); ok {
				finishes = append(finishes, playback)
			}
		})

		if done, err := w3caSettled(anim.Ready()); !done || err != nil {
			t.Fatalf("Ready() = settled %v, err %v; want fulfilled", done, err)
		}

		if done, _ := w3caSettled(anim.Finished()); done {
			t.Fatal("Finished() settled before the animation ended")
		}

		p.step(2 * w3caSecond)

		if len(finishes) != 1 {
			t.Fatalf("finish events = %d, want 1", len(finishes))
		}

		if !finishes[0].HasCurrentTime || finishes[0].CurrentTime != w3caSecond {
			t.Fatalf("finish CurrentTime = %v (%v), want %v",
				finishes[0].CurrentTime, finishes[0].HasCurrentTime, w3caSecond)
		}

		if done, err := w3caSettled(anim.Finished()); !done || err != nil {
			t.Fatalf("Finished() = settled %v, err %v; want fulfilled", done, err)
		}
	})
}

func TestW3CAnimationCancelEventRejectsWithAbortError(t *testing.T) {
	forEachAnimPort(t, func(t *testing.T, p w3caPort) {
		target := p.box()
		anim := target.animateWidth(w3caRise, w3caOptions(w3caLinear(animation.FillForwards)))
		p.flush()

		var cancels []*event.AnimationPlaybackEvent

		anim.AddEventListener(event.EventCancel, func(ev dom.Event) {
			if playback, ok := ev.(*event.AnimationPlaybackEvent); ok {
				cancels = append(cancels, playback)
			}
		})

		finished := anim.Finished()
		anim.Cancel()
		p.flush()

		if len(cancels) != 1 {
			t.Fatalf("cancel events = %d, want 1", len(cancels))
		}

		if done, err := w3caSettled(finished); !done || !errors.Is(err, dom.AbortError) {
			t.Fatalf("Finished() = settled %v, err %v; want AbortError", done, err)
		}
	})
}

// w3caAriaPort is one port's harness for the ARIA scenarios.
type w3caAriaPort struct {
	name     string
	doc      dom.Document
	flush    func()
	screen   func() domtest.Screen
	box      func() dom.Element
	button   func(label string) dom.Element
	checkbox func(checked bool) dom.Element
}

// mount appends el to the body and flushes a frame.
func (p w3caAriaPort) mount(el dom.Element) dom.Element {
	p.doc.Body().AppendChild(el)
	p.flush()

	return el
}

// text appends a text node to el and returns el.
func (p w3caAriaPort) text(el dom.Element, content string) dom.Element {
	el.AppendChild(p.doc.CreateTextNode(content))

	return el
}

// with sets attributes on el and returns it.
func (p w3caAriaPort) with(el dom.Element, attrs map[string]string) dom.Element {
	for name, value := range attrs {
		el.SetAttribute(name, value)
	}

	return el
}

func forEachAriaPort(t *testing.T, fn func(t *testing.T, p w3caAriaPort)) {
	t.Helper()

	for _, build := range []func(t *testing.T) w3caAriaPort{newW3caAriaTerm, newW3caAriaGfx} {
		p := build(t)
		t.Run(p.name, func(t *testing.T) { fn(t, p) })
	}
}

func newW3caAriaTerm(t *testing.T) w3caAriaPort {
	env := termtest.New(t, termtest.Config{Width: w3caTermCols, Height: w3caTermRows})
	t.Cleanup(env.Close)

	return w3caAriaPort{
		name:     "term",
		doc:      env.Document(),
		flush:    env.Flush,
		screen:   env.Screen,
		box:      func() dom.Element { return s.Box() },
		button:   func(label string) dom.Element { return s.Button(label) },
		checkbox: func(checked bool) dom.Element { return s.Checkbox(checked) },
	}
}

func newW3caAriaGfx(t *testing.T) w3caAriaPort {
	env := gfxtest.New(t, gfxtest.Config{})
	t.Cleanup(env.Close)

	return w3caAriaPort{
		name:     "gfx",
		doc:      env.Window.Body().OwnerDocument(),
		flush:    env.Flush,
		screen:   env.Screen,
		box:      func() dom.Element { return g.Box() },
		button:   func(label string) dom.Element { return g.Button(label) },
		checkbox: func(checked bool) dom.Element { return g.Checkbox(checked) },
	}
}

func TestW3CAriaRolesAndAriaOf(t *testing.T) {
	forEachAriaPort(t, func(t *testing.T, p w3caAriaPort) {
		explicit := p.mount(p.with(p.box(), map[string]string{
			"role":             "slider",
			"aria-valuenow":    "7",
			"aria-valuemin":    "0",
			"aria-valuemax":    "10",
			"aria-valuetext":   "seven",
			"aria-expanded":    "false",
			"aria-selected":    "true",
			"aria-pressed":     "mixed",
			"aria-busy":        "true",
			"aria-live":        "polite",
			"aria-haspopup":    "menu",
			"aria-controls":    "panel",
			"aria-label":       "Volume",
			"aria-hidden":      "false",
			"aria-modal":       "true",
			"aria-level":       "3",
			"aria-posinset":    "2",
			"aria-setsize":     "5",
			"aria-orientation": "vertical",
		}))

		requireExplicitAria(t, dom.AriaOf(explicit))
	})
}

// requireExplicitAria checks the state a fully annotated slider reports.
func requireExplicitAria(t *testing.T, state dom.AriaState) {
	t.Helper()

	if state.Role != dom.RoleSlider {
		t.Errorf("Role = %q, want slider", state.Role)
	}

	wantRange := state.HasValueNow && state.ValueNow == 7 &&
		state.ValueMin == 0 && state.ValueMax == 10
	if !wantRange {
		t.Errorf("value range = %+v, want 7 in [0, 10]", state)
	}

	if state.ValueText != "seven" {
		t.Errorf("ValueText = %q, want seven", state.ValueText)
	}

	if state.Expanded != dom.ExpandedFalse || state.Selected != dom.SelectedTrue {
		t.Errorf("expanded/selected = %v/%v", state.Expanded, state.Selected)
	}

	if state.Pressed != dom.PressedMixed || !state.Busy || state.Live != dom.LivePolite {
		t.Errorf("pressed/busy/live = %v/%v/%v", state.Pressed, state.Busy, state.Live)
	}

	if state.HasPopup != dom.AriaHasPopupMenu || !state.Modal {
		t.Errorf("haspopup/modal = %v/%v", state.HasPopup, state.Modal)
	}

	if state.Level != 3 || state.PosInSet != 2 || state.SetSize != 5 {
		t.Errorf("level/pos/size = %d/%d/%d", state.Level, state.PosInSet, state.SetSize)
	}

	if state.Orientation != dom.AriaOrientationVertical {
		t.Errorf("Orientation = %v, want vertical", state.Orientation)
	}
}

func TestW3CAriaImplicitStates(t *testing.T) {
	forEachAriaPort(t, func(t *testing.T, p w3caAriaPort) {
		check := p.mount(p.checkbox(true))
		implicit := dom.AriaOf(check)
		if implicit.Role != dom.RoleCheckbox || implicit.Checked != dom.CheckedTrue {
			t.Errorf("implicit checkbox = %q/%v", implicit.Role, implicit.Checked)
		}

		button := p.mount(p.button("Save"))
		if dom.AriaOf(button).Disabled {
			t.Error("enabled button reports disabled")
		}

		disableable, ok := button.(dom.Disableable)
		if !ok {
			t.Fatalf("%T does not implement Disableable", button)
		}

		disableable.SetDisabled(true)

		if !dom.AriaOf(button).Disabled {
			t.Error("disabled button reports enabled")
		}
	})
}

func TestW3CAriaLabellingAndDescriptions(t *testing.T) {
	forEachAriaPort(t, func(t *testing.T, p w3caAriaPort) {
		heading := p.text(p.with(p.box(), map[string]string{"id": "billing-title"}), "Billing")
		hint := p.text(p.with(p.box(), map[string]string{"id": "billing-hint"}), "Pays monthly")
		extra := p.text(p.with(p.box(), map[string]string{"id": "billing-extra"}), "Due on the 1st")

		region := p.with(p.box(), map[string]string{
			"role":             "region",
			"aria-labelledby":  "billing-title",
			"aria-describedby": "billing-hint billing-extra",
		})

		for _, el := range []dom.Element{heading, hint, extra, region} {
			p.mount(el)
		}

		if got := dom.AccessibleName(region); got != "Billing" {
			t.Errorf("AccessibleName = %q, want Billing", got)
		}

		if got := dom.AccessibleDescription(region); got != "Pays monthly Due on the 1st" {
			t.Errorf("AccessibleDescription = %q", got)
		}

		domtest.Expect(t, region).
			ToHaveRole(dom.RoleRegion).
			ToHaveAccessibleName("Billing").
			ToHaveAccessibleDescription("Pays monthly Due on the 1st")

		refs := dom.AriaOf(region)
		if len(refs.LabelledBy) != 1 || refs.LabelledBy[0] != heading {
			t.Errorf("LabelledBy = %v, want the heading", refs.LabelledBy)
		}

		describedOK := len(refs.DescribedBy) == 2 &&
			refs.DescribedBy[0] == hint && refs.DescribedBy[1] == extra
		if !describedOK {
			t.Errorf("DescribedBy = %v, want hint and extra", refs.DescribedBy)
		}

		region.SetAttribute("aria-description", "Fallback")
		region.RemoveAttribute("aria-describedby")

		if got := dom.AccessibleDescription(region); got != "Fallback" {
			t.Errorf("aria-description fallback = %q, want Fallback", got)
		}
	})
}

func TestW3CAriaLabelledByCycleTerminates(t *testing.T) {
	forEachAriaPort(t, func(t *testing.T, p w3caAriaPort) {
		alpha := p.text(p.with(p.box(), map[string]string{
			"id":              "cycle-alpha",
			"aria-labelledby": "cycle-beta cycle-alpha",
		}), "Alpha")
		beta := p.text(p.with(p.box(), map[string]string{
			"id":              "cycle-beta",
			"aria-labelledby": "cycle-alpha",
		}), "Beta")

		p.mount(alpha)
		p.mount(beta)

		if got := dom.AccessibleName(alpha); got != "Beta Alpha" {
			t.Errorf("AccessibleName(alpha) = %q, want %q", got, "Beta Alpha")
		}

		if got := dom.AccessibleName(beta); got != "Alpha" {
			t.Errorf("AccessibleName(beta) = %q, want Alpha", got)
		}
	})
}

func TestW3CAriaHiddenIsExcludedFromRoleQueries(t *testing.T) {
	forEachAriaPort(t, func(t *testing.T, p w3caAriaPort) {
		visible := p.mount(p.button("Visible"))
		hidden := p.mount(p.with(p.button("Hidden"), map[string]string{"aria-hidden": "true"}))

		wrapper := p.with(p.box(), map[string]string{"aria-hidden": "true"})
		nested := p.button("Nested")
		wrapper.AppendChild(nested)
		p.mount(wrapper)

		got := p.screen().QueryAllByRole(dom.RoleButton, "")
		if len(got) != 1 || got[0] != visible {
			t.Fatalf("QueryAllByRole(button) = %v, want only the visible button", got)
		}

		if !dom.IsAriaHidden(hidden) || !dom.IsAriaHidden(nested) {
			t.Error("IsAriaHidden missed a hidden element or its descendant")
		}

		if dom.IsAriaHidden(visible) {
			t.Error("IsAriaHidden reported the visible button")
		}
	})
}

func TestW3CAriaAssertions(t *testing.T) {
	forEachAriaPort(t, func(t *testing.T, p w3caAriaPort) {
		disclosure := p.mount(p.with(p.button("Details"), map[string]string{
			"aria-expanded": "true",
		}))
		collapsed := p.mount(p.with(p.button("More"), map[string]string{
			"aria-expanded": "false",
		}))
		tab := p.mount(p.with(p.box(), map[string]string{
			"role":          "tab",
			"aria-selected": "true",
		}))
		tristate := p.mount(p.with(p.box(), map[string]string{
			"role":         "checkbox",
			"aria-checked": "mixed",
		}))
		toggle := p.mount(p.with(p.button("Mute"), map[string]string{
			"aria-pressed": "true",
		}))
		busy := p.mount(p.with(p.box(), map[string]string{
			"role":      "status",
			"aria-busy": "true",
		}))
		slider := p.mount(p.with(p.box(), map[string]string{
			"role":          "slider",
			"aria-valuenow": "42",
		}))

		domtest.Expect(t, disclosure).ToHaveRole(dom.RoleButton).ToBeExpanded().ToBeEnabled()
		domtest.Expect(t, collapsed).ToBeCollapsed()
		domtest.Expect(t, tab).ToHaveRole(dom.RoleTab).ToBeSelected()
		domtest.Expect(t, tristate).ToBeMixed()
		domtest.Expect(t, toggle).ToBePressed()
		domtest.Expect(t, busy).ToBeBusy()
		domtest.Expect(t, slider).ToHaveRole(dom.RoleSlider).ToHaveValueNow(42)
	})
}

// w3caGfxA11y is the GFX harness of the accessibility tree scenarios.
type w3caGfxA11y struct {
	env *gfxtest.Environment
}

func newW3caGfxA11y(t *testing.T) w3caGfxA11y {
	env := gfxtest.New(t, gfxtest.Config{})
	t.Cleanup(env.Close)

	return w3caGfxA11y{env: env}
}

// mount appends el to the body and flushes a frame.
func (h w3caGfxA11y) mount(els ...dom.Element) {
	for _, el := range els {
		h.env.Window.Body().AppendChild(el)
	}

	h.env.Flush()
}

// tree returns the latest tree the headless driver received.
func (h w3caGfxA11y) tree() a11y.Tree {
	return h.env.Window.Driver.AccessibilityTree()
}

// find returns the tree node with the role and name, or fails the test.
func (h w3caGfxA11y) find(t *testing.T, role, name string) a11y.Node {
	t.Helper()

	for _, node := range h.tree().Nodes {
		if node.Role == role && node.Name == name {
			return node
		}
	}

	t.Fatalf("no %s named %q in the accessibility tree", role, name)

	return a11y.Node{}
}

func TestW3CAccessibilityTreeProjection(t *testing.T) {
	h := newW3caGfxA11y(t)

	if !h.env.Window.Driver.AccessibilityTree().Equal(a11y.Tree{}) {
		t.Fatal("tree is not empty before the first frame")
	}

	label := g.Box(gstyle.S().Width(gstyle.Px(120)).Height(gstyle.Px(20)), g.Text("Volume"))
	label.SetID("volume-label")
	label.SetAttribute("role", "region")
	label.SetAttribute("aria-label", "Volume")

	hint := g.Box(g.Text("Adjusts output level"))
	hint.SetID("volume-hint")
	hint.SetAttribute("role", "region")
	hint.SetAttribute("aria-label", "Adjusts output level")

	panel := g.Box(g.Text("Mixer"))
	panel.SetID("mixer")
	panel.SetAttribute("role", "region")
	panel.SetAttribute("aria-label", "Mixer")

	slider := g.Box(gstyle.S().Width(gstyle.Px(200)).Height(gstyle.Px(40)))
	slider.SetAttribute("role", "slider")
	slider.SetAttribute("aria-labelledby", "volume-label")
	slider.SetAttribute("aria-describedby", "volume-hint")
	slider.SetAttribute("aria-controls", "mixer")
	slider.SetAttribute("aria-valuenow", "30")
	slider.SetAttribute("aria-valuemin", "0")
	slider.SetAttribute("aria-valuemax", "100")
	slider.SetTabIndex(0)

	toggle := g.Box(g.Text("Details"))
	toggle.SetAttribute("role", "button")
	toggle.SetAttribute("aria-label", "Details")
	toggle.SetAttribute("aria-expanded", "false")
	toggle.SetAttribute("aria-pressed", "true")
	toggle.SetTabIndex(0)

	option := g.Box(g.Text("Dark"))
	option.SetAttribute("role", "option")
	option.SetAttribute("aria-label", "Dark")
	option.SetAttribute("aria-selected", "true")

	h.mount(label, hint, panel, slider, toggle, option)

	tree := h.tree()
	if tree.Root == 0 || len(tree.Nodes) == 0 {
		t.Fatalf("tree = %+v, want a root and nodes", tree)
	}

	labelNode := h.find(t, "region", "Volume")
	hintNode := h.find(t, "region", "Adjusts output level")
	panelNode := h.find(t, "region", "Mixer")
	node := h.find(t, "slider", "Volume")

	if node.Description != "Adjusts output level" {
		t.Errorf("Description = %q", node.Description)
	}

	if !node.HasValueNow || node.ValueNow != 30 || node.ValueMin != 0 || node.ValueMax != 100 {
		t.Errorf("range = %+v, want 30 in [0, 100]", node)
	}

	if !node.States.Has(a11y.StateFocusable) {
		t.Errorf("slider states = %b, want focusable", node.States)
	}

	if node.Bounds.Size.Width != 200 || node.Bounds.Size.Height != 40 {
		t.Errorf("slider bounds = %+v, want 200x40", node.Bounds)
	}

	if len(node.LabelledBy) != 1 || node.LabelledBy[0] != labelNode.ID {
		t.Errorf("LabelledBy = %v, want [%d]", node.LabelledBy, labelNode.ID)
	}

	if len(node.DescribedBy) != 1 || node.DescribedBy[0] != hintNode.ID {
		t.Errorf("DescribedBy = %v, want [%d]", node.DescribedBy, hintNode.ID)
	}

	if len(node.Controls) != 1 || node.Controls[0] != panelNode.ID {
		t.Errorf("Controls = %v, want [%d]", node.Controls, panelNode.ID)
	}

	details := h.find(t, "button", "Details")
	if !details.States.Has(a11y.StateCollapsed) || !details.States.Has(a11y.StatePressed) {
		t.Errorf("toggle states = %b, want collapsed and pressed", details.States)
	}

	if !details.Actions.Has(a11y.ActionPress | a11y.ActionFocus | a11y.ActionExpand) {
		t.Errorf("toggle actions = %b, want press, focus and expand", details.Actions)
	}

	dark := h.find(t, "option", "Dark")
	if !dark.States.Has(a11y.StateSelected) {
		t.Errorf("option states = %b, want selected", dark.States)
	}

	slider.Focus()
	h.env.Flush()

	if focused := h.tree().Focused; focused != node.ID {
		t.Errorf("Focused = %d, want %d", focused, node.ID)
	}

	if got := h.find(t, "slider", "Volume"); !got.States.Has(a11y.StateFocused) {
		t.Errorf("focused slider states = %b, want focused", got.States)
	}
}

func TestW3CAccessibilityTreeSkipsHiddenSubtrees(t *testing.T) {
	h := newW3caGfxA11y(t)

	visible := g.Button("Shown")
	hidden := g.Button("Concealed")
	hidden.SetAttribute("aria-hidden", "true")

	h.mount(visible, hidden)

	h.find(t, "button", "Shown")

	for _, node := range h.tree().Nodes {
		if node.Name == "Concealed" {
			t.Fatalf("aria-hidden node leaked into the tree: %+v", node)
		}
	}
}

func TestW3CAccessibilityActionRoundTrip(t *testing.T) {
	h := newW3caGfxA11y(t)

	clicks := 0
	press := g.Button("Press me")
	press.AddEventListener(event.EventClick, func(dom.Event) { clicks++ })

	focus := g.Button("Focus me")

	filler := g.Box(gstyle.S().Height(gstyle.Px(2000)))
	target := g.Button("Far away")
	scroller := g.Box(
		gstyle.S().
			Height(gstyle.Px(100)).
			OverflowY(gstyle.OverflowScroll),
		filler,
		target,
	)

	h.mount(press, focus, scroller)

	driver := h.env.Window.Driver

	driver.SendAccessibilityAction(a11y.ActionRequest{
		NodeID: h.find(t, "button", "Press me").ID,
		Action: a11y.ActionKindPress,
	})
	h.env.Flush()

	if clicks != 1 {
		t.Fatalf("clicks after press action = %d, want 1", clicks)
	}

	driver.SendAccessibilityAction(a11y.ActionRequest{
		NodeID: h.find(t, "button", "Focus me").ID,
		Action: a11y.ActionKindFocus,
	})
	h.env.Flush()

	if active := h.env.Window.Body().OwnerDocument().ActiveElement(); active != dom.Element(focus) {
		t.Fatalf("ActiveElement = %v, want the focused button", active)
	}

	if _, y := scroller.Scroll(); y != 0 {
		t.Fatalf("scroller offset = %v before the action, want 0", y)
	}

	driver.SendAccessibilityAction(a11y.ActionRequest{
		NodeID: h.find(t, "button", "Far away").ID,
		Action: a11y.ActionKindScrollIntoView,
	})
	h.env.Flush()

	if _, y := scroller.Scroll(); y <= 0 {
		t.Fatalf("scroller offset = %v after scroll-into-view, want > 0", y)
	}

	if clicks != 1 {
		t.Fatalf("clicks = %d after focus and scroll actions, want still 1", clicks)
	}
}

func TestW3CAriaNotifyReachesAssistiveTechnology(t *testing.T) {
	h := newW3caGfxA11y(t)

	doc := h.env.Window.Body().OwnerDocument()

	doc.AriaNotify("Saved", dom.AriaNotifyOptions{})
	doc.AriaNotify("Disk full", dom.AriaNotifyOptions{Priority: dom.AriaNotifyHigh})
	h.env.Flush()

	want := []a11y.Announcement{
		{Text: "Saved"},
		{Text: "Disk full", HighPriority: true},
	}

	got := h.env.Window.Driver.Announcements()
	if len(got) != len(want) {
		t.Fatalf("announcements = %v, want %v", got, want)
	}

	for i := range want {
		if got[i] != want[i] {
			t.Errorf("announcement %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
