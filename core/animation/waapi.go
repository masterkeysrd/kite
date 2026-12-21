package animation

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/masterkeysrd/kite/core/dom"
	"github.com/masterkeysrd/kite/core/event"
	"github.com/masterkeysrd/kite/core/promise"
)

// PlayState is the Web Animations play state of an [Animation].
type PlayState uint8

const (
	// PlayStateIdle means the animation has no current time. It is the
	// state before the first Play and after Cancel.
	PlayStateIdle PlayState = iota
	// PlayStateRunning means the current time advances with the frame clock.
	PlayStateRunning
	// PlayStatePaused means the current time is held.
	PlayStatePaused
	// PlayStateFinished means the current time reached the end, or the start
	// when the playback rate is negative.
	PlayStateFinished
)

// String returns the Web Animations name of s.
func (s PlayState) String() string {
	switch s {
	case PlayStateIdle:
		return "idle"
	case PlayStateRunning:
		return "running"
	case PlayStatePaused:
		return "paused"
	case PlayStateFinished:
		return "finished"
	default:
		return "unknown"
	}
}

// FillMode selects whether an effect has output outside its active interval.
type FillMode uint8

const (
	// FillAuto is the zero value and behaves like [FillNone].
	FillAuto FillMode = iota
	// FillNone gives no output before or after the active interval.
	FillNone
	// FillForwards holds the final output after the active interval.
	FillForwards
	// FillBackwards applies the first output during the delay.
	FillBackwards
	// FillBoth combines [FillForwards] and [FillBackwards].
	FillBoth
)

// String returns the Web Animations name of f.
func (f FillMode) String() string {
	switch f {
	case FillAuto:
		return "auto"
	case FillNone:
		return "none"
	case FillForwards:
		return "forwards"
	case FillBackwards:
		return "backwards"
	case FillBoth:
		return "both"
	default:
		return "unknown"
	}
}

// PlaybackDirection selects how iterations run.
type PlaybackDirection uint8

const (
	// DirectionNormal runs every iteration from start to end. It is the
	// zero value.
	DirectionNormal PlaybackDirection = iota
	// DirectionReverse runs every iteration from end to start.
	DirectionReverse
	// DirectionAlternate runs even iterations forward and odd ones backward.
	DirectionAlternate
	// DirectionAlternateReverse runs even iterations backward and odd ones
	// forward.
	DirectionAlternateReverse
)

// String returns the Web Animations name of d.
func (d PlaybackDirection) String() string {
	switch d {
	case DirectionNormal:
		return "normal"
	case DirectionReverse:
		return "reverse"
	case DirectionAlternate:
		return "alternate"
	case DirectionAlternateReverse:
		return "alternate-reverse"
	default:
		return "unknown"
	}
}

// EffectTiming holds the timing properties of an effect. The zero value
// plays one linear iteration of zero duration.
type EffectTiming struct {
	// Delay is the time before the active interval starts. It may be negative.
	Delay time.Duration
	// EndDelay is the time held after the active interval. It may be negative.
	EndDelay time.Duration
	// Fill selects the output outside the active interval.
	Fill FillMode
	// IterationStart is the iteration to start from; negative counts as 0.
	IterationStart float64
	// Iterations is the repeat count. Zero means the default of 1,
	// math.Inf(1) repeats forever and a negative value counts as 0.
	Iterations float64
	// Duration is the length of one iteration; negative counts as 0.
	Duration time.Duration
	// Direction selects how iterations run.
	Direction PlaybackDirection
	// Easing shapes progress inside each iteration. A nil value means Linear.
	Easing EasingFunction
}

// ComputedEffectTiming is the resolved timing of an effect at its current
// local time.
type ComputedEffectTiming struct {
	EffectTiming
	// EndTime is Delay plus ActiveDuration plus EndDelay, at least 0. It is
	// the largest value for an infinite effect.
	EndTime time.Duration
	// ActiveDuration is the length of all iterations.
	ActiveDuration time.Duration
	// LocalTime is the animation's current time when HasLocalTime is set.
	LocalTime time.Duration
	// HasLocalTime reports whether the animation has a current time.
	HasLocalTime bool
	// Progress is the eased position in the current iteration when
	// HasProgress is set.
	Progress float64
	// HasProgress reports whether the effect has output.
	HasProgress bool
	// CurrentIteration is the zero-based iteration index when
	// HasCurrentIteration is set.
	CurrentIteration float64
	// HasCurrentIteration reports whether the effect has output.
	HasCurrentIteration bool
	// Infinite reports whether the effect repeats forever.
	Infinite bool
}

// KeyframeOptions configures an animation created by [New].
type KeyframeOptions struct {
	EffectTiming
	// ID names the animation, like the Web Animations id attribute.
	ID string
}

// Animation plays an effect on the host frame clock and follows the Web
// Animations playback model. It is a [dom.EventTarget] that fires
// [event.EventFinish] and [event.EventCancel] with an
// [event.AnimationPlaybackEvent].
//
// An Animation belongs to its document's loop: call its methods from tasks
// of that loop. Its clock advances only with the timestamps the host passes
// to RequestAnimationFrame, so a stepped test clock drives it exactly.
// Promises settle without a scheduler, so their callbacks run synchronously
// at the moment of settlement.
type Animation struct {
	dom.EventTarget

	host   dom.Host
	target dom.Element
	doc    dom.Document
	eff    effect
	seq    uint64
	id     string
	timing EffectTiming

	rate   float64
	cur    time.Duration
	hasCur bool
	paused bool

	clock   time.Duration
	last    time.Time
	hasLast bool

	tickFn      func(time.Time)
	cancelFrame func()

	applied        bool
	finishNotified bool
	readyPending   bool
	ready          signal
	finished       signal
}

var _ dom.EventTarget = (*Animation)(nil)

// animationSeq numbers animations so registries list them in creation order.
var animationSeq atomic.Uint64

// New creates an animation of cfg and plays it, like
// Element.animate. With a nil host, or a target that is not connected, the
// animation stays idle and listeners are accepted but never run.
func New[S any](host dom.Host, cfg KeyframeEffect[S]) *Animation {
	anim := &Animation{
		host:   host,
		target: cfg.Target,
		eff:    newKeyframeEffect(cfg),
		seq:    animationSeq.Add(1),
		id:     cfg.Options.ID,
		timing: cfg.Options.EffectTiming,
		rate:   1,
	}

	anim.tickFn = anim.tick
	anim.ready.settle(anim)
	anim.finished.renew()

	anim.EventTarget = detachedTarget{}
	if host != nil {
		anim.EventTarget = host.NewEventTarget()
	}
	if cfg.Target != nil {
		anim.doc = cfg.Target.OwnerDocument()
	}

	anim.play()

	return anim
}

// ID returns the identifier set by the options or SetID.
func (a *Animation) ID() string { return a.id }

// SetID changes the identifier.
func (a *Animation) SetID(id string) { a.id = id }

// Target returns the animated element, or nil.
func (a *Animation) Target() dom.Element { return a.target }

// PlayState returns the current play state.
func (a *Animation) PlayState() PlayState {
	switch {
	case !a.hasCur:
		return PlayStateIdle
	case a.paused:
		return PlayStatePaused
	case a.atLimit():
		return PlayStateFinished
	default:
		return PlayStateRunning
	}
}

// Play starts or resumes playback from the current time. A finished
// animation restarts from its start, or from its end for a negative rate.
// It does nothing without a host or with a disconnected target.
func (a *Animation) Play() { a.play() }

// Pause holds the current time. An idle animation first seeks to its start.
func (a *Animation) Pause() {
	if a.hasCur && a.paused {
		return
	}

	if !a.hasCur && !a.seekToPlayStart() {
		return
	}

	a.paused = true
	a.markReadyPending()
	a.register()
	a.sync(false)
	a.schedule()
}

// Reverse plays the animation backwards by negating its playback rate. It
// starts from the end when the animation is idle or finished.
func (a *Animation) Reverse() {
	previous := a.rate
	a.rate = -a.rate

	if !a.play() {
		a.rate = previous
	}
}

// Finish jumps to the end, or to the start for a negative playback rate,
// fires the finish event and resolves Finished. It does nothing at rate 0 or
// when it would have to reach an infinite end.
func (a *Animation) Finish() {
	end := a.endTime()
	if a.rate == 0 || (a.rate > 0 && end == infiniteDuration) {
		return
	}

	a.cur = 0
	if a.rate > 0 {
		a.cur = end
	}

	a.hasCur = true
	a.paused = false
	a.register()
	a.resolveReady()
	a.sync(true)
	a.schedule()
}

// Cancel resets the animation to idle, removes its output, fires the cancel
// event and rejects Finished with [dom.AbortError]. It does nothing when the
// animation is idle.
func (a *Animation) Cancel() {
	if !a.hasCur {
		return
	}

	a.stopFrame()
	a.hasCur = false
	a.paused = false
	a.readyPending = false
	a.finishNotified = false

	a.finished.reject(dom.AbortError)
	a.finished.renew()
	a.ready.reject(dom.AbortError)
	a.ready.settle(a)

	a.clearEffect()
	a.unregister()

	a.dispatch(event.EventCancel, event.AnimationPlaybackEventInit{
		TimelineTime:    a.clock,
		HasTimelineTime: true,
	})
}

// CurrentTime returns the time inside the effect's timeline, or false when
// the animation is idle.
func (a *Animation) CurrentTime() (time.Duration, bool) {
	return a.cur, a.hasCur
}

// SetCurrentTime seeks to t. An idle animation becomes paused at t.
func (a *Animation) SetCurrentTime(t time.Duration) {
	if !a.hasCur {
		a.paused = true
	}

	a.cur = t
	a.hasCur = true
	a.register()
	a.sync(false)
	a.schedule()
}

// StartTime returns the animation clock time at which the current time was
// zero, or false when the animation is idle, paused or has a rate of 0. The
// clock starts at zero when the animation first receives a frame.
func (a *Animation) StartTime() (time.Duration, bool) {
	if !a.hasCur || a.paused || a.rate == 0 {
		return 0, false
	}

	return a.clock - time.Duration(float64(a.cur)/a.rate), true
}

// PlaybackRate returns the speed multiplier of the current time.
func (a *Animation) PlaybackRate() float64 { return a.rate }

// SetPlaybackRate changes the speed multiplier and keeps the current time. A
// negative rate plays backwards and 0 holds the time while still running.
func (a *Animation) SetPlaybackRate(rate float64) {
	a.rate = rate
	a.sync(false)
	a.schedule()
}

// UpdatePlaybackRate changes the speed multiplier without a jump in the
// current time. Time here has no pending start, so it equals SetPlaybackRate.
func (a *Animation) UpdatePlaybackRate(rate float64) {
	a.SetPlaybackRate(rate)
}

// Timing returns the effect timing as it was set.
func (a *Animation) Timing() EffectTiming { return a.timing }

// ComputedTiming returns the effect timing resolved at the current time.
func (a *Animation) ComputedTiming() ComputedEffectTiming {
	return computeTiming(a.timing, a.cur, a.hasCur, a.rate < 0)
}

// UpdateTiming replaces the effect timing and re-evaluates the output.
func (a *Animation) UpdateTiming(timing EffectTiming) {
	a.timing = timing
	a.sync(false)
	a.schedule()
}

// Ready returns a promise that fulfills with the animation once a pending
// Play or Pause took effect, on the next frame. Cancel rejects it with
// [dom.AbortError].
func (a *Animation) Ready() *promise.Promise[*Animation] { return a.ready.promise }

// Finished returns a promise that fulfills with the animation when it
// finishes and rejects with [dom.AbortError] when it is canceled. Playing a
// finished or canceled animation again creates a fresh promise.
func (a *Animation) Finished() *promise.Promise[*Animation] { return a.finished.promise }

// CommitStyles writes the style sampled at the current time through the
// Commit callback. It does nothing while the effect has no output.
func (a *Animation) CommitStyles() {
	if a.eff == nil {
		return
	}

	if timing := a.ComputedTiming(); timing.HasProgress {
		a.eff.commit(timing.Progress)
	}
}

// signal is a promise that can be settled once and replaced by a fresh one.
type signal struct {
	promise  *promise.Promise[*Animation]
	complete func(*Animation, error)
	settled  bool
}

// renew replaces a settled promise with a pending one. A pending promise is
// kept so that observers of it still see the next outcome.
func (s *signal) renew() {
	if s.promise != nil && !s.settled {
		return
	}

	s.promise, s.complete = promise.Deferred[*Animation](context.Background())
	s.settled = false
}

// settle replaces the promise with one already fulfilled with anim. Callers
// reject a pending promise first so its observers still see an outcome.
func (s *signal) settle(anim *Animation) {
	s.promise = promise.Resolved(anim)
	s.complete = nil
	s.settled = true
}

func (s *signal) resolve(anim *Animation) {
	if s.settled || s.complete == nil {
		return
	}

	s.settled = true
	s.complete(anim, nil)
}

func (s *signal) reject(err error) {
	if s.settled || s.complete == nil {
		return
	}

	s.settled = true
	s.complete(nil, err)
}

// detachedTarget is the event target of an animation without a host.
type detachedTarget struct{}

var _ dom.EventTarget = detachedTarget{}

// noSubscription is the registration returned by a detachedTarget.
type noSubscription struct{}

var _ dom.Subscription = noSubscription{}

func (noSubscription) Cancel() {}

func (detachedTarget) AddEventListener(
	dom.EventType,
	dom.Listener,
	...dom.ListenerOption,
) dom.Subscription {
	return noSubscription{}
}

func (detachedTarget) DispatchEvent(dom.Event) bool { return true }

// play implements Play and reports whether the animation started.
func (a *Animation) play() bool {
	if a.host == nil || a.targetDisconnected() {
		return false
	}

	if !a.rewindForPlay() {
		return false
	}

	if a.finishNotified {
		a.finishNotified = false
		a.finished.renew()
	}

	a.hasCur = true
	a.paused = false
	a.markReadyPending()
	a.register()
	a.sync(false)
	a.schedule()

	return true
}

// rewindForPlay moves a stopped or finished animation to its play start
// and reports false when a negative rate would need an infinite end.
func (a *Animation) rewindForPlay() bool {
	end := a.endTime()

	switch {
	case a.rate > 0 && (!a.hasCur || a.cur < 0 || a.cur >= end):
		a.cur = 0
	case a.rate < 0 && (!a.hasCur || a.cur <= 0 || a.cur > end):
		if end == infiniteDuration {
			return false
		}

		a.cur = end
	case a.rate == 0 && !a.hasCur:
		a.cur = 0
	}

	return true
}

// seekToPlayStart gives an idle animation its start time for Pause.
func (a *Animation) seekToPlayStart() bool {
	if a.rate < 0 {
		end := a.endTime()
		if end == infiniteDuration {
			return false
		}

		a.cur = end
	} else {
		a.cur = 0
	}

	a.hasCur = true

	return true
}

// markReadyPending starts a new Ready promise that the next frame settles.
func (a *Animation) markReadyPending() {
	a.ready.renew()
	a.readyPending = true

	if a.host == nil {
		a.resolveReady()
	}
}

func (a *Animation) resolveReady() {
	if !a.readyPending {
		return
	}

	a.readyPending = false
	a.ready.resolve(a)
}

// targetDisconnected reports whether a has a target that left its document.
func (a *Animation) targetDisconnected() bool {
	return a.target != nil && !a.target.IsConnected()
}

// endTime returns the end of the effect in animation time.
func (a *Animation) endTime() time.Duration {
	return computeTiming(a.timing, 0, false, false).EndTime
}

// atLimit reports whether the current time sits at or past the end the
// playback rate is heading to.
func (a *Animation) atLimit() bool {
	switch {
	case a.rate > 0:
		return a.cur >= a.endTime()
	case a.rate < 0:
		return a.cur <= 0
	default:
		return false
	}
}

// relevant reports whether a is current or in effect.
func (a *Animation) relevant() bool {
	state := a.PlayState()
	if state == PlayStateIdle {
		return false
	}

	return state != PlayStateFinished || a.ComputedTiming().HasProgress
}

// needsFrame reports whether a must be ticked on the next frame.
func (a *Animation) needsFrame() bool {
	if a.host == nil {
		return false
	}

	switch a.PlayState() {
	case PlayStateRunning:
		return a.readyPending || a.rate != 0
	case PlayStateFinished:
		return !a.finishNotified || a.readyPending
	case PlayStatePaused:
		return a.readyPending
	default:
		return false
	}
}

// schedule requests a frame if a needs one and drops a stale request.
func (a *Animation) schedule() {
	if !a.needsFrame() {
		a.stopFrame()

		return
	}

	if a.cancelFrame == nil {
		a.cancelFrame = a.host.RequestAnimationFrame(a.tickFn)
	}
}

// stopFrame cancels the pending frame and forgets the last timestamp so a
// later resume starts with a zero delta.
func (a *Animation) stopFrame() {
	if a.cancelFrame != nil {
		a.cancelFrame()
		a.cancelFrame = nil
	}

	a.hasLast = false
}

// tick advances the animation to the frame time now.
func (a *Animation) tick(now time.Time) {
	a.cancelFrame = nil

	if a.targetDisconnected() {
		a.Cancel()

		return
	}

	var elapsed time.Duration
	if a.hasLast {
		elapsed = max(0, now.Sub(a.last))
	}

	a.last, a.hasLast = now, true
	a.clock += elapsed

	if a.PlayState() == PlayStateRunning {
		a.advance(elapsed)
	}

	a.resolveReady()
	a.sync(true)
	a.schedule()
}

// advance moves the current time by elapsed at the playback rate and holds
// it at the end it reaches.
func (a *Animation) advance(elapsed time.Duration) {
	a.cur = addClamped(a.cur, time.Duration(float64(elapsed)*a.rate))

	if end := a.endTime(); a.rate > 0 && a.cur > end {
		a.cur = end
	}
	if a.rate < 0 && a.cur < 0 {
		a.cur = 0
	}
}

// sync brings the output, registry and finish state in line with the current
// time. With notify set it also fires the finish notification.
func (a *Animation) sync(notify bool) {
	state := a.PlayState()
	timing := a.ComputedTiming()

	a.updateOutput(timing)

	if state != PlayStateFinished && a.finishNotified {
		a.finishNotified = false
		a.finished.renew()
	}
	if state == PlayStateFinished && !timing.HasProgress {
		a.unregister()
	}

	if notify && state == PlayStateFinished && !a.finishNotified {
		a.notifyFinish()
	}
}

// updateOutput applies the effect at timing's progress, or clears it once.
func (a *Animation) updateOutput(timing ComputedEffectTiming) {
	if a.hasCur && timing.HasProgress {
		a.applied = true
		if a.eff != nil {
			a.eff.apply(timing.Progress)
		}

		return
	}

	a.clearEffect()
}

// clearEffect removes the effect's output if it applied any.
func (a *Animation) clearEffect() {
	if !a.applied {
		return
	}

	a.applied = false
	if a.eff != nil {
		a.eff.clear()
	}
}

// notifyFinish resolves Finished and fires the finish event.
func (a *Animation) notifyFinish() {
	a.finishNotified = true
	a.finished.resolve(a)

	a.dispatch(event.EventFinish, event.AnimationPlaybackEventInit{
		CurrentTime:     a.cur,
		HasCurrentTime:  true,
		TimelineTime:    a.clock,
		HasTimelineTime: true,
	})
}

// dispatch fires a playback event of type typ on a's event target.
func (a *Animation) dispatch(typ event.EventType, init event.AnimationPlaybackEventInit) {
	a.DispatchEvent(event.NewAnimationPlaybackEvent(typ, init))
}
