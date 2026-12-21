package animation_test

import (
	"context"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/promise"
)

const (
	second       = time.Second
	progressSlop = 1e-9
	frameSlots   = 16
)

// fakeHost is a dom.Host whose frame clock only moves when Step is called.
type fakeHost struct {
	dom.Host

	now      time.Time
	callback [frameSlots]func(time.Time)
	cancels  [frameSlots]func()
}

func newFakeHost() *fakeHost {
	host := &fakeHost{now: time.Unix(1000, 0)}
	for i := range host.cancels {
		host.cancels[i] = func() { host.callback[i] = nil }
	}

	return host
}

func (h *fakeHost) AriaNotify(string, dom.AriaNotifyOptions) {}

func (h *fakeHost) RequestAnimationFrame(fn func(time.Time)) func() {
	for i, queued := range h.callback {
		if queued == nil {
			h.callback[i] = fn

			return h.cancels[i]
		}
	}

	panic("fakeHost: out of frame slots")
}

func (h *fakeHost) NewEventTarget() dom.EventTarget { return &fakeTarget{} }

// Step advances the clock by d and runs the callbacks queued before it.
func (h *fakeHost) Step(d time.Duration) {
	h.now = h.now.Add(d)

	var batch [frameSlots]func(time.Time)
	batch, h.callback = h.callback, [frameSlots]func(time.Time){}

	for _, fn := range batch {
		if fn != nil {
			fn(h.now)
		}
	}
}

// Pending counts queued frame requests.
func (h *fakeHost) Pending() int {
	count := 0
	for _, fn := range h.callback {
		if fn != nil {
			count++
		}
	}

	return count
}

type fakeDoc struct{ dom.Document }

type fakeElement struct {
	dom.Element

	doc       *fakeDoc
	connected bool
}

func (e *fakeElement) IsConnected() bool { return e.connected }

func (e *fakeElement) OwnerDocument() dom.Document { return e.doc }

type fakeSignal struct {
	dom.AbortSignal

	aborted bool
}

func (s *fakeSignal) Aborted() bool { return s.aborted }

type fakeListener struct {
	typ     dom.EventType
	fn      dom.Listener
	opts    dom.ListenerOptions
	removed bool
}

func (l *fakeListener) Cancel() { l.removed = true }

// fakeTarget is a synchronous dom.EventTarget honoring Once and Signal.
type fakeTarget struct{ listeners []*fakeListener }

func (t *fakeTarget) AddEventListener(
	typ dom.EventType,
	fn dom.Listener,
	opts ...dom.ListenerOption,
) dom.Subscription {
	listener := &fakeListener{typ: typ, fn: fn}
	for _, opt := range opts {
		opt(&listener.opts)
	}

	t.listeners = append(t.listeners, listener)

	return listener
}

func (t *fakeTarget) DispatchEvent(ev dom.Event) bool {
	for _, listener := range append([]*fakeListener(nil), t.listeners...) {
		if listener.removed || listener.typ != ev.Type() {
			continue
		}
		if sig := listener.opts.Signal; sig != nil && sig.Aborted() {
			continue
		}
		if listener.opts.Once {
			listener.removed = true
		}

		listener.fn(ev)
	}

	return true
}

// rig wires an animation to a fake host, element and recording callbacks.
type rig struct {
	host      *fakeHost
	doc       *fakeDoc
	el        *fakeElement
	applied   []float64
	committed []float64
	cleared   int
}

func newRig() *rig {
	doc := &fakeDoc{}

	return &rig{
		host: newFakeHost(),
		doc:  doc,
		el:   &fakeElement{doc: doc, connected: true},
	}
}

func (r *rig) config(
	frames []animation.Keyframe[float64],
	timing animation.EffectTiming,
) animation.KeyframeEffect[float64] {
	return animation.KeyframeEffect[float64]{
		Target:      r.el,
		Keyframes:   frames,
		Interpolate: animation.FloatInterpolator,
		Apply:       func(v float64) { r.applied = append(r.applied, v) },
		Commit:      func(v float64) { r.committed = append(r.committed, v) },
		Clear:       func() { r.cleared++ },
		Options:     animation.KeyframeOptions{EffectTiming: timing},
	}
}

func (r *rig) animate(
	frames []animation.Keyframe[float64],
	timing animation.EffectTiming,
) *animation.Animation {
	return animation.New(r.host, r.config(frames, timing))
}

// run creates a 0 to 100 animation of the given timing.
func (r *rig) run(timing animation.EffectTiming) *animation.Animation {
	return r.animate(animation.FromTo(0.0, 100.0), timing)
}

func (r *rig) last(t *testing.T) float64 {
	t.Helper()

	if len(r.applied) == 0 {
		t.Fatal("no style was applied")
	}

	return r.applied[len(r.applied)-1]
}

func near(got, want float64) bool { return math.Abs(got-want) <= progressSlop }

// outcome reports whether p settled and its error without blocking.
func outcome[T any](p *promise.Promise[T]) (bool, error) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := p.Await(ctx)
	if errors.Is(err, context.Canceled) {
		return false, nil
	}

	return true, err
}

func TestEnumStrings(t *testing.T) {
	t.Parallel()

	for got, want := range map[string]string{
		animation.PlayStateIdle.String():             "idle",
		animation.PlayStateRunning.String():          "running",
		animation.PlayStatePaused.String():           "paused",
		animation.PlayStateFinished.String():         "finished",
		animation.PlayState(99).String():             "unknown",
		animation.FillAuto.String():                  "auto",
		animation.FillNone.String():                  "none",
		animation.FillForwards.String():              "forwards",
		animation.FillBackwards.String():             "backwards",
		animation.FillBoth.String():                  "both",
		animation.FillMode(99).String():              "unknown",
		animation.DirectionNormal.String():           "normal",
		animation.DirectionReverse.String():          "reverse",
		animation.DirectionAlternate.String():        "alternate",
		animation.DirectionAlternateReverse.String(): "alternate-reverse",
		animation.PlaybackDirection(99).String():     "unknown",
	} {
		if got != want {
			t.Errorf("String() = %q, want %q", got, want)
		}
	}
}

func TestKeyframeSampling(t *testing.T) {
	t.Parallel()

	square := func(p float64) float64 { return p * p }

	for _, tc := range []struct {
		name   string
		frames []animation.Keyframe[float64]
		timing animation.EffectTiming
		at     time.Duration
		want   float64
	}{
		{
			name: "auto spaced offsets",
			frames: []animation.Keyframe[float64]{
				animation.Key(0.0), animation.Key(10.0), animation.Key(20.0), animation.Key(30.0),
			},
			at:   second / 2,
			want: 15,
		},
		{
			name: "explicit and spaced offsets",
			frames: []animation.Keyframe[float64]{
				animation.At(0, 0.0), animation.At(0.2, 10.0), animation.Key(20.0),
				animation.At(1, 30.0),
			},
			at:   second * 4 / 10,
			want: 15,
		},
		{
			name: "first offset later than zero holds first style",
			frames: []animation.Keyframe[float64]{
				animation.At(0.5, 7.0), animation.Key(9.0),
			},
			at:   second / 4,
			want: 7,
		},
		{
			name: "last offset earlier than one holds last style",
			frames: []animation.Keyframe[float64]{
				animation.Key(1.0), animation.At(0.5, 5.0),
			},
			at:   second * 9 / 10,
			want: 5,
		},
		{
			name: "out of range offsets are clamped and ordered",
			frames: []animation.Keyframe[float64]{
				animation.At(-3, 0.0), animation.At(0.8, 80.0), animation.At(0.2, 100.0),
			},
			at:   second / 2,
			want: 50,
		},
		{
			name: "segment easing",
			frames: []animation.Keyframe[float64]{
				{Style: 0, Easing: square}, animation.Key(100.0),
			},
			at:   second / 2,
			want: 25,
		},
		{
			name:   "effect easing",
			frames: animation.FromTo(0.0, 100.0),
			timing: animation.EffectTiming{Easing: square},
			at:     second / 2,
			want:   25,
		},
		{
			name:   "single keyframe is constant",
			frames: []animation.Keyframe[float64]{animation.Key(42.0)},
			at:     second / 4,
			want:   42,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			timing := tc.timing
			timing.Duration = second

			r := newRig()
			anim := r.animate(tc.frames, timing)
			anim.SetCurrentTime(tc.at)

			if got := r.last(t); !near(got, tc.want) {
				t.Errorf("style at %v = %v, want %v", tc.at, got, tc.want)
			}
		})
	}
}

func TestKeyframeInterpolatorNilSwitchesAtMidpoint(t *testing.T) {
	t.Parallel()

	r := newRig()
	cfg := r.config(animation.FromTo(1.0, 2.0), animation.EffectTiming{Duration: second})
	cfg.Interpolate = nil

	anim := animation.New(r.host, cfg)

	anim.SetCurrentTime(second * 4 / 10)
	if got := r.last(t); got != 1 {
		t.Errorf("before midpoint = %v, want 1", got)
	}

	anim.SetCurrentTime(second * 6 / 10)
	if got := r.last(t); got != 2 {
		t.Errorf("after midpoint = %v, want 2", got)
	}
}

func TestPlayStepsAndFinishes(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	if anim.PlayState() != animation.PlayStateRunning {
		t.Fatalf("state after creation = %v, want running", anim.PlayState())
	}

	var finished []*event.AnimationPlaybackEvent
	anim.AddEventListener(event.EventFinish, func(ev dom.Event) {
		finished = append(finished, ev.(*event.AnimationPlaybackEvent))
	})

	r.host.Step(0)

	for _, tc := range []struct {
		step time.Duration
		want float64
	}{
		{250 * time.Millisecond, 25},
		{250 * time.Millisecond, 50},
		{250 * time.Millisecond, 75},
	} {
		r.host.Step(tc.step)

		if got := r.last(t); !near(got, tc.want) {
			t.Fatalf("style = %v, want %v", got, tc.want)
		}
	}

	if len(finished) != 0 {
		t.Fatalf("finish fired early: %d events", len(finished))
	}

	r.host.Step(500 * time.Millisecond)

	if anim.PlayState() != animation.PlayStateFinished {
		t.Errorf("state = %v, want finished", anim.PlayState())
	}
	if r.cleared != 1 {
		t.Errorf("Clear called %d times, want 1 (fill none)", r.cleared)
	}
	if r.host.Pending() != 0 {
		t.Error("a finished animation still requests frames")
	}
	if len(finished) != 1 {
		t.Fatalf("finish events = %d, want 1", len(finished))
	}

	ev := finished[0]
	if !ev.HasCurrentTime || ev.CurrentTime != second {
		t.Errorf("finish current time = %v/%v", ev.CurrentTime, ev.HasCurrentTime)
	}
	if !ev.HasTimelineTime || ev.TimelineTime != 1250*time.Millisecond {
		t.Errorf("finish timeline time = %v/%v", ev.TimelineTime, ev.HasTimelineTime)
	}
	if ev.Bubbles() || ev.Cancelable() {
		t.Error("finish event bubbles or is cancelable")
	}

	if done, err := outcome(anim.Finished()); !done || err != nil {
		t.Errorf("Finished() = settled %v, err %v; want fulfilled", done, err)
	}
}

func TestFillForwardsHoldsFinalStyle(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second, Fill: animation.FillForwards})

	r.host.Step(0)
	r.host.Step(2 * second)

	if got := r.last(t); !near(got, 100) {
		t.Errorf("final style = %v, want 100", got)
	}
	if r.cleared != 0 {
		t.Errorf("Clear called %d times, want 0", r.cleared)
	}
	if anim.PlayState() != animation.PlayStateFinished {
		t.Errorf("state = %v, want finished", anim.PlayState())
	}
}

func TestFirstFrameEstablishesBaseline(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	r.host.Step(10 * second)

	if cur, _ := anim.CurrentTime(); cur != 0 {
		t.Errorf("current time after first frame = %v, want 0", cur)
	}
}

func TestPauseAndResume(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	r.host.Step(0)
	r.host.Step(300 * time.Millisecond)
	anim.Pause()

	if anim.PlayState() != animation.PlayStatePaused {
		t.Fatalf("state = %v, want paused", anim.PlayState())
	}

	r.host.Step(500 * time.Millisecond)
	r.host.Step(500 * time.Millisecond)

	if cur, _ := anim.CurrentTime(); cur != 300*time.Millisecond {
		t.Errorf("paused current time = %v, want 300ms", cur)
	}
	if r.host.Pending() != 0 {
		t.Error("a paused animation still requests frames")
	}

	anim.Play()
	r.host.Step(7 * second)
	r.host.Step(200 * time.Millisecond)

	if cur, _ := anim.CurrentTime(); cur != 500*time.Millisecond {
		t.Errorf("resumed current time = %v, want 500ms", cur)
	}
	if got := r.last(t); !near(got, 50) {
		t.Errorf("style = %v, want 50", got)
	}
}

func TestPauseIdleSeeksToStart(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})
	anim.Cancel()
	anim.Pause()

	cur, ok := anim.CurrentTime()
	if !ok || cur != 0 || anim.PlayState() != animation.PlayStatePaused {
		t.Errorf("after Pause: time %v/%v state %v", cur, ok, anim.PlayState())
	}
}

func TestReverse(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	var finishes int
	anim.AddEventListener(event.EventFinish, func(dom.Event) { finishes++ })

	r.host.Step(0)
	r.host.Step(300 * time.Millisecond)
	anim.Reverse()

	if anim.PlaybackRate() != -1 {
		t.Fatalf("rate = %v, want -1", anim.PlaybackRate())
	}

	r.host.Step(100 * time.Millisecond)
	if got := r.last(t); !near(got, 20) {
		t.Errorf("style while reversing = %v, want 20", got)
	}

	r.host.Step(time.Hour)

	cur, _ := anim.CurrentTime()
	if cur != 0 || anim.PlayState() != animation.PlayStateFinished || finishes != 1 {
		t.Errorf("reverse end: time %v state %v finishes %d", cur, anim.PlayState(), finishes)
	}
}

func TestReverseFromEndAndIdle(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	r.host.Step(0)
	r.host.Step(2 * second)

	anim.Reverse()
	cur, _ := anim.CurrentTime()
	if cur != second || anim.PlayState() != animation.PlayStateRunning {
		t.Errorf("reverse from end: time %v state %v", cur, anim.PlayState())
	}

	idle := r.run(animation.EffectTiming{Duration: second})
	idle.Cancel()
	idle.Reverse()

	if cur, ok := idle.CurrentTime(); !ok || cur != second {
		t.Errorf("reverse from idle: time %v/%v, want 1s", cur, ok)
	}
}

func TestFinish(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		rate     float64
		timing   animation.EffectTiming
		wantTime time.Duration
		wantFire int
	}{
		{"forward", 1, animation.EffectTiming{Duration: second}, second, 1},
		{"backward", -1, animation.EffectTiming{Duration: second}, 0, 1},
		{"zero rate", 0, animation.EffectTiming{Duration: second}, 0, 0},
		{
			"infinite forward", 1,
			animation.EffectTiming{Duration: second, Iterations: math.Inf(1)}, 0, 0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			r := newRig()
			anim := r.run(tc.timing)
			anim.SetPlaybackRate(tc.rate)

			fired := 0
			anim.AddEventListener(event.EventFinish, func(dom.Event) { fired++ })

			anim.Finish()

			if cur, _ := anim.CurrentTime(); cur != tc.wantTime {
				t.Errorf("current time = %v, want %v", cur, tc.wantTime)
			}
			if fired != tc.wantFire {
				t.Errorf("finish events = %d, want %d", fired, tc.wantFire)
			}

			done, err := outcome(anim.Finished())
			if wantDone := tc.wantFire > 0; done != wantDone || err != nil {
				t.Errorf("Finished() = settled %v, err %v", done, err)
			}
		})
	}
}

func TestFinishResolvesReady(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	if done, _ := outcome(anim.Ready()); done {
		t.Fatal("Ready() settled before the first frame")
	}

	anim.Finish()

	if done, err := outcome(anim.Ready()); !done || err != nil {
		t.Errorf("Ready() = settled %v, err %v; want fulfilled", done, err)
	}
}

func TestCancel(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second, Fill: animation.FillBoth})

	var cancels []*event.AnimationPlaybackEvent
	anim.AddEventListener(event.EventCancel, func(ev dom.Event) {
		cancels = append(cancels, ev.(*event.AnimationPlaybackEvent))
	})

	r.host.Step(0)
	r.host.Step(400 * time.Millisecond)

	finished := anim.Finished()
	anim.Cancel()

	if anim.PlayState() != animation.PlayStateIdle {
		t.Errorf("state = %v, want idle", anim.PlayState())
	}
	if _, ok := anim.CurrentTime(); ok {
		t.Error("current time resolved after Cancel")
	}
	if r.cleared != 1 {
		t.Errorf("Clear called %d times, want 1", r.cleared)
	}
	if r.host.Pending() != 0 {
		t.Error("a canceled animation still requests frames")
	}

	if len(cancels) != 1 {
		t.Fatalf("cancel events = %d, want 1", len(cancels))
	}
	if cancels[0].HasCurrentTime || !cancels[0].HasTimelineTime {
		t.Errorf("cancel times: current %v timeline %v",
			cancels[0].HasCurrentTime, cancels[0].HasTimelineTime)
	}

	if done, err := outcome(finished); !done || !errors.Is(err, dom.AbortError) {
		t.Errorf("Finished() = settled %v, err %v; want AbortError", done, err)
	}

	anim.Cancel()
	if len(cancels) != 1 {
		t.Error("canceling an idle animation fired another event")
	}
}

func TestCancelWithoutObserversDoesNotPanic(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	anim.Cancel()
	anim.Cancel()
}

func TestPlayAfterFinishOrCancelCreatesFreshPromises(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second, Fill: animation.FillForwards})

	r.host.Step(0)
	r.host.Step(2 * second)

	first := anim.Finished()
	if done, err := outcome(first); !done || err != nil {
		t.Fatalf("first Finished() = settled %v, err %v", done, err)
	}

	anim.Play()

	replayed := anim.Finished()
	if replayed == first {
		t.Fatal("Play after finish kept the settled promise")
	}
	if done, _ := outcome(replayed); done {
		t.Error("fresh Finished() promise is already settled")
	}

	anim.Cancel()
	third := anim.Finished()
	if done, err := outcome(replayed); !done || !errors.Is(err, dom.AbortError) {
		t.Errorf("canceled promise = settled %v, err %v", done, err)
	}
	if done, _ := outcome(third); done {
		t.Error("Finished() after Cancel is already settled")
	}

	anim.Play()
	r.host.Step(0)
	r.host.Step(2 * second)

	if done, err := outcome(anim.Finished()); !done || err != nil {
		t.Errorf("replayed Finished() = settled %v, err %v", done, err)
	}
}

func TestReadyPromise(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	if done, _ := outcome(anim.Ready()); done {
		t.Fatal("Ready() settled before a frame")
	}

	r.host.Step(0)
	if done, err := outcome(anim.Ready()); !done || err != nil {
		t.Errorf("Ready() = settled %v, err %v; want fulfilled", done, err)
	}

	anim.Pause()
	paused := anim.Ready()
	if done, _ := outcome(paused); done {
		t.Fatal("Ready() after Pause settled before a frame")
	}

	r.host.Step(16 * time.Millisecond)
	if done, err := outcome(paused); !done || err != nil {
		t.Errorf("paused Ready() = settled %v, err %v", done, err)
	}
}

func TestCancelRejectsPendingReady(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})
	pending := anim.Ready()

	anim.Cancel()

	if done, err := outcome(pending); !done || !errors.Is(err, dom.AbortError) {
		t.Errorf("pending Ready() = settled %v, err %v; want AbortError", done, err)
	}
	if done, err := outcome(anim.Ready()); !done || err != nil {
		t.Errorf("Ready() after Cancel = settled %v, err %v; want fulfilled", done, err)
	}
}

func TestPlaybackRate(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	anim.SetPlaybackRate(2)
	r.host.Step(0)
	r.host.Step(250 * time.Millisecond)

	if got := r.last(t); !near(got, 50) {
		t.Errorf("style at rate 2 = %v, want 50", got)
	}

	anim.UpdatePlaybackRate(0)
	if r.host.Pending() != 0 {
		t.Error("a zero-rate animation still requests frames")
	}

	r.host.Step(5 * second)
	if cur, _ := anim.CurrentTime(); cur != 500*time.Millisecond {
		t.Errorf("held current time = %v, want 500ms", cur)
	}
	if anim.PlayState() != animation.PlayStateRunning {
		t.Errorf("state at rate 0 = %v, want running", anim.PlayState())
	}

	anim.SetPlaybackRate(-1)
	r.host.Step(9 * second)
	r.host.Step(100 * time.Millisecond)

	if got := r.last(t); !near(got, 40) {
		t.Errorf("style at rate -1 = %v, want 40", got)
	}
}

func TestSetCurrentTime(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	anim.Cancel()
	anim.SetCurrentTime(750 * time.Millisecond)

	if anim.PlayState() != animation.PlayStatePaused {
		t.Errorf("state = %v, want paused", anim.PlayState())
	}
	if got := r.last(t); !near(got, 75) {
		t.Errorf("style = %v, want 75", got)
	}

	anim.Play()
	r.host.Step(0)
	r.host.Step(100 * time.Millisecond)

	if got := r.last(t); !near(got, 85) {
		t.Errorf("style after resume = %v, want 85", got)
	}
}

func TestStartTime(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	r.host.Step(0)
	r.host.Step(250 * time.Millisecond)

	if start, ok := anim.StartTime(); !ok || start != 0 {
		t.Errorf("StartTime() = %v/%v, want 0/true", start, ok)
	}

	anim.Pause()
	if _, ok := anim.StartTime(); ok {
		t.Error("StartTime() resolved while paused")
	}
}

func TestUpdateTiming(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	anim.SetCurrentTime(500 * time.Millisecond)
	anim.UpdateTiming(animation.EffectTiming{Duration: 2 * second})

	if got := r.last(t); !near(got, 25) {
		t.Errorf("style = %v, want 25", got)
	}
	if anim.Timing().Duration != 2*second {
		t.Errorf("Timing().Duration = %v, want 2s", anim.Timing().Duration)
	}
}

func TestComputedTiming(t *testing.T) {
	t.Parallel()

	inf := math.Inf(1)

	for _, tc := range []struct {
		name     string
		timing   animation.EffectTiming
		rate     float64
		local    time.Duration
		progress float64
		has      bool
		iter     float64
	}{
		{
			name:   "delay without fill has no output before",
			timing: animation.EffectTiming{Duration: second, Delay: 500 * time.Millisecond},
			rate:   1, local: 250 * time.Millisecond,
		},
		{
			name:   "delay start is active",
			timing: animation.EffectTiming{Duration: second, Delay: 500 * time.Millisecond},
			rate:   1, local: 500 * time.Millisecond, has: true,
		},
		{
			name: "backwards fill during delay",
			timing: animation.EffectTiming{
				Duration: second, Delay: 500 * time.Millisecond, Fill: animation.FillBackwards,
			},
			rate: 1, local: 100 * time.Millisecond, has: true,
		},
		{
			name: "backwards fill ignored after end",
			timing: animation.EffectTiming{
				Duration: second, Fill: animation.FillBackwards,
			},
			rate: 1, local: 2 * second,
		},
		{
			name: "forwards fill after end",
			timing: animation.EffectTiming{
				Duration: second, Fill: animation.FillForwards,
			},
			rate: 1, local: 2 * second, has: true, progress: 1,
		},
		{
			name: "both fill before and after",
			timing: animation.EffectTiming{
				Duration: second, Delay: second, Fill: animation.FillBoth,
			},
			rate: 1, local: 5 * second, has: true, progress: 1,
		},
		{
			name: "end delay keeps filling forwards",
			timing: animation.EffectTiming{
				Duration: second, EndDelay: 500 * time.Millisecond, Fill: animation.FillForwards,
			},
			rate: 1, local: 1250 * time.Millisecond, has: true, progress: 1,
		},
		{
			name:   "end delay without fill has no output",
			timing: animation.EffectTiming{Duration: second, EndDelay: 500 * time.Millisecond},
			rate:   1, local: 1250 * time.Millisecond,
		},
		{
			name:   "fractional iterations mid third",
			timing: animation.EffectTiming{Duration: second, Iterations: 2.5},
			rate:   1, local: 2250 * time.Millisecond, has: true, progress: 0.25, iter: 2,
		},
		{
			name: "fractional iterations hold at end",
			timing: animation.EffectTiming{
				Duration: second, Iterations: 2.5, Fill: animation.FillForwards,
			},
			rate: 1, local: 9 * second, has: true, progress: 0.5, iter: 2,
		},
		{
			name: "whole iterations end at one",
			timing: animation.EffectTiming{
				Duration: second, Iterations: 2, Fill: animation.FillForwards,
			},
			rate: 1, local: 9 * second, has: true, progress: 1, iter: 1,
		},
		{
			name:   "infinite iterations",
			timing: animation.EffectTiming{Duration: second, Iterations: inf},
			rate:   1, local: 5500 * time.Millisecond, has: true, progress: 0.5, iter: 5,
		},
		{
			name:   "reverse direction",
			timing: animation.EffectTiming{Duration: second, Direction: animation.DirectionReverse},
			rate:   1, local: 250 * time.Millisecond, has: true, progress: 0.75,
		},
		{
			name: "alternate even iteration",
			timing: animation.EffectTiming{
				Duration: second, Iterations: 2, Direction: animation.DirectionAlternate,
			},
			rate: 1, local: 250 * time.Millisecond, has: true, progress: 0.25,
		},
		{
			name: "alternate odd iteration",
			timing: animation.EffectTiming{
				Duration: second, Iterations: 2, Direction: animation.DirectionAlternate,
			},
			rate: 1, local: 1250 * time.Millisecond, has: true, progress: 0.75, iter: 1,
		},
		{
			name: "alternate-reverse even iteration",
			timing: animation.EffectTiming{
				Duration: second, Iterations: 2, Direction: animation.DirectionAlternateReverse,
			},
			rate: 1, local: 250 * time.Millisecond, has: true, progress: 0.75,
		},
		{
			name: "alternate-reverse odd iteration",
			timing: animation.EffectTiming{
				Duration: second, Iterations: 2, Direction: animation.DirectionAlternateReverse,
			},
			rate: 1, local: 1250 * time.Millisecond, has: true, progress: 0.25, iter: 1,
		},
		{
			name:   "iteration start offsets progress",
			timing: animation.EffectTiming{Duration: second, IterationStart: 0.5},
			rate:   1, local: 250 * time.Millisecond, has: true, progress: 0.75,
		},
		{
			name: "zero duration fills to the end",
			timing: animation.EffectTiming{
				Fill: animation.FillBoth,
			},
			rate: 1, local: 0, has: true, progress: 1,
		},
		{
			name:   "backwards boundary belongs to before phase",
			timing: animation.EffectTiming{Duration: second, Delay: 500 * time.Millisecond},
			rate:   -1, local: 500 * time.Millisecond,
		},
		{
			name:   "backwards end boundary is active",
			timing: animation.EffectTiming{Duration: second, Delay: 500 * time.Millisecond},
			rate:   -1, local: 1500 * time.Millisecond, has: true, progress: 1, iter: 0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			r := newRig()
			anim := r.run(tc.timing)
			anim.SetPlaybackRate(tc.rate)
			anim.SetCurrentTime(tc.local)

			got := anim.ComputedTiming()
			if got.HasProgress != tc.has || got.HasCurrentIteration != tc.has {
				t.Fatalf("HasProgress = %v, want %v", got.HasProgress, tc.has)
			}
			if !got.HasLocalTime || got.LocalTime != tc.local {
				t.Errorf("LocalTime = %v/%v, want %v", got.LocalTime, got.HasLocalTime, tc.local)
			}
			if !tc.has {
				return
			}
			if !near(got.Progress, tc.progress) {
				t.Errorf("Progress = %v, want %v", got.Progress, tc.progress)
			}
			if got.CurrentIteration != tc.iter {
				t.Errorf("CurrentIteration = %v, want %v", got.CurrentIteration, tc.iter)
			}
		})
	}
}

func TestComputedTimingNormalizesTiming(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{
		Duration:       second,
		Delay:          second,
		EndDelay:       2 * second,
		Iterations:     0,
		IterationStart: -4,
	})

	got := anim.ComputedTiming()
	if got.Iterations != 1 || got.IterationStart != 0 || got.Easing == nil {
		t.Errorf("normalized = %+v", got.EffectTiming)
	}
	if got.ActiveDuration != second || got.EndTime != 4*second || got.Infinite {
		t.Errorf("active %v end %v infinite %v", got.ActiveDuration, got.EndTime, got.Infinite)
	}

	negative := r.run(animation.EffectTiming{Duration: second, Iterations: -2}).ComputedTiming()
	if negative.Iterations != 0 || negative.ActiveDuration != 0 || negative.EndTime != 0 {
		t.Errorf("negative iterations: %+v", negative)
	}

	infinite := r.run(animation.EffectTiming{Duration: second, Iterations: math.Inf(1)})
	forever := infinite.ComputedTiming()
	if !forever.Infinite || forever.EndTime != time.Duration(math.MaxInt64) {
		t.Errorf("infinite: infinite %v end %v", forever.Infinite, forever.EndTime)
	}
}

func TestPlaybackEventListenerOptions(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second, Fill: animation.FillForwards})

	var always, once, aborted int

	anim.AddEventListener(event.EventFinish, func(dom.Event) { always++ })
	anim.AddEventListener(event.EventFinish, func(dom.Event) { once++ }, dom.Once())
	anim.AddEventListener(
		event.EventFinish,
		func(dom.Event) { aborted++ },
		dom.WithSignal(&fakeSignal{aborted: true}),
	)

	for range 2 {
		r.host.Step(0)
		r.host.Step(2 * second)
		anim.Play()
	}

	if always != 2 || once != 1 || aborted != 0 {
		t.Errorf("listener calls: always %d once %d aborted %d", always, once, aborted)
	}
}

func TestListenerSubscriptionCancel(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	calls := 0
	sub := anim.AddEventListener(event.EventCancel, func(dom.Event) { calls++ })
	sub.Cancel()

	anim.Cancel()

	if calls != 0 {
		t.Errorf("canceled listener ran %d times", calls)
	}
}

func TestCommitStyles(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	anim.SetCurrentTime(500 * time.Millisecond)
	anim.CommitStyles()

	if len(r.committed) != 1 || !near(r.committed[0], 50) {
		t.Errorf("committed = %v, want [50]", r.committed)
	}

	anim.Cancel()
	anim.CommitStyles()

	if len(r.committed) != 1 {
		t.Errorf("committed %v after Cancel, want no new commit", r.committed)
	}
}

func TestGetAnimationsRegistry(t *testing.T) {
	t.Parallel()

	r := newRig()
	plain := r.run(animation.EffectTiming{Duration: second})
	filling := r.run(animation.EffectTiming{Duration: second, Fill: animation.FillForwards})
	canceled := r.run(animation.EffectTiming{Duration: 5 * second})
	other := newRig().run(animation.EffectTiming{Duration: second})

	if got := animation.GetAnimations(r.doc); len(got) != 3 ||
		got[0] != plain || got[1] != filling || got[2] != canceled {
		t.Fatalf("GetAnimations = %v, want creation order of three", got)
	}

	canceled.Cancel()
	r.host.Step(0)
	r.host.Step(2 * second)

	got := animation.GetAnimations(r.doc)
	if len(got) != 1 || got[0] != filling {
		t.Fatalf("after finish/cancel GetAnimations = %v, want only the filling one", got)
	}

	filling.Cancel()
	if got := animation.GetAnimations(r.doc); len(got) != 0 {
		t.Errorf("after Cancel GetAnimations = %v, want none", got)
	}
	if got := animation.GetAnimations(other.Target().OwnerDocument()); len(got) != 1 {
		t.Errorf("other document lost its animation: %v", got)
	}

	plain.Play()
	if got := animation.GetAnimations(r.doc); len(got) != 1 || got[0] != plain {
		t.Errorf("replayed animation missing: %v", got)
	}

	if animation.GetAnimations(nil) != nil {
		t.Error("GetAnimations(nil) is not nil")
	}
}

func TestGetElementAnimations(t *testing.T) {
	t.Parallel()

	r := newRig()
	first := r.run(animation.EffectTiming{Duration: second})

	sibling := &fakeElement{doc: r.doc, connected: true}
	cfg := r.config(animation.FromTo(0.0, 1.0), animation.EffectTiming{Duration: second})
	cfg.Target = sibling
	next := animation.New(r.host, cfg)

	if got := animation.GetElementAnimations(r.el); len(got) != 1 || got[0] != first {
		t.Errorf("GetElementAnimations(el) = %v, want only first", got)
	}
	if got := animation.GetElementAnimations(sibling); len(got) != 1 || got[0] != next {
		t.Errorf("GetElementAnimations(sibling) = %v, want only second", got)
	}
	if animation.GetElementAnimations(nil) != nil {
		t.Error("GetElementAnimations(nil) is not nil")
	}
}

func TestDisconnectedTargetCancels(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	cancels := 0
	anim.AddEventListener(event.EventCancel, func(dom.Event) { cancels++ })

	r.host.Step(0)
	r.el.connected = false
	r.host.Step(16 * time.Millisecond)

	if anim.PlayState() != animation.PlayStateIdle || cancels != 1 {
		t.Errorf("state %v cancels %d, want idle and 1", anim.PlayState(), cancels)
	}
	if done, err := outcome(anim.Finished()); done && err == nil {
		t.Error("Finished() fulfilled after disconnect")
	}
	if r.host.Pending() != 0 {
		t.Error("a disconnected animation still requests frames")
	}
}

func TestGetAnimationsCancelsDisconnectedTargets(t *testing.T) {
	t.Parallel()

	r := newRig()
	anim := r.run(animation.EffectTiming{Duration: second})

	r.el.connected = false

	if got := animation.GetAnimations(r.doc); len(got) != 0 {
		t.Errorf("GetAnimations = %v, want none", got)
	}
	if anim.PlayState() != animation.PlayStateIdle {
		t.Errorf("state = %v, want idle", anim.PlayState())
	}
}

func TestIdleWhenHostMissingOrTargetDisconnected(t *testing.T) {
	t.Parallel()

	r := newRig()

	detached := animation.New[float64](nil, r.config(
		animation.FromTo(0.0, 1.0), animation.EffectTiming{Duration: second},
	))
	detached.Play()
	detached.AddEventListener(event.EventFinish, func(dom.Event) {})

	if detached.PlayState() != animation.PlayStateIdle {
		t.Errorf("hostless state = %v, want idle", detached.PlayState())
	}
	if detached.Finished() == nil || detached.Ready() == nil {
		t.Error("hostless animation has nil promises")
	}

	r.el.connected = false
	disconnected := r.run(animation.EffectTiming{Duration: second})
	disconnected.Play()

	if disconnected.PlayState() != animation.PlayStateIdle {
		t.Errorf("disconnected state = %v, want idle", disconnected.PlayState())
	}
	if r.host.Pending() != 0 || len(r.applied) != 0 {
		t.Error("a disconnected animation scheduled frames or applied styles")
	}
}

func TestIDAndTarget(t *testing.T) {
	t.Parallel()

	r := newRig()
	cfg := r.config(animation.FromTo(0.0, 1.0), animation.EffectTiming{Duration: second})
	cfg.Options.ID = "fade"

	anim := animation.New(r.host, cfg)
	if anim.ID() != "fade" || anim.Target() != dom.Element(r.el) {
		t.Errorf("ID %q target %v", anim.ID(), anim.Target())
	}

	anim.SetID("slide")
	if anim.ID() != "slide" {
		t.Errorf("SetID: ID = %q", anim.ID())
	}
}

func TestAnimationWithoutKeyframesOrTarget(t *testing.T) {
	t.Parallel()

	r := newRig()
	cfg := r.config(nil, animation.EffectTiming{Duration: second})
	cfg.Target = nil

	anim := animation.New(r.host, cfg)

	r.host.Step(0)
	r.host.Step(2 * second)

	if anim.PlayState() != animation.PlayStateFinished || len(r.applied) != 0 {
		t.Errorf("state %v applied %v", anim.PlayState(), r.applied)
	}
	if got := animation.GetAnimations(r.doc); len(got) != 0 {
		t.Errorf("targetless animation was registered: %v", got)
	}
}

func BenchmarkKeyframeAnimationTick(b *testing.B) {
	host := newFakeHost()
	doc := &fakeDoc{}

	var sink float64

	anim := animation.New(host, animation.KeyframeEffect[float64]{
		Target: &fakeElement{doc: doc, connected: true},
		Keyframes: []animation.Keyframe[float64]{
			animation.At(0, 0.0), animation.At(0.5, 50.0), animation.At(1, 100.0),
		},
		Interpolate: animation.FloatInterpolator,
		Apply:       func(v float64) { sink = v },
		Options: animation.KeyframeOptions{EffectTiming: animation.EffectTiming{
			Duration:   second,
			Iterations: math.Inf(1),
			Direction:  animation.DirectionAlternate,
			Easing:     animation.EaseInOut,
		}},
	})

	host.Step(0)
	b.ReportAllocs()
	b.ResetTimer()

	for range b.N {
		host.Step(16 * time.Millisecond)
	}

	b.StopTimer()

	if anim.PlayState() != animation.PlayStateRunning {
		b.Fatalf("state = %v, want running", anim.PlayState())
	}

	_ = sink
}
