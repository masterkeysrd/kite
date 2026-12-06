package style

import (
	"time"

	"github.com/masterkeysrd/kite/core/animation"
)

// AnimationDirection controls how a repeating style animation traverses [0, 1].
type AnimationDirection uint8

const (
	// AnimationNormal runs from From to To and restarts at From each cycle.
	AnimationNormal AnimationDirection = iota
	// AnimationAlternate runs From -> To -> From (ping-pong) across cycles.
	AnimationAlternate
)

// Animation describes a declarative paint-only style animation evaluated by the
// painter only while the element is visible inside the active clip rect.
// Offscreen elements are skipped automatically with zero CPU overhead.
type Animation struct {
	// From and To define the paint-only properties (Transform, Opacity, Color,
	// Background, Border color/radius, BoxShadow, Outline) blended across Duration.
	From, To  Style
	Duration  time.Duration
	Ease      animation.EasingFunction `json:"-"`
	Direction AnimationDirection
	Infinite  bool
}

// Progress returns the eased interpolation factor in [0, 1] for elapsed time and
// reports whether the animation needs further frames.
func (a *Animation) Progress(elapsed time.Duration) (t float64, active bool) {
	if a == nil || a.Duration <= 0 {
		return 1, false
	}
	if elapsed < 0 {
		elapsed = 0
	}
	var raw float64
	if a.Infinite {
		active = true
		switch a.Direction {
		case AnimationAlternate:
			cycle := 2 * a.Duration
			pos := float64(elapsed%cycle) / float64(a.Duration)
			if pos > 1 {
				pos = 2 - pos
			}
			raw = pos
		default:
			raw = float64(elapsed%a.Duration) / float64(a.Duration)
		}
	} else if elapsed >= a.Duration {
		raw = 1
		active = false
	} else {
		raw = float64(elapsed) / float64(a.Duration)
		active = true
	}
	if a.Ease != nil {
		return a.Ease(raw), active
	}
	return raw, active
}

// ApplyPaint overlays the animation's paint-only properties at progress t onto
// base without affecting layout.
func (a *Animation) ApplyPaint(base Computed, t float64) Computed {
	if a == nil {
		return base
	}
	if a.From.transform.IsSet() || a.To.transform.IsSet() {
		fromT := a.From.transform.UnwrapOr(base.Transform)
		toT := a.To.transform.UnwrapOr(base.Transform)
		base.Transform = transform(fromT, toT, t)
	}
	if a.From.opacity.IsSet() || a.To.opacity.IsSet() {
		fromO := a.From.opacity.UnwrapOr(base.Opacity)
		toO := a.To.opacity.UnwrapOr(base.Opacity)
		base.Opacity = scalar(fromO, toO, t)
	}
	if a.From.color.IsSet() || a.To.color.IsSet() {
		fromC := a.From.color.UnwrapOr(base.Color)
		toC := a.To.color.UnwrapOr(base.Color)
		base.Color = tint(fromC, toC, t)
	}
	if a.From.background.IsSet() || a.To.background.IsSet() {
		fromB := a.From.background.UnwrapOr(base.Background)
		toB := a.To.background.UnwrapOr(base.Background)
		base.Background = tint(fromB, toB, t)
	}
	if a.From.border.IsSet() || a.To.border.IsSet() {
		fromB := a.From.border.UnwrapOr(base.Border)
		toB := a.To.border.UnwrapOr(base.Border)
		base.Border.Color = tint(fromB.Color, toB.Color, t)
		base.Border.Radius = radii(fromB.Radius, toB.Radius, t)
	}
	if a.From.boxShadow.IsSet() || a.To.boxShadow.IsSet() {
		fromS := a.From.boxShadow.UnwrapOr(base.BoxShadow)
		toS := a.To.boxShadow.UnwrapOr(base.BoxShadow)
		base.BoxShadow = shadow(fromS, toS, t)
	}
	if a.From.outline.IsSet() || a.To.outline.IsSet() {
		fromO := a.From.outline.UnwrapOr(base.Outline)
		toO := a.To.outline.UnwrapOr(base.Outline)
		base.Outline = outline(fromO, toO, t)
	}
	return base
}
