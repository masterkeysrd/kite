package animation

import (
	"math"
	"time"
)

// infiniteDuration is the saturated value of an unbounded end time.
const infiniteDuration = time.Duration(math.MaxInt64)

// timingPhase is the Web Animations phase of an effect at a local time.
type timingPhase uint8

const (
	phaseBefore timingPhase = iota
	phaseActive
	phaseAfter
)

// normalizeTiming resolves defaults and invalid values of raw.
func normalizeTiming(raw EffectTiming) EffectTiming {
	timing := raw

	switch {
	case timing.Iterations == 0:
		timing.Iterations = 1
	case timing.Iterations < 0 || math.IsNaN(timing.Iterations):
		timing.Iterations = 0
	}

	if timing.Duration < 0 {
		timing.Duration = 0
	}
	if timing.IterationStart < 0 || math.IsNaN(timing.IterationStart) {
		timing.IterationStart = 0
	}
	if timing.Easing == nil {
		timing.Easing = Linear
	}

	return timing
}

// clampDuration converts nanoseconds to a Duration, saturating at the ends.
func clampDuration(nanos float64) time.Duration {
	switch {
	case nanos >= float64(math.MaxInt64):
		return infiniteDuration
	case nanos <= float64(math.MinInt64):
		return time.Duration(math.MinInt64)
	default:
		return time.Duration(nanos)
	}
}

// addClamped adds delta to base without wrapping around.
func addClamped(base, delta time.Duration) time.Duration {
	if delta > 0 && base > infiniteDuration-delta {
		return infiniteDuration
	}
	if delta < 0 && base < time.Duration(math.MinInt64)-delta {
		return time.Duration(math.MinInt64)
	}

	return base + delta
}

// computeTiming evaluates the Web Animations timing model for an effect
// whose local time is local. backwards reports a negative playback rate.
func computeTiming(
	raw EffectTiming,
	local time.Duration,
	hasLocal bool,
	backwards bool,
) ComputedEffectTiming {
	timing := normalizeTiming(raw)
	infinite := math.IsInf(timing.Iterations, 1)

	active := activeDurationOf(timing)
	end := math.Max(float64(timing.Delay)+active+float64(timing.EndDelay), 0)

	out := ComputedEffectTiming{
		EffectTiming:   timing,
		EndTime:        clampDuration(end),
		ActiveDuration: clampDuration(active),
		Infinite:       infinite,
	}
	if !hasLocal {
		return out
	}

	out.LocalTime = local
	out.HasLocalTime = true

	phase := phaseOf(timing, float64(local), active, end, backwards)
	activeTime, ok := activeTimeOf(timing, float64(local), active, phase)
	if !ok {
		return out
	}

	overall := overallProgressOf(timing, activeTime, phase)
	simple := simpleProgressOf(timing, overall, activeTime, active, phase)
	iteration := currentIterationOf(timing, overall, simple, phase)

	out.CurrentIteration = iteration
	out.HasCurrentIteration = true
	out.Progress = timing.Easing(directedProgress(timing, simple, iteration))
	out.HasProgress = true

	return out
}

// activeDurationOf returns the nanoseconds of one full run of all iterations.
func activeDurationOf(timing EffectTiming) float64 {
	switch {
	case timing.Duration == 0 || timing.Iterations == 0:
		return 0
	case math.IsInf(timing.Iterations, 1):
		return math.Inf(1)
	default:
		return float64(timing.Duration) * timing.Iterations
	}
}

// phaseOf classifies local against the before and after boundaries; the
// boundary itself belongs to the side the animation is moving away from.
func phaseOf(
	timing EffectTiming,
	local, active, end float64,
	backwards bool,
) timingPhase {
	delay := float64(timing.Delay)
	beforeBoundary := math.Max(math.Min(delay, end), 0)
	afterBoundary := math.Max(math.Min(delay+active, end), 0)

	if local < beforeBoundary || (backwards && local == beforeBoundary) {
		return phaseBefore
	}
	if local > afterBoundary || (!backwards && local == afterBoundary) {
		return phaseAfter
	}

	return phaseActive
}

// activeTimeOf returns the time inside the active interval, or false when
// the effect has no output at local time (outside it without a matching fill).
func activeTimeOf(
	timing EffectTiming,
	local, active float64,
	phase timingPhase,
) (float64, bool) {
	delay := float64(timing.Delay)
	fill := timing.Fill

	switch phase {
	case phaseBefore:
		if fill == FillBackwards || fill == FillBoth {
			return math.Max(local-delay, 0), true
		}
	case phaseActive:
		return local - delay, true
	case phaseAfter:
		if fill == FillForwards || fill == FillBoth {
			return math.Max(math.Min(local-delay, active), 0), true
		}
	}

	return 0, false
}

// overallProgressOf counts iterations elapsed, including IterationStart.
func overallProgressOf(timing EffectTiming, activeTime float64, phase timingPhase) float64 {
	var overall float64

	switch {
	case timing.Duration == 0 && phase == phaseBefore:
		overall = 0
	case timing.Duration == 0:
		overall = timing.Iterations
	default:
		overall = activeTime / float64(timing.Duration)
	}

	return overall + timing.IterationStart
}

// simpleProgressOf returns the position inside the current iteration.
func simpleProgressOf(
	timing EffectTiming,
	overall, activeTime, active float64,
	phase timingPhase,
) float64 {
	if math.IsInf(overall, 1) {
		return math.Mod(timing.IterationStart, 1)
	}

	simple := math.Mod(overall, 1)
	atEnd := phase != phaseBefore && activeTime == active
	if simple == 0 && atEnd && timing.Iterations != 0 {
		return 1
	}

	return simple
}

// currentIterationOf returns the zero-based iteration index.
func currentIterationOf(
	timing EffectTiming,
	overall, simple float64,
	phase timingPhase,
) float64 {
	if phase == phaseAfter && math.IsInf(timing.Iterations, 1) {
		return math.Inf(1)
	}
	if math.IsInf(overall, 1) {
		return 0
	}
	if simple == 1 {
		return math.Max(math.Floor(overall)-1, 0)
	}

	return math.Floor(overall)
}

// directedProgress applies the playback direction to simple.
func directedProgress(timing EffectTiming, simple, iteration float64) float64 {
	odd := !math.IsInf(iteration, 0) && math.Mod(iteration, 2) == 1

	reversed := false
	switch timing.Direction {
	case DirectionReverse:
		reversed = true
	case DirectionAlternate:
		reversed = odd
	case DirectionAlternateReverse:
		reversed = !odd
	case DirectionNormal:
	}

	if reversed {
		return 1 - simple
	}

	return simple
}
