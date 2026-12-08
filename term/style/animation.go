package style

import (
	"fmt"
	"image/color"
	"math"
	"time"

	"github.com/masterkeysrd/kite/core/animation"
)

var (
	_ fmt.Stringer = AnimationDirection(0)
	_ fmt.Stringer = AnimationFillMode(0)
)

// AnimationDirection controls how a declarative animation traverses each cycle.
type AnimationDirection uint8

const (
	// AnimationNormal runs from 0 -> 1 and restarts at 0 each cycle.
	AnimationNormal AnimationDirection = iota
	// AnimationReverse runs from 1 -> 0 each cycle.
	AnimationReverse
	// AnimationAlternate runs 0 -> 1 -> 0 (ping-pong) across cycles.
	AnimationAlternate
	// AnimationAlternateReverse runs 1 -> 0 -> 1 across cycles.
	AnimationAlternateReverse
)

// String returns the CSS-like direction name.
func (d AnimationDirection) String() string {
	switch d {
	case AnimationReverse:
		return "reverse"
	case AnimationAlternate:
		return "alternate"
	case AnimationAlternateReverse:
		return "alternate-reverse"
	default:
		return "normal"
	}
}

// AnimationFillMode controls how styles apply during Delay and after a finite
// animation completes.
type AnimationFillMode uint8

const (
	// AnimationFillForwards retains the final keyframe after completion (default,
	// matching gfx/style).
	AnimationFillForwards AnimationFillMode = iota
	// AnimationFillNone applies animation styles only while actively running.
	AnimationFillNone
	// AnimationFillBackwards applies the initial keyframe during Delay and
	// reverts to the base style after completion.
	AnimationFillBackwards
	// AnimationFillBoth applies the initial keyframe during Delay and retains
	// the final keyframe after completion.
	AnimationFillBoth
)

// String returns the CSS-like fill-mode name.
func (m AnimationFillMode) String() string {
	switch m {
	case AnimationFillNone:
		return "none"
	case AnimationFillBackwards:
		return "backwards"
	case AnimationFillBoth:
		return "both"
	default:
		return "forwards"
	}
}

// Keyframe defines a style stop at a normalized Offset in [0, 1].
type Keyframe struct {
	Offset float64                  `json:"offset"`
	Style  Style                    `json:"style"`
	Ease   animation.EasingFunction `json:"-"`
}

// Animation describes a declarative paint-only style animation evaluated by the
// paint engine only while the element is visible inside the active clip rect.
// Offscreen elements are skipped automatically with zero CPU overhead.
type Animation struct {
	// From and To define a two-stop animation blended across Duration when
	// Keyframes is empty.
	From Style `json:"from,omitempty"`
	To   Style `json:"to,omitempty"`
	// Keyframes optionally defines two or more stops ordered by Offset in [0, 1].
	// When non-empty, Keyframes takes precedence over From and To.
	Keyframes []Keyframe `json:"keyframes,omitempty"`
	// Duration is the length of a single iteration. Must be > 0 to animate.
	Duration time.Duration `json:"duration"`
	// Delay waits before the first iteration starts.
	Delay time.Duration `json:"delay,omitempty"`
	// Ease maps linear cycle progress in [0, 1] to eased progress.
	// Nil uses linear interpolation.
	Ease animation.EasingFunction `json:"-"`
	// Iterations is the number of cycles to run when Infinite is false.
	// Values <= 0 default to 1 iteration.
	Iterations float64 `json:"iterations,omitempty"`
	// Infinite repeats the animation indefinitely while visible.
	Infinite bool `json:"infinite,omitempty"`
	// Direction controls forward, reverse, or alternating cycle traversal.
	Direction AnimationDirection `json:"direction,omitempty"`
	// FillMode controls style application during Delay and after completion.
	// Zero value is AnimationFillForwards.
	FillMode AnimationFillMode `json:"fillMode,omitempty"`
}

func (a *Animation) directedProgress(cycleIdx int, frac float64) float64 {
	switch a.Direction {
	case AnimationReverse:
		return 1 - frac
	case AnimationAlternate:
		if cycleIdx%2 == 1 {
			return 1 - frac
		}
		return frac
	case AnimationAlternateReverse:
		if cycleIdx%2 == 0 {
			return 1 - frac
		}
		return frac
	default:
		return frac
	}
}

// Progress returns the eased interpolation factor in [0, 1] for elapsed time
// and reports whether the animation needs further frames.
func (a *Animation) Progress(elapsed time.Duration) (t float64, active bool) {
	if a == nil || a.Duration <= 0 {
		return 1, false
	}
	if elapsed < 0 {
		elapsed = 0
	}

	var raw float64
	if a.Delay > 0 && elapsed < a.Delay {
		active = true
		raw = a.directedProgress(0, 0)
	} else {
		effective := elapsed
		if a.Delay > 0 {
			effective -= a.Delay
		}
		if a.Infinite {
			active = true
			switch a.Direction {
			case AnimationAlternate, AnimationAlternateReverse:
				cycle := 2 * a.Duration
				pos := float64(effective%cycle) / float64(a.Duration)
				if a.Direction == AnimationAlternate {
					if pos > 1 {
						pos = 2 - pos
					}
					raw = pos
				} else {
					if pos <= 1 {
						raw = 1 - pos
					} else {
						raw = pos - 1
					}
				}
			case AnimationReverse:
				raw = 1 - float64(effective%a.Duration)/float64(a.Duration)
			default:
				raw = float64(effective%a.Duration) / float64(a.Duration)
			}
		} else {
			iters := a.Iterations
			if iters <= 0 {
				iters = 1
			}
			rawIter := float64(effective) / float64(a.Duration)
			if rawIter >= iters {
				active = false
				whole := math.Floor(iters)
				frac := iters - whole
				if frac == 0 {
					cycleIdx := max(0, int(whole)-1)
					raw = a.directedProgress(cycleIdx, 1)
				} else {
					raw = a.directedProgress(int(whole), frac)
				}
			} else {
				active = true
				cycleIdx := int(math.Floor(rawIter))
				frac := rawIter - float64(cycleIdx)
				raw = a.directedProgress(cycleIdx, frac)
			}
		}
	}

	if a.Ease != nil {
		return a.Ease(raw), active
	}
	return raw, active
}

// ApplyAt evaluates the animation at elapsed time, respecting Delay and FillMode,
// and overlays any active paint-only properties onto base. It reports whether
// the animation requires further frames.
func (a *Animation) ApplyAt(base Computed, elapsed time.Duration) (Computed, bool) {
	if a == nil || a.Duration <= 0 {
		return base, false
	}
	if elapsed < 0 {
		elapsed = 0
	}
	if a.Delay > 0 && elapsed < a.Delay {
		if a.FillMode == AnimationFillBackwards || a.FillMode == AnimationFillBoth {
			t, _ := a.Progress(elapsed)
			return a.ApplyPaint(base, t), true
		}
		return base, true
	}
	t, active := a.Progress(elapsed)
	if !active && (a.FillMode == AnimationFillNone || a.FillMode == AnimationFillBackwards) {
		return base, false
	}
	return a.ApplyPaint(base, t), active
}

// ApplyPaint overlays the animation's paint-only properties at progress t onto
// base without affecting layout.
func (a *Animation) ApplyPaint(base Computed, t float64) Computed {
	if a == nil {
		return base
	}
	if len(a.Keyframes) == 0 {
		return applyPaintPair(base, a.From, a.To, t)
	}
	if len(a.Keyframes) == 1 {
		return applyPaintPair(base, a.Keyframes[0].Style, a.Keyframes[0].Style, 1)
	}

	kfs := a.Keyframes
	if t <= kfs[0].Offset {
		return applyPaintPair(base, kfs[0].Style, kfs[0].Style, 0)
	}
	last := len(kfs) - 1
	if t >= kfs[last].Offset {
		return applyPaintPair(base, kfs[last].Style, kfs[last].Style, 1)
	}
	for i := 0; i < last; i++ {
		if t <= kfs[i+1].Offset {
			span := kfs[i+1].Offset - kfs[i].Offset
			var localT float64
			if span > 0 {
				localT = (t - kfs[i].Offset) / span
			} else {
				localT = 1
			}
			if kfs[i].Ease != nil {
				localT = kfs[i].Ease(localT)
			}
			return applyPaintPair(base, kfs[i].Style, kfs[i+1].Style, localT)
		}
	}
	return applyPaintPair(base, kfs[last].Style, kfs[last].Style, 1)
}

// AnimatesTransform reports whether any stop in the animation specifies a Transform.
func (a *Animation) AnimatesTransform() bool {
	if a == nil {
		return false
	}
	if len(a.Keyframes) == 0 {
		return a.From.TransformOpt().IsSet() || a.To.TransformOpt().IsSet()
	}
	for i := range a.Keyframes {
		if a.Keyframes[i].Style.TransformOpt().IsSet() {
			return true
		}
	}
	return false
}

func applyPaintPair(base Computed, from, to Style, t float64) Computed {
	if from.effects != nil || to.effects != nil {
		fromTr, toTr := from.TransformOpt(), to.TransformOpt()
		if fromTr.IsSet() || toTr.IsSet() {
			base.Transform = interpolateTransformValue(fromTr.UnwrapOr(base.Transform), toTr.UnwrapOr(base.Transform), t)
		}
		fromBM, toBM := from.MixBlendModeOpt(), to.MixBlendModeOpt()
		if fromBM.IsSet() || toBM.IsSet() {
			if t < 0.5 {
				base.MixBlendMode = fromBM.UnwrapOr(base.MixBlendMode)
			} else {
				base.MixBlendMode = toBM.UnwrapOr(base.MixBlendMode)
			}
		}
		fromBF, toBF := from.BackdropFilterOpt(), to.BackdropFilterOpt()
		if fromBF.IsSet() || toBF.IsSet() {
			var chosen BackdropFilter
			if t < 0.5 {
				if fromBF.IsSet() {
					chosen = fromBF.Value()
				} else if base.BackdropFilter != nil {
					chosen = *base.BackdropFilter
				}
			} else {
				if toBF.IsSet() {
					chosen = toBF.Value()
				} else if base.BackdropFilter != nil {
					chosen = *base.BackdropFilter
				}
			}
			if chosen.IsZero() {
				base.BackdropFilter = nil
			} else {
				bf := chosen
				base.BackdropFilter = &bf
			}
		}
	}
	if from.visual.set != 0 || to.visual.set != 0 {
		fromOp, toOp := from.OpacityOpt(), to.OpacityOpt()
		if fromOp.IsSet() || toOp.IsSet() {
			fromO := fromOp.UnwrapOr(base.Opacity)
			toO := toOp.UnwrapOr(base.Opacity)
			base.Opacity = float32(interpolateFloat(float64(fromO), float64(toO), t))
		}
		fromFg, toFg := from.ForegroundOpt(), to.ForegroundOpt()
		if fromFg.IsSet() || toFg.IsSet() {
			base.Foreground = tintPaintColor(fromFg.UnwrapOr(base.Foreground), toFg.UnwrapOr(base.Foreground), t)
		}
		fromBg, toBg := from.BackgroundOpt(), to.BackgroundOpt()
		if fromBg.IsSet() || toBg.IsSet() {
			base.Background = tintPaintColor(fromBg.UnwrapOr(base.Background), toBg.UnwrapOr(base.Background), t)
		}
		if (from.visual.set|to.visual.set)&visAttrMask != 0 {
			if fb, tb := from.BoldOpt(), to.BoldOpt(); fb.IsSet() || tb.IsSet() {
				base.Bold = pickBool(fb.UnwrapOr(base.Bold), tb.UnwrapOr(base.Bold), t)
			}
			if fi, ti := from.ItalicOpt(), to.ItalicOpt(); fi.IsSet() || ti.IsSet() {
				base.Italic = pickBool(fi.UnwrapOr(base.Italic), ti.UnwrapOr(base.Italic), t)
			}
			if fu, tu := from.UnderlineOpt(), to.UnderlineOpt(); fu.IsSet() || tu.IsSet() {
				base.Underline = pickBool(fu.UnwrapOr(base.Underline), tu.UnwrapOr(base.Underline), t)
			}
			if fs, ts := from.StrikethroughOpt(), to.StrikethroughOpt(); fs.IsSet() || ts.IsSet() {
				base.Strikethrough = pickBool(fs.UnwrapOr(base.Strikethrough), ts.UnwrapOr(base.Strikethrough), t)
			}
			if fr, tr := from.ReverseOpt(), to.ReverseOpt(); fr.IsSet() || tr.IsSet() {
				base.Reverse = pickBool(fr.UnwrapOr(base.Reverse), tr.UnwrapOr(base.Reverse), t)
			}
		}
	}
	if from.border != nil || to.border != nil {
		fromB := base.Border
		if from.border != nil {
			fromB = *from.border
		}
		toB := base.Border
		if to.border != nil {
			toB = *to.border
		}
		base.Border.Colors.Top = tintPaintColor(fromB.Colors.Top, toB.Colors.Top, t)
		base.Border.Colors.Right = tintPaintColor(fromB.Colors.Right, toB.Colors.Right, t)
		base.Border.Colors.Bottom = tintPaintColor(fromB.Colors.Bottom, toB.Colors.Bottom, t)
		base.Border.Colors.Left = tintPaintColor(fromB.Colors.Left, toB.Colors.Left, t)
	}
	return base
}

func pickBool(a, b bool, t float64) bool {
	if t < 0.5 {
		return a
	}
	return b
}

func tintPaintColor(a, b color.Color, t float64) color.Color {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	if a == nil || b == nil || IsTerminalDefault(a) || IsTerminalDefault(b) {
		if t < 0.5 {
			return a
		}
		return b
	}
	return tint(a, b, t)
}
