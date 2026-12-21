package animation

import (
	"math"
	"slices"

	"github.com/masterkeysrd/kite/core/dom"
)

// Keyframe is one stop of a keyframe effect over the style type S.
type Keyframe[S any] struct {
	// Style is the value the effect has at this keyframe.
	Style S
	// Offset is the keyframe position in [0, 1] when HasOffset is set.
	Offset float64
	// HasOffset reports whether Offset was chosen. Omitted offsets are
	// spaced evenly between their neighbors.
	HasOffset bool
	// Easing shapes progress between this keyframe and the next. A nil
	// value means Linear.
	Easing EasingFunction
}

// KeyframeEffect describes the effect built by [New].
type KeyframeEffect[S any] struct {
	// Target is the element the animation affects and watches for
	// disconnection. A nil target animates without watching or registering.
	Target dom.Element
	// Keyframes are the stops of the effect, in order.
	Keyframes []Keyframe[S]
	// Interpolate blends two keyframe styles. A nil value switches from the
	// earlier style to the later one at the midpoint of each segment.
	Interpolate Interpolator[S]
	// Apply receives the sampled style on every frame the effect has output.
	Apply func(S)
	// Commit receives the sampled style when CommitStyles is called.
	Commit func(S)
	// Clear removes the effect's output when it stops applying.
	Clear func()
	// Options holds the timing and identifier of the animation.
	Options KeyframeOptions
}

// Key returns a keyframe of s whose offset is chosen by spacing.
func Key[S any](s S) Keyframe[S] {
	return Keyframe[S]{Style: s}
}

// At returns a keyframe of s at offset in [0, 1].
func At[S any](offset float64, s S) Keyframe[S] {
	return Keyframe[S]{Style: s, Offset: offset, HasOffset: true}
}

// FromTo returns the two keyframes of an animation from one style to another.
func FromTo[S any](from, to S) []Keyframe[S] {
	return []Keyframe[S]{Key(from), Key(to)}
}

// effect is the type-erased output of an animation.
type effect interface {
	// apply writes the style sampled at progress.
	apply(progress float64)
	// commit writes the style sampled at progress to author styles.
	commit(progress float64)
	// clear removes the effect's output.
	clear()
}

// keyframeEffect samples normalized keyframes and forwards them to callbacks.
type keyframeEffect[S any] struct {
	frames   []Keyframe[S]
	interp   Interpolator[S]
	applyFn  func(S)
	commitFn func(S)
	clearFn  func()
}

var _ effect = (*keyframeEffect[int])(nil)

func newKeyframeEffect[S any](cfg KeyframeEffect[S]) *keyframeEffect[S] {
	return &keyframeEffect[S]{
		frames:   spaceKeyframes(cfg.Keyframes),
		interp:   cfg.Interpolate,
		applyFn:  cfg.Apply,
		commitFn: cfg.Commit,
		clearFn:  cfg.Clear,
	}
}

func (e *keyframeEffect[S]) apply(progress float64) {
	if e.applyFn == nil {
		return
	}
	if style, ok := e.sample(progress); ok {
		e.applyFn(style)
	}
}

func (e *keyframeEffect[S]) commit(progress float64) {
	if e.commitFn == nil {
		return
	}
	if style, ok := e.sample(progress); ok {
		e.commitFn(style)
	}
}

func (e *keyframeEffect[S]) clear() {
	if e.clearFn != nil {
		e.clearFn()
	}
}

// sample returns the style at progress. A single keyframe is constant, and
// progress outside the first and last offsets holds the nearest keyframe.
func (e *keyframeEffect[S]) sample(progress float64) (S, bool) {
	var zero S

	count := len(e.frames)
	if count == 0 {
		return zero, false
	}

	first, last := e.frames[0], e.frames[count-1]
	if count == 1 || progress <= first.Offset {
		return first.Style, true
	}
	if progress >= last.Offset {
		return last.Style, true
	}

	from := 0
	for from+2 < count && e.frames[from+1].Offset <= progress {
		from++
	}

	return e.blend(e.frames[from], e.frames[from+1], progress), true
}

// blend interpolates the segment from start to end at progress.
func (e *keyframeEffect[S]) blend(start, end Keyframe[S], progress float64) S {
	local := (progress - start.Offset) / (end.Offset - start.Offset)
	if start.Easing != nil {
		local = start.Easing(local)
	}

	if e.interp != nil {
		return e.interp(start.Style, end.Style, local)
	}
	if local < 0.5 {
		return start.Style
	}

	return end.Style
}

// spaceKeyframes copies in and assigns every keyframe an offset following
// the Web Animations keyframe spacing algorithm.
func spaceKeyframes[S any](in []Keyframe[S]) []Keyframe[S] {
	out := slices.Clone(in)
	count := len(out)
	if count == 0 {
		return out
	}

	clampExplicitOffsets(out)

	if !out[count-1].HasOffset {
		out[count-1].Offset, out[count-1].HasOffset = 1, true
	}
	if count > 1 && !out[0].HasOffset {
		out[0].Offset, out[0].HasOffset = 0, true
	}

	spaceOmittedOffsets(out)

	return out
}

// clampExplicitOffsets forces explicit offsets into [0, 1] in non-decreasing
// order and treats NaN as omitted.
func clampExplicitOffsets[S any](frames []Keyframe[S]) {
	previous := 0.0

	for i := range frames {
		if !frames[i].HasOffset {
			continue
		}
		if math.IsNaN(frames[i].Offset) {
			frames[i].HasOffset = false

			continue
		}

		offset := math.Min(math.Max(frames[i].Offset, 0), 1)
		frames[i].Offset = math.Max(offset, previous)
		previous = frames[i].Offset
	}
}

// spaceOmittedOffsets spreads runs of omitted offsets linearly between the
// explicit offsets around them.
func spaceOmittedOffsets[S any](frames []Keyframe[S]) {
	anchor := 0

	for i := 1; i < len(frames); i++ {
		if !frames[i].HasOffset {
			continue
		}

		gap := i - anchor
		for k := anchor + 1; k < i; k++ {
			share := float64(k-anchor) / float64(gap)
			frames[k].Offset = frames[anchor].Offset +
				(frames[i].Offset-frames[anchor].Offset)*share
			frames[k].HasOffset = true
		}

		anchor = i
	}
}
