package animation

import "math"

const (
	// bezierEpsilon is the largest accepted error of a solved x(s) = t.
	bezierEpsilon = 1e-7
	// bezierNewtonRounds bounds Newton-Raphson before bisection takes over.
	bezierNewtonRounds = 8
	// bezierBisectRounds bounds bisection; 2^-40 is far below bezierEpsilon.
	bezierBisectRounds = 40
	// bezierMinSlope is the derivative below which Newton steps are unsafe.
	bezierMinSlope = 1e-6
)

var (
	easeCurve      = CubicBezier(0.25, 0.1, 0.25, 1.0)
	easeInCurve    = CubicBezier(0.42, 0.0, 1.0, 1.0)
	easeOutCurve   = CubicBezier(0.0, 0.0, 0.58, 1.0)
	easeInOutCurve = CubicBezier(0.42, 0.0, 0.58, 1.0)
)

// Ease is the CSS ease keyword, cubic-bezier(0.25, 0.1, 0.25, 1.0).
func Ease(t float64) float64 { return easeCurve(t) }

// EaseIn is the CSS ease-in keyword, cubic-bezier(0.42, 0, 1, 1).
func EaseIn(t float64) float64 { return easeInCurve(t) }

// EaseOut is the CSS ease-out keyword, cubic-bezier(0, 0, 0.58, 1).
func EaseOut(t float64) float64 { return easeOutCurve(t) }

// EaseInOut is the CSS ease-in-out keyword, cubic-bezier(0.42, 0, 0.58, 1).
func EaseInOut(t float64) float64 { return easeInOutCurve(t) }

// bezier holds the polynomial form of a unit cubic Bézier curve whose end
// points are (0, 0) and (1, 1).
type bezier struct {
	ax, bx, cx float64
	ay, by, cy float64
}

// CubicBezier returns the CSS cubic-bezier() easing through (0, 0), (x1, y1),
// (x2, y2) and (1, 1). x1 and x2 are clamped to [0, 1] so the curve stays a
// function of time; y1 and y2 may overshoot. Inputs at or below 0 map to 0
// and at or above 1 map to 1.
func CubicBezier(x1, y1, x2, y2 float64) EasingFunction {
	x1 = math.Min(math.Max(x1, 0), 1)
	x2 = math.Min(math.Max(x2, 0), 1)

	if x1 == y1 && x2 == y2 {
		return Linear
	}

	curve := bezier{
		cx: 3 * x1,
		bx: 3*(x2-x1) - 3*x1,
		cy: 3 * y1,
		by: 3*(y2-y1) - 3*y1,
	}
	curve.ax = 1 - curve.cx - curve.bx
	curve.ay = 1 - curve.cy - curve.by

	return curve.solve
}

func (b *bezier) x(s float64) float64 { return ((b.ax*s+b.bx)*s + b.cx) * s }

func (b *bezier) y(s float64) float64 { return ((b.ay*s+b.by)*s + b.cy) * s }

func (b *bezier) slopeX(s float64) float64 {
	return (3*b.ax*s+2*b.bx)*s + b.cx
}

// solve returns y at the curve parameter whose x equals t.
func (b *bezier) solve(t float64) float64 {
	if t <= 0 {
		return 0
	}
	if t >= 1 {
		return 1
	}

	return b.y(b.parameterFor(t))
}

// parameterFor finds s with x(s) = t, using Newton-Raphson and falling back
// to bisection where the slope is too flat or Newton leaves the unit range.
func (b *bezier) parameterFor(t float64) float64 {
	s := t
	for range bezierNewtonRounds {
		delta := b.x(s) - t
		if math.Abs(delta) < bezierEpsilon {
			return s
		}

		slope := b.slopeX(s)
		if math.Abs(slope) < bezierMinSlope {
			break
		}

		s -= delta / slope
	}

	low, high := 0.0, 1.0
	s = t
	for range bezierBisectRounds {
		delta := b.x(s) - t
		if math.Abs(delta) < bezierEpsilon {
			return s
		}

		if delta > 0 {
			high = s
		} else {
			low = s
		}

		s = (low + high) / 2
	}

	return s
}

// StepPosition selects where a [Steps] easing jumps, as in CSS Easing
// Level 1 section 2.3.
type StepPosition uint8

const (
	// StepJumpEnd jumps at the end of each interval. It is the zero value
	// and the CSS default.
	StepJumpEnd StepPosition = iota
	// StepJumpStart jumps at the start of each interval.
	StepJumpStart
	// StepJumpNone never jumps at 0 or 1, so both end values are held.
	StepJumpNone
	// StepJumpBoth jumps at both 0 and 1.
	StepJumpBoth
)

// String returns the CSS keyword for p.
func (p StepPosition) String() string {
	switch p {
	case StepJumpEnd:
		return "jump-end"
	case StepJumpStart:
		return "jump-start"
	case StepJumpNone:
		return "jump-none"
	case StepJumpBoth:
		return "jump-both"
	default:
		return "unknown"
	}
}

// Steps returns the CSS steps() easing with count intervals. A count below 1
// is treated as 1, and as 2 for [StepJumpNone], which needs two intervals.
func Steps(count int, pos StepPosition) EasingFunction {
	minCount := 1
	if pos == StepJumpNone {
		minCount = 2
	}
	count = max(count, minCount)

	jumps := count
	switch pos {
	case StepJumpNone:
		jumps = count - 1
	case StepJumpBoth:
		jumps = count + 1
	case StepJumpEnd, StepJumpStart:
	}

	shift := 0.0
	if pos == StepJumpStart || pos == StepJumpBoth {
		shift = 1
	}

	return func(t float64) float64 {
		step := math.Floor(t*float64(count)) + shift
		if t >= 0 && step < 0 {
			step = 0
		}
		if t <= 1 && step > float64(jumps) {
			step = float64(jumps)
		}

		return step / float64(jumps)
	}
}
